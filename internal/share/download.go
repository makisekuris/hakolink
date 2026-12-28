package share

import (
	"context"
	"errors"
	"log"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"hakolink/internal/history"
)

type Transfer struct {
	eventID    uint64
	DownloadID string
	IP         string
	BytesSent  uint64
	TotalBytes uint64 // Response body length, including multipart range framing.
	Offset     int64  // Accepted starting offset, or -1 for suffix and multipart requests.
	StartedAt  time.Time
}

type Share struct {
	history.File
	ID           string
	LinkPath     string
	HasRequests  bool
	UsedRequests uint64 // Consumed from this link's allowance.
	Completed    uint64
	BytesSent    uint64
	Active       []Transfer
	Revoked      bool
	Source       SourceStatus
}

// Enabled includes shares waiting for a source to become available.
func (f Share) Enabled() bool { return f.ID != "" && !f.Revoked }

// Published reports whether the last source check allows a download. A
// waiting drive keeps the file's switch on but hides it from the group page.
func (f Share) Published() bool {
	return f.Enabled() && (f.Source.Kind == SourceOK || f.Source.Kind == SourceUnchecked)
}

type sharedFile struct {
	share       Share
	file        *os.File // Held only by checks and accepted requests.
	link        history.Link
	disposition string
	active      []*Transfer
	// Latest mount notification not yet consumed by an open operation.
	pendingVolume *VolumeEvent
	// Path checks for this generation apply in order. Readers watch contentChanged
	// independently, including after revocation or removal from the list.
	checkMu        sync.Mutex
	contentChanged context.Context
	cancelReaders  context.CancelFunc
	// One reference for the published link and one per request or source check.
	refs int
	// Set under both Server.historyMu and Server.mu. Draining requests on a
	// removed file are hidden from snapshots and no longer record history.
	removed bool
}

// Remove deletes the entry and its download history for the absolute path in
// Share.Path. Accepted requests keep their open file until they finish.
func (s *Server) Remove(path string) error {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	if err := s.store.Remove(path); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLiveFilesLocked(map[string]struct{}{path: {}})
	return nil
}

// RemoveFiles deletes the selected shares in one history edit, then revokes
// every live generation at each selected path. Accepted readers keep their
// descriptors and finish without recreating the removed history.
func (s *Server) RemoveFiles(files []history.Summary) error {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	if err := s.store.RemoveFiles(files); err != nil {
		return err
	}
	s.removeLiveFiles(files)
	return nil
}

// removeLiveFiles runs after a successful history edit. The caller holds
// historyMu so no new publication can become live between the two edits.
func (s *Server) removeLiveFiles(files []history.Summary) {
	paths := make(map[string]struct{}, len(files))
	for _, file := range files {
		paths[file.File.Path] = struct{}{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.removeLiveFilesLocked(paths)
}

// removeLiveFilesLocked marks every generation of the paths removed and
// revokes its published link. Matching by path also finds draining generations.
// The caller holds historyMu and mu. The store edit has already succeeded, so
// an in-use reader keeps its descriptor and finishDownload skips history.
func (s *Server) removeLiveFilesLocked(paths map[string]struct{}) {
	for _, f := range s.files {
		if _, ok := paths[f.share.Path]; !ok {
			continue
		}
		f.removed = true
		s.revoke(f)
	}
}

// Revoke also cancels a pending restore. Leave the switch on if the owner
// needs to retry a failed save.
func (s *Server) Revoke(id string) error {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := s.files[id]; f != nil && !f.share.Revoked {
		if err := s.store.Revoke(f.share.File, f.link.ID); err != nil {
			return err
		}
		s.revoke(f)
	}
	return nil
}

// retire permanently closes a link on expiry or a confirmed source change.
// A failed history write cannot make that source safe to serve.
func (s *Server) retire(f *sharedFile) {
	if !f.share.Revoked {
		s.revoke(f)
		if err := s.store.Revoke(f.share.File, f.link.ID); err != nil {
			log.Printf("保存共享链接失效状态失败（%v）", err)
		}
	}
}

func (s *Server) revoke(f *sharedFile) {
	if !f.share.Revoked {
		f.share.Revoked = true
		delete(s.byKey, f.link.ID)
		if s.watch != nil {
			if limit := f.share.Limits.MaxRequests; limit > 0 && f.share.UsedRequests == limit {
				s.watch.exhausted++
			}
			if len(s.byKey) == 0 {
				s.watch.notify()
			}
		}
		delete(s.byPath, f.share.Path)
		s.dropRef(f)
	}
}

// dropRef is called under s.mu. The final reference owns descriptor cleanup.
func (s *Server) dropRef(f *sharedFile) {
	f.refs--
	if f.refs == 0 {
		delete(s.files, f.share.ID)
	}
	// The link itself does not keep the disk busy between downloads.
	if f.file != nil && (f.refs == 0 || (f.refs == 1 && !f.share.Revoked)) {
		if err := f.file.Close(); err != nil {
			s.closeErr = errors.Join(s.closeErr, err)
		}
		f.file = nil
	}
	if f.refs == 1 && !f.share.Revoked && f.pendingVolume != nil && f.pendingVolume.Mounted {
		s.scheduleChecks([]*sharedFile{f})
	}
}

// snapshot copies live counters and readers while the server lock is held.
func (f *sharedFile) snapshot() Share {
	row := f.share
	row.Active = make([]Transfer, 0, len(f.active))
	for _, transfer := range f.active {
		row.Active = append(row.Active, *transfer)
	}
	return row
}

// downloadOpen runs under s.mu and releases the link's file reference on expiry.
func (s *Server) downloadOpen(f *sharedFile, now time.Time) bool {
	if f == nil || f.share.Revoked {
		return false
	}
	if expired(f.share.File, now) {
		s.retire(f)
		return false
	}
	return true
}

// acquireDownload keeps the file open across source checks and response writes.
// Register with Close under the same lock that protects the published link.
func (s *Server) acquireDownload(id string) *sharedFile {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.acquireDownloadLocked(s.byKey[id])
}

func (s *Server) acquireDownloadLocked(f *sharedFile) *sharedFile {
	if s.closed || !s.downloadOpen(f, time.Now()) {
		return nil
	}
	f.refs++
	s.inFlight.Add(1)
	return f
}

func (s *Server) releaseDownload(f *sharedFile) {
	s.mu.Lock()
	s.dropRef(f)
	s.mu.Unlock()
	s.inFlight.Done()
}

func (s *Server) Snapshot() []Share {
	s.mu.Lock()
	now := time.Now()
	rows := make([]Share, 0, len(s.files))
	for _, f := range s.files {
		if f.removed || (!s.downloadOpen(f, now) && len(f.active) == 0) {
			continue
		}
		rows = append(rows, f.snapshot())
	}
	s.mu.Unlock()
	slices.SortFunc(rows, func(a, b Share) int {
		if byName := strings.Compare(a.Name, b.Name); byName != 0 {
			return byName
		}
		return strings.Compare(a.ID, b.ID)
	})
	return rows
}
