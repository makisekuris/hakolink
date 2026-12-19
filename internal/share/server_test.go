package share

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"

	"hakolink/internal/history"
	"hakolink/internal/lan"
)

func memoryStore(t *testing.T) *history.Store {
	t.Helper()
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func handlerServer(t *testing.T) *Server {
	t.Helper()
	s := &Server{
		addresses: []lan.Address{lan.Loopback()}, port: 8000, store: memoryStore(t),
		files: make(map[string]*sharedFile), byKey: make(map[string]*sharedFile), byPath: make(map[string]*sharedFile),
	}
	t.Cleanup(func() {
		for _, f := range s.Snapshot() {
			s.Revoke(f.ID)
		}
	})
	return s
}

func addFile(t *testing.T, s *Server, name string, data []byte) (string, Share) {
	t.Helper()
	return addLimitedFile(t, s, name, data, history.ShareLimits{})
}

func addLimitedFile(t *testing.T, s *Server, name string, data []byte, limits history.ShareLimits) (string, Share) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := s.ShareWithLimits(path, limits)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Revoke(f.ID) })
	return path, f
}

func request(s *Server, method, url string, headers map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, url, nil)
	for key, value := range headers {
		r.Header.Set(key, value)
	}
	out := httptest.NewRecorder()
	s.serveHTTP(out, r)
	return out
}

func TestDownloadRangesHeadAndCounters(t *testing.T) {
	s := handlerServer(t)
	data := []byte("0123456789abcdef")
	_, f := addFile(t, s, "说明 1.txt", data)
	head := request(s, "HEAD", f.LinkPath, map[string]string{"Accept": "text/html"})
	kind, params, err := mime.ParseMediaType(head.Header().Get("Content-Disposition"))
	if err != nil || kind != "attachment" || params["filename"] != f.Name {
		t.Fatalf("attachment header = %q, %v", head.Header().Get("Content-Disposition"), err)
	}
	if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") != strconv.Itoa(len(data)) {
		t.Fatalf("HEAD = %d, %d bytes, headers %v", head.Code, head.Body.Len(), head.Header())
	}
	get := request(s, "GET", f.LinkPath, map[string]string{"Accept": "*/*"})
	part := request(s, "GET", f.LinkPath, map[string]string{"Range": "bytes=2-5", "Accept": "text/html"})
	if get.Code != 200 || !bytes.Equal(get.Body.Bytes(), data) || part.Code != 206 || part.Body.String() != "2345" {
		t.Fatalf("full and partial responses = %d %q, %d %q", get.Code, get.Body, part.Code, part.Body)
	}
	for _, test := range []struct {
		method, url string
		headers     map[string]string
		want        int
	}{
		{"GET", f.LinkPath, map[string]string{"Range": "bytes=500-"}, 416},
		{"GET", f.LinkPath, map[string]string{"If-Modified-Since": head.Header().Get("Last-Modified")}, 304},
		{"POST", f.LinkPath, nil, 405},
		{"GET", "/", nil, 404},
		{"GET", "/s/", nil, 404},
		{"GET", f.LinkPath + "/other", nil, 404},
	} {
		if got := request(s, test.method, test.url, test.headers); got.Code != test.want {
			t.Errorf("%s %s %v returned %d, want %d", test.method, test.url, test.headers, got.Code, test.want)
		}
	}
	row := s.Snapshot()[0]
	if row.Completed != 2 || row.BytesSent != uint64(len(data)+4) || len(row.Active) != 0 {
		t.Fatalf("download counters = %+v", row)
	}
	downloads := s.store.Downloads(f.Path)
	if len(downloads) != 2 || len(downloads[0].Attempts) != 1 || len(downloads[1].Attempts) != 1 {
		t.Fatalf("history included a response without a download: %+v", downloads)
	}
}

type headerObserver struct {
	*httptest.ResponseRecorder
	observe func()
}

func (w headerObserver) WriteHeader(status int) {
	w.ResponseRecorder.WriteHeader(status)
	w.observe()
}

