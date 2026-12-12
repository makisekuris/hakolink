// Package share serves selected files and receives uploads on local IPv4 addresses.
package share

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"hakolink/internal/history"
	"hakolink/internal/lan"
)

type Transfer struct {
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

type sharedFile struct {
	share       Share
	file        *os.File
	disposition string
	active      []*Transfer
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

type Server struct {
	addresses    []lan.Address
	port         uint16
	bindFailures []error
	http         *http.Server
	serveDone    chan error
	store        *history.Store

	// Order publishing, removal and HTTP history writes across the store and
	// the live links. Take historyMu before mu. Body writes only need mu.
	historyMu sync.Mutex
	mu        sync.Mutex
	files     map[string]*sharedFile
	byPath    map[string]*sharedFile // Published links, including temporarily unavailable sources.
	inbox     inbox
	closed    bool
	inFlight  sync.WaitGroup
	closeOnce sync.Once
	closeErr  error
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
	for _, f := range s.files {
		if f.share.Path == path {
			f.removed = true
			s.revoke(f)
		}
	}
	return nil
}

// Revoke rejects new requests immediately. Accepted requests keep their handle.
func (s *Server) Revoke(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if f := s.files[id]; f != nil {
		s.revoke(f)
	}
}

func (s *Server) revoke(f *sharedFile) {
	if !f.share.Revoked {
		f.share.Revoked = true
		delete(s.byPath, f.share.Path)
		s.dropRef(f)
	}
}

// dropRef is called under s.mu. The final reference owns descriptor cleanup.
func (s *Server) dropRef(f *sharedFile) {
	f.refs--
	if f.refs == 0 {
		delete(s.files, f.share.ID)
		if err := f.file.Close(); err != nil {
			s.closeErr = errors.Join(s.closeErr, err)
		}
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
	if hours := f.share.Limits.LifetimeHours; hours > 0 && !now.Before(f.share.SharedAt.Add(time.Duration(hours)*time.Hour)) {
		s.revoke(f)
		return false
	}
	return true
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

// Close interrupts connections and waits for accepted requests and outstanding
// file selections to release their descriptors. It is safe to call repeatedly.
func (s *Server) Close() error {
	s.closeOnce.Do(func() {
		s.historyMu.Lock()
		s.mu.Lock()
		s.closed = true
		now := time.Now()
		for _, session := range s.inbox.sessions {
			s.inbox.revoke(session, now)
		}
		for _, f := range s.files {
			s.revoke(f)
		}
		s.mu.Unlock()
		s.historyMu.Unlock()
		closeErr := s.http.Close()
		// Serve closes its listener even if Close ran before it registered.
		for range s.addresses {
			if err := <-s.serveDone; !errors.Is(err, http.ErrServerClosed) {
				closeErr = errors.Join(closeErr, err)
			}
		}
		s.inFlight.Wait()
		s.closeErr = errors.Join(s.closeErr, closeErr, s.store.Err())
	})
	return s.closeErr
}
