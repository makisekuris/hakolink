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
	download *Download
	start    Attempt
}

type Store struct {
	mu       sync.RWMutex
	path     string
	files    map[string]*fileHistory
	active   map[string]reservation
	revision uint64
	err      error
}

func (s *Store) RecordShare(file File) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry, existed := s.files[file.Path]
	if !existed {
		entry = new(fileHistory)
		s.files[file.Path] = entry
	}
	previous, used := entry.File, entry.UsedRequests
	entry.File, entry.UsedRequests = file, 0
	if err := s.save(); err != nil {
		if existed {
			entry.File, entry.UsedRequests = previous, used
		} else {
			delete(s.files, file.Path)
		}
		return err
	}
	return nil
}

// Remove deletes the share and downloads for a stored File.Path. A failed save
// preserves the entry and its active reservations. Repeated removal succeeds.
func (s *Store) Remove(path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry := s.files[path]; entry != nil {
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
		rows = append(rows, Summary{
			File: f.File, HasRequests: len(f.Downloads) > 0, UsedRequests: f.UsedRequests,
			Completed: f.completed, BytesSent: f.bytesSent,
		})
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

// Begin reserves one group. A fresh group enters the visible history at Finish.
func (s *Store) Begin(file File, start Attempt) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.resume(file, start)
	if d == nil {
		d = &Download{ID: rand.Text(), File: file}
	}
	s.active[d.ID] = reservation{download: d, start: start}
	return d.ID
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
	switch attempt.Status {
	case Completed, Interrupted, Stopped, SourceModified:
	default:
		return fmt.Errorf("下载 %q 的结束状态无效 %q", id, attempt.Status)
	}
	delete(s.active, id)
	entry := s.files[file.Path]
	if entry == nil {
		entry = &fileHistory{File: file}
		s.files[file.Path] = entry
	}
	d := r.download
	if len(d.Attempts) == 0 {
		entry.Downloads = append(entry.Downloads, d)
	}
	d.Attempts = append(d.Attempts, attempt)
	entry.count(d, attempt)
	// Old links can finish writing history after this path has been shared again.
	if entry.File.SharedAt.Equal(file.SharedAt) && file.Limits.MaxRequests > 0 &&
		(!file.Limits.SingleUse() || attempt.Status == Completed) {
		entry.UsedRequests++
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