func TestActiveRangeResponseLengths(t *testing.T) {
	for _, tc := range []struct {
		span, ifRange string
		status        int
		offset        int64
	}{
		{"bytes=2-5", "", 206, 2},
		{"bytes=0-5", "", 206, 0},
		{"bytes=1-3,8-10", "", 206, -1},
		{"bytes=-3", "", 206, -1},
		{"bytes=2-5", `"old"`, 200, 0},
	} {
		t.Run(tc.span+tc.ifRange, func(t *testing.T) {
			s := handlerServer(t)
			_, f := addFile(t, s, "range.bin", []byte("0123456789abcdef"))
			r := httptest.NewRequest("GET", f.LinkPath, nil)
			r.Header.Set("Range", tc.span)
			r.Header.Set("If-Range", tc.ifRange)
			var live []Share
			w := headerObserver{httptest.NewRecorder(), func() { live = s.Snapshot() }}
			s.serveHTTP(w, r)

			size := uint64(w.Body.Len())
			if w.Code != tc.status || len(live) != 1 || len(live[0].Active) != 1 {
				t.Fatalf("range response = %d, snapshot = %+v", w.Code, live)
			}
			reader := live[0].Active[0]
			if reader.TotalBytes != size || reader.BytesSent != 0 || reader.Offset != tc.offset || reader.DownloadID == "" {
				t.Fatalf("progress at response headers = %+v, response length = %d", reader, size)
			}
			downloads := s.store.Downloads(f.Path)
			if len(downloads) != 1 || downloads[0].ID != reader.DownloadID || len(downloads[0].Attempts) != 1 {
				t.Fatalf("missing terminal history for reader %+v: %+v", reader, downloads)
			}
			if attempt := downloads[0].Attempts[0]; attempt.Offset != tc.offset || attempt.Status != history.Completed ||
				attempt.TotalBytes != size || attempt.BytesSent != size {
				t.Fatalf("terminal range attempt = %+v", attempt)
			}
			if row := s.Snapshot()[0]; row.Completed != 1 || row.BytesSent != size || len(row.Active) != 0 {
				t.Fatalf("completed range stats = %+v, response length = %d", row, size)
			}
		})
	}
}

type pausedWriter struct {
	*httptest.ResponseRecorder
	writes  int
	paused  chan struct{}
	proceed chan struct{}
}

func (w *pausedWriter) Write(p []byte) (int, error) {
	if w.writes == 1 {
		close(w.paused)
		<-w.proceed
	}
	w.writes++
	return w.ResponseRecorder.Write(p)
}

func TestRevokeDrainsActiveReader(t *testing.T) {
	s := handlerServer(t)
	data := bytes.Repeat([]byte("abcdefgh"), 1<<16)
	path, f := addFile(t, s, "shared.bin", data)
	w := &pausedWriter{ResponseRecorder: httptest.NewRecorder(), paused: make(chan struct{}), proceed: make(chan struct{})}
	r := httptest.NewRequest("GET", f.LinkPath, nil)
	r.RemoteAddr = "10.1.2.3:9632"
	r.Header.Set("X-Forwarded-For", "172.16.0.1")
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.serveHTTP(w, r)
	}()
	resume := sync.OnceFunc(func() { close(w.proceed) })
	defer func() { resume(); <-done }()
	select {
	case <-w.paused:
	case <-done:
		t.Fatal("response finished before its second write")
	case <-time.After(5 * time.Second):
		t.Fatal("response stalled before its second write")
	}
	handle := s.files[f.ID].file
	row := s.Snapshot()[0]
	if len(row.Active) != 1 || row.Active[0].IP != "10.1.2.3" || row.Active[0].StartedAt.IsZero() ||
		row.BytesSent == 0 || row.Active[0].BytesSent != row.BytesSent || row.Active[0].TotalBytes != uint64(len(data)) ||
		row.BytesSent >= row.Active[0].TotalBytes || row.Completed != 0 {
		t.Fatalf("active download = %+v", row)
	}
	row.Active[0].IP = "changed in snapshot"
	s.Revoke(f.ID)
	s.Revoke(f.ID)
	rows := s.Snapshot()
	if len(rows) != 1 || !rows[0].Revoked || rows[0].Active[0].IP != "10.1.2.3" {
		t.Fatalf("draining snapshot = %+v", rows)
	}
	if s.Links(f.LinkPath) != nil {
		t.Fatal("revoked file with an active reader still has copyable links")
	}
	if got := request(s, "GET", f.LinkPath, nil); got.Code != 404 {
		t.Fatalf("revoked URL returned %d", got.Code)
	}
	reshared, err := s.Share(path)
	if err != nil || reshared.ID == f.ID || len(s.Snapshot()) != 2 {
		t.Fatalf("re-share while draining = %+v, %v, snapshot = %+v", reshared, err, s.Snapshot())
	}
	s.Revoke(reshared.ID)
	resume()
	<-done
	if !bytes.Equal(w.Body.Bytes(), data) || len(s.Snapshot()) != 0 {
		t.Fatal("revocation interrupted the accepted reader or left a stale row")
	}
	if _, err := handle.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("descriptor after drain: %v", err)
	}
	files, downloads := s.store.Files(), s.store.Downloads(path)
	if len(files) != 1 || !files[0].File.SharedAt.Equal(reshared.SharedAt) || len(downloads) != 1 || len(downloads[0].Attempts) != 1 ||
		!downloads[0].File.SharedAt.Equal(f.SharedAt) || downloads[0].Attempts[0].Status != history.Completed {
		t.Fatalf("old transfer overwrote re-share metadata: files %+v, downloads %+v", files, downloads)
	}
}

type interruptedWriter struct{ *httptest.ResponseRecorder }

func (w interruptedWriter) Write(p []byte) (int, error) {
	n, _ := w.ResponseRecorder.Write(p[:min(3, len(p))])
	return n, io.ErrClosedPipe
}

