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

// A browser saves each file through a normal download link. A separate POST
// lets the page wait for that send to finish without reading file data in JS.
// Only the current file lives on the server. The page owns the remaining list.
type groupBatchSlot struct {
	key, entry, token string
	claimed           bool
	done              chan bool
}

func (s *Server) offerGroupBatch(key, entry string) (*groupBatchSlot, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, open := s.store.OpenGroup(key); s.closed || !open {
		return nil, http.StatusGone
	}
	if s.batch != nil {
		return nil, http.StatusTooManyRequests
	}
	// Check only saved and live metadata here. The GET pins the source,
	// verifies it and rechecks membership before spending any allowance.
	member, ok := s.store.OpenGroupMember(key, entry)
	if !ok {
		return nil, http.StatusNotFound
	}
	f := s.currentMemberLocked(member)
	if !s.downloadOpen(f, time.Now()) || !f.share.Published() {
		return nil, http.StatusNotFound
	}
	s.batch = &groupBatchSlot{key: key, entry: entry, token: rand.Text(), done: make(chan bool, 1)}
	return s.batch, http.StatusOK
}

// Once the browser takes the slot, only the download handler may release it.
// Closing the tab or stopping the queue leaves the current download alone.
func (s *Server) withdrawGroupBatch(slot *groupBatchSlot) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.batch != slot || slot.claimed {
		return false
	}
	s.batch = nil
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
	// Don't take the only slot while waiting for a request body to drain.
	if r.ContentLength != 0 {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}
	slot, status := s.offerGroupBatch(key, entry)
	if status != http.StatusOK {
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "1")
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	defer s.withdrawGroupBatch(slot)
	if err := s.reportGroupBatch(w, r, slot); err != nil && r.Context().Err() == nil {
		log.Printf("发送分组下载状态失败（%v）", err)
	}
}

func (s *Server) reportGroupBatch(w http.ResponseWriter, r *http.Request, slot *groupBatchSlot) error {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Accel-Buffering", "no")
	w.Header().Set(groupBatchHeader, slot.token)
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
			if s.withdrawGroupBatch(slot) {
				result = "blocked"
			}
		case sent := <-slot.done:
			result = "failed"
			if sent {
				result = "sent"
			}
		}
	}
	_, err := io.WriteString(w, result)
	return err
}

func (s *Server) claimGroupBatch(key, entry, token string) *groupBatchSlot {
	s.mu.Lock()
	defer s.mu.Unlock()
	slot := s.batch
	if slot == nil || slot.claimed || slot.key != key || slot.entry != entry || slot.token != token {
		return nil
	}
	slot.claimed = true
	return slot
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
		slot := s.claimGroupBatch(key, entry, tokens[0])
		if slot == nil {
			serveLinkNotFound(w, r, web.DownloadLink)
			return
		}
		// This runs after history finalization and descriptor release, even
		// when a changed source aborts the stream with http.ErrAbortHandler.
		defer func() {
			s.mu.Lock()
			s.batch = nil
			s.mu.Unlock()
			slot.done <- sent
		}()
	}
	f, access := s.acquireGroupDownload(key, entry)
	sent = s.serveFile(w, r, f, access)
}
