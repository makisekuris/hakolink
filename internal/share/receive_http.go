package share

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"hakolink/web"
)

const (
	maxReceiveMisses   = 8 // Per peer per minute across all receive links.
	maxReceiveRequests = 4
	receiveReadTimeout = 10 * time.Minute
)

func (s *Server) serveHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.EscapedPath()
	if !strings.HasPrefix(path, receivePrefix) {
		s.serveFile(w, r)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		ip = r.RemoteAddr
	}
	session, status := s.authorizeReceive(path, ip, r.Method)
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
	switch r.Method {
	case http.MethodGet, http.MethodHead:
		web.ServeReceivePage(w, r, session.MaxBytes, session.ExpiresAt, session.uploadToken)
	case http.MethodPost:
		defer func() {
			s.mu.Lock()
			session.inFlight--
			s.mu.Unlock()
			s.inFlight.Done()
		}()
		s.serveReceivePost(w, r, session, ip)
	default:
		w.Header().Set("Allow", "GET, HEAD, POST")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
	}
}

// Rate-limit before checking the key once a peer has used its guesses, so a
// throttled peer cannot distinguish the correct key. Count the socket peer
// even when a proxy supplies forwarding headers.
func (s *Server) authorizeReceive(path, ip, method string) (*receiveSession, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || len(s.inbox.sessions) == 0 {
		return nil, http.StatusNotFound
	}
	now := time.Now()
	if !now.Before(s.inbox.guessWindow) {
		s.inbox.misses = make(map[string]int)
		s.inbox.guessWindow = now.Add(time.Minute)
	}
	if s.inbox.misses[ip] >= maxReceiveMisses {
		return nil, http.StatusTooManyRequests
	}
	session := s.inbox.byPath[path]
	if session == nil {
		s.inbox.misses[ip]++
		return nil, http.StatusNotFound
	}
	if !s.inbox.isOpen(session, now) {
		return nil, http.StatusNotFound
	}
	if method == http.MethodPost {
		if session.inFlight >= maxReceiveRequests {
			return nil, http.StatusTooManyRequests
		}
		session.inFlight++
		s.inFlight.Add(1)
	}
	return session, http.StatusOK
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

func (s *Server) serveReceivePost(w http.ResponseWriter, r *http.Request, session *receiveSession, ip string) {
	if !session.acceptsUploadOrigin(r) {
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
	if size > session.MaxBytes {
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
	s.receiveFile(w, r, session, ip, name)
}

func (s *Server) receiveFile(w http.ResponseWriter, r *http.Request, session *receiveSession, ip, name string) {
	firstDeadline := time.Now().Add(receiveReadTimeout)
	if !session.ExpiresAt.IsZero() && session.ExpiresAt.Before(firstDeadline) {
		firstDeadline = session.ExpiresAt
	}
	body := bufio.NewReader(&receiveReader{
		controller: http.NewResponseController(w), body: r.Body, deadline: firstDeadline,
	})
	// Arrival of headers alone cannot keep the link open or trigger a notification.
	_, err := body.Peek(1)
	s.mu.Lock()
	now := time.Now()
	if !s.inbox.isOpen(session, now) {
		s.mu.Unlock()
		http.NotFound(w, r)
		return
	}
	if err != nil && (!errors.Is(err, io.EOF) || r.ContentLength > 0) {
		s.mu.Unlock()
		if errors.Is(err, os.ErrDeadlineExceeded) {
			http.Error(w, "Request Timeout", http.StatusRequestTimeout)
			return
		}
		http.Error(w, "Incomplete upload", http.StatusBadRequest)
		return
	}
	s.inbox.lastFileID++
	started := ReceivedFile{
		ID:   s.inbox.lastFileID,
		Name: name, Directory: session.Directory, IP: ip, StartedAt: now,
		Total: r.ContentLength, Status: ReceiveActive,
	}
	fileIndex := len(session.Files)
	session.Files = append(session.Files, started)
	s.inbox.revision++
	s.mu.Unlock()
	if session.onStart != nil {
		session.onStart(started)
	}
	savedName, err := saveReceived(r.Context(), session.Directory, name, body, r.ContentLength, session.MaxBytes, func(delta int64) error {
		s.mu.Lock()
		defer s.mu.Unlock()
		session.Files[fileIndex].Bytes += delta
		if !session.removed {
			s.inbox.revision++
		}
		if s.closed {
			return net.ErrClosed
		}
		return nil
	})
	s.mu.Lock()
	file := &session.Files[fileIndex]
	if err != nil {
		file.Status, file.Error = ReceiveFailed, err.Error()
	} else {
		file.Status, file.SavedName = ReceiveSaved, savedName
	}
	file.FinishedAt = time.Now()
	size := file.Bytes
	if !session.removed {
		s.inbox.revision++
	}
	s.mu.Unlock()
	if err != nil {
		status := http.StatusInternalServerError
		switch {
		case errors.Is(err, net.ErrClosed):
			panic(http.ErrAbortHandler)
		case errors.Is(err, errReceiveTooLarge):
			status = http.StatusRequestEntityTooLarge
		case errors.Is(err, os.ErrDeadlineExceeded):
			status = http.StatusRequestTimeout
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
