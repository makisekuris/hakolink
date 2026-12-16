package history

import (
	"crypto/rand"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
)

type reservation struct {
	download  *Download
	start     Attempt
	singleUse *fileHistory // Only this publication can receive a refund.
}

type Store struct {
	mu       sync.RWMutex
	path     string
	files    map[string]*fileHistory
	active   map[string]reservation
	revision uint64
	err      error
}

// RecordShare stores a new share generation and resets its request allowance.
// A zero Link keeps the record as an archived/legacy entry. A failed save
// restores the complete previous entry.
func (s *Store) RecordShare(file File, link Link) error {
	if err := validateFileForLink(file, link); err != nil {
		return err
	}
	if err := validateLink(link); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.validateLinkUniqueness(file.Path, link); err != nil {
		return err
	}
	previous := s.files[file.Path]
	entry := &fileHistory{File: file, Link: link}
	if previous != nil {
		entry.Downloads = previous.Downloads
		entry.completed, entry.bytesSent = previous.completed, previous.bytesSent
	}
	s.files[file.Path] = entry
	if err := s.save(); err != nil {
		if previous != nil {
			s.files[file.Path] = previous
		} else {
			delete(s.files, file.Path)
		}
		return err
	}
	return nil
}

// Revoke disables the matching generation without deleting its stable Link.
// A stale generation or ID is an idempotent no-op. Accepted transfers keep
// their reservation, but a revoked single-use link is never re-enabled by a
// later clean interruption.
func (s *Store) Revoke(file File, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.files[file.Path]
	if entry == nil || !entry.File.SharedAt.Equal(file.SharedAt) || !entry.Link.Enabled || entry.Link.ID != id {
		return nil
	}
	entry.Link.Enabled = false
	if err := s.save(); err != nil {
		entry.Link.Enabled = true
		return err
	}
	return nil
}

// RefreshSource follows a verified remount, including its file history.
// A different item at the new path must never be overwritten.
func (s *Store) RefreshSource(previousPath string, file File) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.files[previousPath]
	if entry == nil || !entry.File.SharedAt.Equal(file.SharedAt) {
		return fmt.Errorf("找不到文件 %q 的当前分享版本", previousPath)
	}
	if err := validateFileForLink(file, entry.Link); err != nil {
		return err
	}
	if previousPath != file.Path {
		if s.files[file.Path] != nil {
			return fmt.Errorf("新路径 %q 已有共享记录", file.Path)
		}
		for _, r := range s.active {
			if r.download.File.Path == previousPath {
				return fmt.Errorf("原路径 %q 仍有下载正在结束", previousPath)
			}
		}
	}
	update := func(next File) {
		if entry.File.Path != next.Path {
			delete(s.files, entry.File.Path)
			s.files[next.Path] = entry
			for _, d := range entry.Downloads {
				d.File.Path = next.Path
			}
		}
		entry.File = next
	}
	previous := entry.File
	file.SharedAt, file.Limits = previous.SharedAt, previous.Limits
	update(file)
	if err := s.save(); err != nil {
		update(previous)
		return err
	}
	return nil
}

// Remove deletes the share and downloads for a stored File.Path. A failed save
// preserves the entry and its active reservations. Repeated removal succeeds.
func (s *Store) Remove(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.files[path]
	if entry != nil {
		delete(s.files, path)
		if err := s.save(); err != nil {
			s.files[path] = entry
			return err
		}
	}
	maps.DeleteFunc(s.active, func(_ string, r reservation) bool {
		return r.download.File.Path == path
	})
	return nil
}

// Files returns the latest share for each path with totals across its connections.
func (s *Store) Files() []Summary {
	s.mu.RLock()
	rows := make([]Summary, 0, len(s.files))
	for _, f := range s.files {
		rows = append(rows, f.summary())
	}
	s.mu.RUnlock()
	slices.SortFunc(rows, func(a, b Summary) int {
		if cmp := b.File.SharedAt.Compare(a.File.SharedAt); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.File.Path, b.File.Path)
	})
	return rows
}

// Lookup returns the latest share at path without scanning the history slice.
func (s *Store) Lookup(path string) (Summary, bool) {
	s.mu.RLock()
	entry := s.files[path]
	if entry == nil {
		s.mu.RUnlock()
		return Summary{}, false
	}
	row := entry.summary()
	s.mu.RUnlock()
	return row, true
}