func TestIncompleteResponseAndEmptyFile(t *testing.T) {
	s := handlerServer(t)
	path, f := addFile(t, s, "original", []byte("abcdefgh"))
	out := interruptedWriter{httptest.NewRecorder()}
	s.serveHTTP(out, httptest.NewRequest("GET", f.LinkPath, nil))
	if row := s.Snapshot()[0]; row.Completed != 0 || row.BytesSent != 3 || len(row.Active) != 0 {
		t.Fatalf("short write counted incorrectly: %+v", row)
	}
	if err := os.Truncate(path, 2); err != nil {
		t.Fatal(err)
	}
	if got := request(s, "GET", f.LinkPath, nil); got.Code != http.StatusNotFound {
		t.Fatalf("truncated source returned %d", got.Code)
	}
	if rows := s.store.Files(); len(rows) != 1 || rows[0].Completed != 0 || rows[0].BytesSent != 3 ||
		len(s.store.Downloads(path)) != 1 || len(s.Snapshot()) != 0 {
		t.Fatalf("rejected request changed the download history: %+v", rows)
	}
	s.Revoke(f.ID)
	_, empty := addFile(t, s, "empty", nil)
	request(s, "GET", empty.LinkPath, nil)
	if row := s.Snapshot()[0]; row.Completed != 1 || row.BytesSent != 0 {
		t.Fatalf("empty response counted incorrectly: %+v", row)
	}
}

func TestConcurrentRangesUseSelectedDescriptor(t *testing.T) {
	s := handlerServer(t)
	data := make([]byte, 1<<17)
	for i := range data {
		data[i] = byte(i % 251)
	}
	path, f := addFile(t, s, "selected", data)
	var wg sync.WaitGroup
	const count, length = 32, 4096
	for i := range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			start := i * 2701
			headers := map[string]string{"Range": fmt.Sprintf("bytes=%d-%d", start, start+length-1)}
			got := request(s, "GET", f.LinkPath, headers)
			if got.Code != 206 || !bytes.Equal(got.Body.Bytes(), data[start:start+length]) {
				t.Errorf("wrong content for %s", headers["Range"])
			}
		}()
	}
	wg.Wait()
	if row := s.Snapshot()[0]; row.Completed != count || row.BytesSent != count*length || len(row.Active) != 0 {
		t.Fatalf("concurrent range totals = %+v", row)
	}
	if err := os.Rename(path, path+".moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, f.ModifiedAt, f.ModifiedAt); err != nil {
		t.Fatal(err)
	}
	if got := request(s, "GET", f.LinkPath, map[string]string{"Range": "bytes=1-2"}); got.Code != http.StatusNotFound {
		t.Fatalf("range on a replaced source returned %d", got.Code)
	}
	if downloads := s.store.Downloads(path); len(downloads) != count {
		t.Fatalf("replacement range created download history: %+v", downloads)
	}
}

func TestShareRejectsDirectory(t *testing.T) {
	s := handlerServer(t)
	if _, err := s.Share(t.TempDir()); err == nil {
		t.Fatal("shared directory")
	}
}

func TestCloseInterruptsActiveConnection(t *testing.T) {
	store := memoryStore(t)
	s, err := Start(nil, 0, store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	path := filepath.Join(t.TempDir(), "large.bin")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, 128<<20); err != nil {
		t.Fatal(err)
	}
	f, err := s.Share(path)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(s.Links(f.LinkPath)[0].URL)
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTimeout("tcp4", u.Host, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetDeadline(time.Now().Add(8 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", u.Path, u.Host); err != nil {
		t.Fatal(err)
	}
	response, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: "GET"})
	if err != nil || response.StatusCode != 200 {
		t.Fatalf("download response = %v, %v", response, err)
	}
	s.mu.Lock()
	handle := s.files[f.ID].file
	s.mu.Unlock()
	s.Revoke(f.ID)
	if rows := s.Snapshot(); len(rows) != 1 || len(rows[0].Active) != 1 {
		t.Fatalf("active reader before shutdown = %+v", rows)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if rows := s.Snapshot(); len(rows) != 0 {
		t.Fatalf("shutdown left rows: %+v", rows)
	}
	downloads := store.Downloads(path)
	if len(downloads) != 1 || len(downloads[0].Attempts) != 1 {
		t.Fatalf("shutdown lost download history: %+v", downloads)
	}
	if attempt := downloads[0].Attempts[0]; attempt.Status != history.Stopped || attempt.BytesSent >= uint64(f.Size) ||
		attempt.TotalBytes != uint64(f.Size) || attempt.EndedAt.Before(attempt.StartedAt) {
		t.Fatalf("stopped attempt = %+v", attempt)
	}
	if _, err := handle.Stat(); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("shutdown did not close the descriptor: %v", err)
	}
	if _, err := s.Share(path); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("sharing after shutdown = %v", err)
	}
	n, err := io.Copy(io.Discard, response.Body)
	response.Body.Close()
	if err == nil || n >= f.Size {
		t.Fatalf("shutdown did not interrupt the client: %d bytes, %v", n, err)
	}
}
