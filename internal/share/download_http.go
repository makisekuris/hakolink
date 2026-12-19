package share

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"hakolink/web"
)

const contentCheckInterval = 250 * time.Millisecond

func (s *Server) serveDownload(out http.ResponseWriter, r *http.Request, id string) {
	// Link previews and the browser landing page only need saved metadata.
	// Do not pin a descriptor or wake a sleeping drive until a file request.
	if r.Method == http.MethodGet && r.Header.Get("Range") == "" &&
		r.URL.Query().Get("download") != "1" && acceptsHTML(r.Header.Values("Accept")) {
		s.mu.Lock()
		f := s.byKey[id]
		if s.closed || !s.downloadOpen(f, time.Now()) {
			s.mu.Unlock()
			serveLinkNotFound(out, r, web.DownloadLink)
			return
		}
		name, size := f.share.Name, f.share.Size
		s.mu.Unlock()
		setPrivateLinkHeaders(out.Header())
		out.Header().Set("Vary", "Accept")
		web.ServeDownloadPage(out, r, name, size)
		return
	}
	s.serveFile(out, r, s.acquireDownload(id), nil)
}

// Direct and group downloads share the same pinned publication and accounting.
// The group route always sends the file, even for a browser's HTML request.
// The result reports a complete send, not whether the browser saved the file.
func (s *Server) serveFile(out http.ResponseWriter, r *http.Request, f *sharedFile, group *groupDownload) bool {
	if f == nil {
		serveLinkNotFound(out, r, web.DownloadLink)
		return false
	}
	defer s.releaseDownload(f)
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		setPrivateLinkHeaders(out.Header())
		out.Header().Set("Allow", "GET, HEAD")
		http.Error(out, "Method Not Allowed", http.StatusMethodNotAllowed)
		return false
	}

	open, source := s.checkSource(f)
	if !open {
		serveLinkNotFound(out, r, web.DownloadLink)
		return false
	}
	if source == SourceUnavailable || source == SourceWaiting {
		if group != nil && !s.groupDownloadOpen(f, group) {
			serveLinkNotFound(out, r, web.DownloadLink)
			return false
		}
		setPrivateLinkHeaders(out.Header())
		http.Error(out, http.StatusText(http.StatusServiceUnavailable), http.StatusServiceUnavailable)
		return false
	}
	if group == nil {
		out.Header().Add("Vary", "Accept")
	}
	out.Header().Set("X-Content-Type-Options", "nosniff")
	// A single send completes with one whole-file response, including on retry.
	// Negotiate the landing page above using the client's original headers.
	if f.share.Limits.SingleUse() && r.Header.Get("Range") != "" {
		r = r.Clone(r.Context())
		r.Header.Del("Range")
	}
	w := &downloadWriter{ResponseWriter: out, server: s, file: f, request: r, group: group}
	if r.Method == http.MethodGet {
		w.transfer = Transfer{IP: peerIP(r), StartedAt: time.Now()}
		defer func() {
			if w.transfer.tracked() {
				s.finishDownload(f, &w.transfer, r.UserAgent(), w.complete)
			}
		}()
		stopInterrupt := w.interruptOnChange()
		defer stopInterrupt()
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Cache-Control", "no-store")
	content := io.NewSectionReader(f.file, 0, f.share.Size)
	http.ServeContent(w, r, f.share.Name, f.share.ModifiedAt, content)
	if w.admission != downloadAccepted {
		return false
	}
	// ServeContent ignores io.CopyN's error. Abort the HTTP stream instead of
	// letting net/http flush a buffered body or signal orderly completion.
	if w.sourceFailed || !w.checkContent() {
		panic(http.ErrAbortHandler)
	}
	if w.transfer.tracked() && !w.writeFailed && w.transfer.BytesSent == w.transfer.TotalBytes {
		// Flush catches failures on short responses still in net/http's buffer.
		err := http.NewResponseController(out).Flush()
		if f.contentChanged.Err() != nil {
			panic(http.ErrAbortHandler)
		}
		w.complete = err == nil || errors.Is(err, http.ErrNotSupported)
	}
	return w.complete
}

type downloadWriter struct {
	http.ResponseWriter
	server       *Server
	file         *sharedFile
	group        *groupDownload
	request      *http.Request
	transfer     Transfer
	admission    downloadAdmission
	writeFailed  bool
	sourceFailed bool
	nextCheck    time.Time
	complete     bool
}

func (w *downloadWriter) reject() {
	for _, header := range []string{
		"Accept-Ranges", "Content-Disposition", "Content-Length", "Content-Range",
		"Content-Type", "ETag", "Last-Modified",
	} {
		w.Header().Del(header)
	}
	if w.admission == downloadClosed {
		serveLinkNotFound(w.ResponseWriter, w.request, web.DownloadLink)
		return
	}
	if w.admission == downloadUnavailable {
		http.Error(w.ResponseWriter, "暂时无法开始下载，请稍后重试。", http.StatusServiceUnavailable)
		return
	}
	http.Error(w.ResponseWriter, "该链接正在发送文件，请稍后重试。", http.StatusConflict)
}

// A slow peer may already be blocking a socket write when a drive disconnects
// or another reader detects an edit. The deadline wakes that write immediately.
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
	if !w.server.checkDownloadContent(w.file) {
		w.sourceFailed = true
		return false
	}
	w.nextCheck = time.Now().Add(contentCheckInterval)
	return true
}

func (w *downloadWriter) WriteHeader(status int) {
	if w.group != nil {
		// ServeContent strips Cache-Control from its range error responses.
		setPrivateLinkHeaders(w.Header())
	}
	if status == http.StatusOK || status == http.StatusPartialContent {
		w.Header().Set("Content-Disposition", w.file.disposition)
		if w.file.share.Limits.SingleUse() {
			w.Header().Del("Accept-Ranges")
		}
		if w.request.Method == http.MethodGet {
			length, err := strconv.ParseUint(w.Header().Get("Content-Length"), 10, 64)
			if err != nil {
				panic(fmt.Errorf("invalid Content-Length from http.ServeContent: %w", err))
			}
			w.transfer.TotalBytes = length
			w.transfer.Offset = responseOffset(status, w.request.Header.Get("Range"), w.Header().Get("Content-Range"))
			w.admission = w.server.beginDownload(w.file, &w.transfer, w.request.UserAgent(), w.group)
		}
	}
	if w.group != nil && w.admission != downloadAccepted && w.admission != downloadClosed &&
		!w.server.groupDownloadOpen(w.file, w.group) {
		w.admission = downloadClosed
	}
	if w.admission != noDownload && w.admission != downloadAccepted {
		w.reject()
		return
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

func (w *downloadWriter) Write(body []byte) (int, error) {
	switch w.admission {
	case noDownload:
		return w.ResponseWriter.Write(body) // ServeContent's own error response.
	case downloadAccepted:
		final := w.transfer.BytesSent+uint64(len(body)) == w.transfer.TotalBytes
		if w.file.contentChanged.Err() != nil || final || !time.Now().Before(w.nextCheck) {
			if !w.checkContent() {
				return 0, http.ErrAbortHandler
			}
		}
	default:
		return 0, http.ErrAbortHandler
	}
	n, err := w.ResponseWriter.Write(body)
	if w.transfer.tracked() {
		w.server.recordSent(w.file, &w.transfer, n)
		if err != nil || n != len(body) {
			w.writeFailed = true
		}
	}
	return n, err
}
