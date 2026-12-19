package share

import (
	"crypto/rand"
	"io"
	"log"
	"net/http"
	"net/url"
	"time"

	"hakolink/web"
)

const (
	groupBatchHeader       = "HakoLink-Batch"
	groupBatchStartTimeout = 20 * time.Second
)

// Each page runs its own queue. A ticket pairs one control POST with the
// corresponding native browser GET, even for concurrent requests for the
// same file from the same address.
type groupBatchTicket struct {
	key, entry, token string
	done              chan bool
}

func (s *Server) offerGroupBatch(key, entry string) (*groupBatchTicket, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, http.StatusGone
	}
	// Check only saved and live metadata here. The GET pins the source,
	// verifies it and rechecks membership before spending any allowance.
	member, ok := s.store.OpenGroupMember(key, entry)
	f := s.currentMemberLocked(member)
	now := time.Now()
	if !ok || !s.downloadOpen(f, now) {
		// A missing member can be skipped. A closed group ends the queue.
		if _, members := s.liveGroupLocked(key, now); len(members) == 0 {
			return nil, http.StatusGone
		}
		return nil, http.StatusNotFound
	}
	if !f.share.Published() {
		return nil, http.StatusNotFound
	}
	if s.pendingBatch == nil {
		s.pendingBatch = make(map[string]*groupBatchTicket)
	}
	token := rand.Text()
	for s.pendingBatch[token] != nil {
		token = rand.Text()
	}
	ticket := &groupBatchTicket{key: key, entry: entry, token: token, done: make(chan bool, 1)}
	s.pendingBatch[token] = ticket
	return ticket, http.StatusOK
}

// A timeout or cancellation can withdraw only this POST's unclaimed ticket.
func (s *Server) withdrawGroupBatch(ticket *groupBatchTicket) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pendingBatch[ticket.token] != ticket {
		return false
	}
	delete(s.pendingBatch, ticket.token)
	return true
}

func (s *Server) serveGroupBatch(w http.ResponseWriter, r *http.Request, key, entry string) {
	setPrivateLinkHeaders(w.Header())
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	if len(r.Header.Values(groupBatchHeader)) != 1 || r.Header.Get(groupBatchHeader) != "1" ||
		http.NewCrossOriginProtection().Check(r) != nil {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	if r.ContentLength != 0 {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	ticket, status := s.offerGroupBatch(key, entry)
	if status != http.StatusOK {
		http.Error(w, http.StatusText(status), status)
		return
	}
	defer s.withdrawGroupBatch(ticket)
	if err := s.reportGroupBatch(w, r, ticket); err != nil && r.Context().Err() == nil {
		log.Printf("发送分组下载状态失败（%v）", err)
	}
}

func (s *Server) reportGroupBatch(w http.ResponseWriter, r *http.Request, ticket *groupBatchTicket) error {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set(groupBatchHeader, ticket.token)
	// Deliver the ticket before waiting for the browser to request the file.
	if _, err := io.WriteString(w, "\n"); err != nil {
		return err
	}
	if err := http.NewResponseController(w).Flush(); err != nil {
		return err
	}

	timer := time.NewTimer(groupBatchStartTimeout)
	defer timer.Stop()
	var result string
	for result == "" {
		select {
		case <-r.Context().Done():
			return r.Context().Err()
		case <-timer.C:
			if s.withdrawGroupBatch(ticket) {
				result = "blocked"
			}
		case sent := <-ticket.done:
			result = "failed"
			if sent {
				result = "sent"
			}
		}
	}
	_, err := io.WriteString(w, result)
	return err
}

func (s *Server) claimGroupBatch(key, entry, token string) *groupBatchTicket {
	s.mu.Lock()
	defer s.mu.Unlock()
	ticket := s.pendingBatch[token]
	if ticket == nil || ticket.key != key || ticket.entry != entry {
		return nil
	}
	delete(s.pendingBatch, token)
	return ticket
}

func (s *Server) serveGroupFile(w http.ResponseWriter, r *http.Request, key, entry string) {
	query, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		serveLinkNotFound(w, r, web.DownloadLink)
		return
	}
	var sent bool
	if tokens, batch := query["batch"]; batch {
		if r.Method != http.MethodGet || len(tokens) != 1 {
			serveLinkNotFound(w, r, web.DownloadLink)
			return
		}
		ticket := s.claimGroupBatch(key, entry, tokens[0])
		if ticket == nil {
			serveLinkNotFound(w, r, web.DownloadLink)
			return
		}
		// This runs after history finalization and descriptor release, even
		// when a changed source aborts the stream with http.ErrAbortHandler.
		defer func() { ticket.done <- sent }()
	}
	f, access := s.acquireGroupDownload(key, entry)
	sent = s.serveFile(w, r, f, access)
}