// Downloads returns a snapshot ordered by the latest terminal connection.
func (s *Store) Downloads(path string) []Download {
	s.mu.RLock()
	entry := s.files[path]
	if entry == nil {
		s.mu.RUnlock()
		return nil
	}
	rows := make([]Download, len(entry.Downloads))
	for i, d := range entry.Downloads {
		row := *d
		row.Attempts = slices.Clone(d.Attempts)
		rows[len(rows)-1-i] = row
	}
	s.mu.RUnlock()
	slices.SortStableFunc(rows, func(a, b Download) int {
		return b.Attempts[len(b.Attempts)-1].EndedAt.Compare(a.Attempts[len(a.Attempts)-1].EndedAt)
	})
	return rows
}

// Begin reserves one group. For a counted current generation, the allowance
// and link state are saved before the caller sends any bytes.
func (s *Store) Begin(file File, start Attempt) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.files[file.Path]
	var singleUse *fileHistory
	if entry != nil && entry.File.SharedAt.Equal(file.SharedAt) && entry.File.Limits.MaxRequests > 0 {
		limit := entry.File.Limits.MaxRequests
		if entry.Link.ID != "" && !entry.Link.Enabled {
			return "", fmt.Errorf("文件 %q 的下载链接已关闭", file.Path)
		}
		if entry.UsedRequests >= limit {
			return "", fmt.Errorf("文件 %q 的下载次数已用尽", file.Path)
		}
		wasEnabled := entry.Link.Enabled
		entry.UsedRequests++
		if entry.File.Limits.SingleUse() {
			singleUse = entry
		} else if entry.UsedRequests == limit {
			entry.Link.Enabled = false
		}
		if err := s.save(); err != nil {
			entry.UsedRequests--
			entry.Link.Enabled = wasEnabled
			return "", err
		}
	}
	d := s.resume(file, start)
	if d == nil {
		d = &Download{ID: rand.Text(), File: file}
		for s.active[d.ID].download != nil {
			d.ID = rand.Text()
		}
	}
	s.active[d.ID] = reservation{download: d, start: start, singleUse: singleUse}
	return d.ID, nil
}

func (s *Store) resume(file File, start Attempt) *Download {
	entry := s.files[file.Path]
	if start.Offset <= 0 || entry == nil {
		return nil
	}
	var match *Download
	for _, d := range entry.Downloads {
		last := d.Attempts[len(d.Attempts)-1]
		if (last.Status != Interrupted && last.Status != Stopped) ||
			!last.sameClient(start) || !d.File.sameVersion(file) || !d.coversOffset(start.Offset) {
			continue
		}
		if match != nil {
			return nil
		}
		match = d
	}
	if match == nil {
		return nil
	}
	// An overlapping connection can also explain this Range. Its current byte
	// count is still owned by the HTTP handler until Finish, so keep it separate.
	for _, r := range s.active {
		if !r.start.sameClient(start) || !r.download.File.sameVersion(file) {
			continue
		}
		if r.download.coversOffset(start.Offset) || (r.start.Offset >= 0 && start.Offset > r.start.Offset &&
			uint64(start.Offset-r.start.Offset) <= r.start.TotalBytes) {
			return nil
		}
	}
	return match
}

// Finish keeps the terminal attempt in memory even when saving fails. The next
// successful save includes that attempt as well as the newer changes.
func (s *Store) Finish(id string, file File, attempt Attempt) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.active[id]
	if !ok || !r.download.File.sameVersion(file) {
		return fmt.Errorf("找不到文件 %q 的活动下载 %q", file.Path, id)
	}
	if !validAttemptStatus(attempt.Status) {
		return fmt.Errorf("下载 %q 的结束状态无效 %q", id, attempt.Status)
	}
	entry := s.files[file.Path]
	if entry == nil {
		entry = &fileHistory{File: file}
		s.files[file.Path] = entry
	}
	d := r.download
	entry.count(d, attempt)
	delete(s.active, id)
	if len(d.Attempts) == 0 {
		entry.Downloads = append(entry.Downloads, d)
	}
	d.Attempts = append(d.Attempts, attempt)
	if entry == r.singleUse {
		if attempt.Status == Completed {
			entry.Link.Enabled = false
		} else {
			entry.UsedRequests--
		}
	}
	return s.save()
}

func (s *Store) Revision() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revision
}

func (s *Store) Err() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.err
}
