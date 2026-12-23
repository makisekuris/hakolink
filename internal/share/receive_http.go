package share

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"

	"hakolink/web"
)

const (
	maxReceiveMisses   = 8 // Per peer per minute across all receive links.
	maxReceiveRequests = 4
	receiveReadTimeout = 10 * time.Minute
)

type receiveAuthorization struct {
	session   *receiveSession
	expiresAt time.Time // Renewal can change the session deadline after authorization.
}

func (s *Server) serveReceive(w http.ResponseWriter, r *http.Request, path string) {
	setPrivateLinkHeaders(w.Header())
	ip := peerIP(r)
	auth, status := s.authorizeReceive(path, ip, r.Method)
	if status != http.StatusOK {
		if status == http.StatusNotFound {
			serveLinkNotFound(w, r, web.ReceiveLink)
			return
		}
		if status == http.StatusTooManyRequests {
			w.Header().Set("Retry-After", "60")
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	session := auth.session
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		web.ServeReceivePage(w, r, session.MaxBytes, auth.expiresAt, session.uploadToken)
	case http.MethodPost:
		defer func() {
			s.mu.Lock()
			session.inFlight--
			s.mu.Unlock()
			s.inFlight.Done()
		}()
		s.serveReceivePost(w, r, auth, ip)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

// Rate-limit before checking the key once a peer has used its guesses, so a
// throttled peer cannot distinguish the correct key. Count the socket peer
// even when a proxy supplies forwarding headers.
func (s *Server) authorizeReceive(path, ip, method string) (receiveAuthorization, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || len(s.inbox.sessions) == 0 {
		return receiveAuthorization{}, http.StatusNotFound
	}
	now := time.Now()
	if !now.Before(s.inbox.guessWindow) {
		s.inbox.misses = make(map[string]int)
		s.inbox.guessWindow = now.Add(time.Minute)
	}
	if s.inbox.misses[ip] >= maxReceiveMisses {
		return receiveAuthorization{}, http.StatusTooManyRequests
	}
	session := s.inbox.byPath[path]
	if session == nil {
		s.inbox.misses[ip]++
		return receiveAuthorization{}, http.StatusNotFound
	}
	if !s.inbox.isOpen(session, now) {
		return receiveAuthorization{}, http.StatusNotFound
	}
	if method == http.MethodPost {
		if session.inFlight >= maxReceiveRequests {
			return receiveAuthorization{}, http.StatusTooManyRequests
		}
		session.inFlight++
		s.inFlight.Add(1)
	}
	return receiveAuthorization{session: session, expiresAt: session.ExpiresAt}, http.StatusOK
}

type receiveReader struct {
	controller *http.ResponseController
	body       io.Reader
	deadline   time.Time // The first read also observes the link's expiry, if set.
}

// Limit a stalled read without imposing a total deadline on a large file.
func (r *receiveReader) Read(p []byte) (int, error) {
	err := r.controller.SetReadDeadline(r.deadline)
	if err != nil && !errors.Is(err, http.ErrNotSupported) {
		return 0, err
	}
	n, err := r.body.Read(p)
	r.deadline = time.Now().Add(receiveReadTimeout)
	return n, err
}

func (s *Server) serveReceivePost(w http.ResponseWriter, r *http.Request, auth receiveAuthorization, ip string) {
	if !auth.session.acceptsUploadOrigin(r) {
		http.Error(w, "Forbidden", http.StatusForbidden)
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/octet-stream" {
		http.Error(w, "Expected application/octet-stream", http.StatusUnsupportedMediaType)
		return
	}
	// A browser can lose an early HTTP error while it is still writing a large
	// body. Let it run the same checks first without sending the file.
	query := r.URL.Query()
	name, size := query.Get("name"), r.ContentLength
	check := query.Has("check")
	if check {
		proposed, err := strconv.ParseUint(query.Get("size"), 10, 63)
		if err != nil || query.Has("name") || r.ContentLength != 0 {
			http.Error(w, "Invalid upload check", http.StatusBadRequest)
			return
		}
		name, size = query.Get("check"), int64(proposed)
	}
	if !validReceiveName(name) {
		http.Error(w, "Invalid file name", http.StatusBadRequest)
		return
	}
	if size > auth.session.MaxBytes {
		http.Error(w, "File too large", http.StatusRequestEntityTooLarge)
		return
	}
	if check {
		// Chrome may replay a POST on a reused connection if it loses the
		// receipt. Keep the file off the connection used for this check.
		w.Header().Set("Connection", "close")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.serveUpload(w, r, auth, ip, name)
}

func (s *Server) serveUpload(w http.ResponseWriter, r *http.Request, auth receiveAuthorization, ip, name string) {
	firstDeadline := time.Now().Add(receiveReadTimeout)
	if !auth.expiresAt.IsZero() && auth.expiresAt.Before(firstDeadline) {
		firstDeadline = auth.expiresAt
	}
	body := &receiveReader{
		controller: http.NewResponseController(w), body: r.Body, deadline: firstDeadline,
	}
	savedName, size, err := s.receiveTransfer(r.Context(), auth.session, ip, name, body, r.ContentLength)
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, net.ErrClosed):
			panic(http.ErrAbortHandler)
		case errors.Is(err, errReceiveUnavailable):
			http.NotFound(w, r)
			return
		case errors.Is(err, errReceiveBusy):
			status = http.StatusConflict
		case errors.Is(err, os.ErrDeadlineExceeded):
			status = http.StatusRequestTimeout
		case errors.Is(err, errReceiveFirstByte):
			http.Error(w, "Incomplete upload", http.StatusBadRequest)
			return
		case errors.Is(err, errReceiveTooLarge):
			status = http.StatusRequestEntityTooLarge
		case errors.Is(err, errReceiveInput):
			status = http.StatusBadRequest
		}
		http.Error(w, http.StatusText(status), status)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusCreated)
	if err := json.NewEncoder(w).Encode(struct {
		Name string `json:"name"`
		Size int64  `json:"sizeBytes"`
	}{savedName, size}); err != nil {
		log.Printf("发送上传回执失败：%v", err)
	}
}
