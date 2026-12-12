package share

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"hakolink/internal/history"
	"hakolink/web"
)

const contentCheckInterval = 250 * time.Millisecond

func (s *Server) serveFile(out http.ResponseWriter, r *http.Request) {
	id, ok := strings.CutPrefix(r.URL.EscapedPath(), downloadPrefix)
	if !ok {
		http.NotFound(out, r)
		return
	}
	s.mu.Lock()
	f := s.files[id]
	if !s.downloadOpen(f, time.Now()) {
		s.mu.Unlock()
		serveLinkNotFound(out, r, web.DownloadLink)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		s.mu.Unlock()
		out.Header().Set("Allow", "GET, HEAD")
		http.Error(out, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	f.refs++
	s.inFlight.Add(1)
	s.mu.Unlock()

	w := &downloadWriter{ResponseWriter: out, server: s, file: f, request: r}
	defer w.release()
	s.checkSource(f)
	s.mu.Lock()
	open, unavailable := s.downloadOpen(f, time.Now()), f.share.Source.Kind == SourceUnavailable
	s.mu.Unlock()
	if !open {
		serveLinkNotFound(out, r, web.DownloadLink)
		return
	}
	if unavailable {
		http.Error(out, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return
	}
	out.Header().Add("Vary", "Accept")
	out.Header().Set("X-Content-Type-Options", "nosniff")
	if r.Method == http.MethodGet && r.Header.Get("Range") == "" &&
		r.URL.Query().Get("download") != "1" && acceptsHTML(r.Header.Values("Accept")) {
		web.ServeDownloadPage(out, r, f.share.Name, f.share.Size)
		return
	}
	// A single send completes with one whole-file response, including on retry.
	// Negotiate the landing page above using the client's original headers.
	if f.share.Limits.SingleUse() && r.Header.Get("Range") != "" {
		r = r.Clone(r.Context())
		r.Header.Del("Range")
	}
	if r.Method == http.MethodGet {
		ip, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			ip = r.RemoteAddr
		}
		w.reader = &Transfer{IP: ip, StartedAt: time.Now()}
		stopInterrupt := w.interruptOnChange()
		defer stopInterrupt()
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	content := io.NewSectionReader(f.file, 0, f.share.Size)
	http.ServeContent(w, r, f.share.Name, f.share.ModifiedAt, content)
	// ServeContent ignores io.CopyN's error. Abort the HTTP stream instead of
	// letting net/http flush a buffered body or signal orderly completion.
	if w.body && (w.sourceFailed || !w.checkContent()) {
		panic(http.ErrAbortHandler)
	}
	if w.active && !w.writeFailed && w.reader.BytesSent == w.reader.TotalBytes {
		// Flush catches failures on short responses still in net/http's buffer.
		err := http.NewResponseController(out).Flush()
		if f.contentChanged.Err() != nil {
			panic(http.ErrAbortHandler)
		}
		w.complete = err == nil || errors.Is(err, http.ErrNotSupported)
	}
}

type downloadWriter struct {
	http.ResponseWriter
	server       *Server
	file         *sharedFile
	request      *http.Request
	reader       *Transfer
	body         bool
	rejected     bool
	active       bool
	writeFailed  bool
	sourceFailed bool
	nextCheck    time.Time
	complete     bool
}

// ServeContent has selected a valid 200/206 file body. Reserve its place
// before sending headers, across all listeners and concurrent requests.
func (w *downloadWriter) beginDownload() int {
	s, f := w.server, w.file
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	limits := f.share.Limits
	if limits != (history.ShareLimits{}) && !s.downloadOpen(f, time.Now()) {
		return http.StatusNotFound
	}
	if limits.SingleUse() && len(f.active) > 0 {
		return http.StatusConflict
	}
	if !f.removed {
		w.reader.DownloadID = s.store.Begin(f.share.File, w.attempt())
		f.active = append(f.active, w.reader)
		w.active = true
	}
	if limits.MaxRequests > 1 {
		f.share.UsedRequests++
		if f.share.UsedRequests == limits.MaxRequests {
			s.revoke(f)
		}
	}
	return 0
}

func (w *downloadWriter) reject(status int) {
	for _, header := range []string{
		"Accept-Ranges", "Content-Disposition", "Content-Length", "Content-Range",
		"Content-Type", "ETag", "Last-Modified",
	} {
		w.Header().Del(header)
	}
	if status == http.StatusNotFound {
		serveLinkNotFound(w.ResponseWriter, w.request, web.DownloadLink)
		return
	}
	http.Error(w.ResponseWriter, "该链接正在发送文件，请稍后重试。", status)
}

// A slow peer may already be blocking a socket write when another request or
// the periodic check detects an edit. The deadline wakes that write immediately.
func (w *downloadWriter) interruptOnChange() func() {
	finished := make(chan struct{})
	stop := context.AfterFunc(w.file.contentChanged, func() {
		defer close(finished)
		err := http.NewResponseController(w.ResponseWriter).SetWriteDeadline(time.Now())
		if err != nil && !errors.Is(err, http.ErrNotSupported) && !errors.Is(err, net.ErrClosed) {
			log.Printf("中断已修改文件的下载失败（%v）", err)
		}
	})
	return func() {
		if !stop() {
			<-finished // A ResponseController must not outlive its handler.
		}
	}
}

func (w *downloadWriter) checkContent() bool {
	_, status := w.file.inspectContent()
	if status.Kind == SourceOK {
		w.nextCheck = time.Now().Add(contentCheckInterval)
		return true
	}
	w.sourceFailed = true
	w.server.mu.Lock()
	w.server.applySource(w.file, status)
	w.server.mu.Unlock()
	return false
}

func (w *downloadWriter) WriteHeader(status int) {
	if status == http.StatusOK || status == http.StatusPartialContent {
		w.Header().Set("Content-Disposition", w.file.disposition)
		if w.file.share.Limits.SingleUse() {
			w.Header().Del("Accept-Ranges")
		}
		if w.reader != nil {
			length, err := strconv.ParseUint(w.Header().Get("Content-Length"), 10, 64)
			if err != nil {
				panic(fmt.Errorf("invalid Content-Length from http.ServeContent: %w", err))
			}
			w.reader.TotalBytes = length
			w.reader.Offset = responseOffset(status, w.request.Header.Get("Range"), w.Header().Get("Content-Range"))
			if rejection := w.beginDownload(); rejection != 0 {
				w.rejected = true
				w.reject(rejection)
				return
			}
			w.body = true
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func responseOffset(status int, requested, accepted string) int64 {
	if status == http.StatusOK {
		return 0
	}
	spec, ok := strings.CutPrefix(requested, "bytes=")
	if !ok || strings.Contains(spec, ",") {
		return -1
	}
	start, _, hasDash := strings.Cut(spec, "-")
	offset, err := strconv.ParseInt(strings.TrimSpace(start), 10, 64)
	// ServeContent emits a canonical Content-Range for an accepted single
	// range. A suffix request has no explicit starting offset.
	if !hasDash || err != nil || offset < 0 || !strings.HasPrefix(accepted, fmt.Sprintf("bytes %d-", offset)) {
		return -1
	}
	return offset
}

func (w *downloadWriter) attempt() history.Attempt {
	return history.Attempt{
		IP: w.reader.IP, UserAgent: w.request.UserAgent(), StartedAt: w.reader.StartedAt,
		Offset: w.reader.Offset, BytesSent: w.reader.BytesSent, TotalBytes: w.reader.TotalBytes,
	}
}

func (w *downloadWriter) Write(body []byte) (int, error) {
	if w.rejected {
		return 0, http.ErrAbortHandler
	}
	if w.body {
		final := w.reader.BytesSent+uint64(len(body)) == w.reader.TotalBytes
		if w.file.contentChanged.Err() != nil || final || !time.Now().Before(w.nextCheck) {
			if !w.checkContent() {
				return 0, http.ErrAbortHandler
			}
		}
	}
	n, err := w.ResponseWriter.Write(body)
	if w.active {
		w.server.mu.Lock()
		w.file.share.BytesSent += uint64(n)
		w.reader.BytesSent += uint64(n)
		w.server.mu.Unlock()
		if err != nil || n != len(body) {
			w.writeFailed = true
		}
	}
	return n, err
}

func (w *downloadWriter) release() {
	s := w.server
	defer s.inFlight.Done()
	s.mu.Lock()
	if w.active {
		attempt := w.attempt()
		attempt.EndedAt = time.Now()
		switch {
		case w.file.contentChanged.Err() != nil:
			attempt.Status = history.SourceModified
		case w.complete:
			attempt.Status = history.Completed
		case s.closed:
			attempt.Status = history.Stopped
		default:
			attempt.Status = history.Interrupted
		}
		w.file.share.HasRequests = true
		if w.file.share.Limits.SingleUse() && attempt.Status == history.Completed {
			w.file.share.UsedRequests++
			s.revoke(w.file)
		}
		// Keep the live reader visible until its history entry is available.
		// Other downloads can update their progress while the store saves it.
		s.mu.Unlock()
		s.historyMu.Lock()
		if !w.file.removed {
			if err := s.store.Finish(w.reader.DownloadID, w.file.share.File, attempt); err != nil {
				log.Printf("保存下载记录失败（%v）", err)
			}
		}
		s.historyMu.Unlock()
		s.mu.Lock()
		index := slices.Index(w.file.active, w.reader)
		w.file.active = slices.Delete(w.file.active, index, index+1)
		if attempt.Status == history.Completed {
			w.file.share.Completed++
		}
	}
	s.dropRef(w.file)
	s.mu.Unlock()
}
