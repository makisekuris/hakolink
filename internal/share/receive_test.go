package share

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

func receiveRequest(s *Server, method, target string, body io.Reader) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, body)
	r.Header.Set("Content-Type", "application/octet-stream")
	w := httptest.NewRecorder()
	s.serveHTTP(w, r)
	return w
}

func openTestReceive(t *testing.T, s *Server, options ReceiveOptions) string {
	t.Helper()
	link, err := s.OpenReceive(options)
	if err != nil {
		t.Fatal(err)
	}
	return link
}

func TestReceiveLinkAndDownloadAreIndependent(t *testing.T) {
	s := handlerServer(t)
	_, outgoing := addFile(t, s, "public.txt", []byte("download"))
	dir := t.TempDir()
	options := ReceiveOptions{Directory: dir, Lifetime: ReceiveLinkLifetime, MaxBytes: 1024}
	link := openTestReceive(t, s, options)
	if !regexp.MustCompile(`^/r/[A-Za-z0-9]{4}$`).MatchString(link) {
		t.Fatalf("receive path = %q", link)
	}
	for _, unknown := range []string{"", outgoing.Path, "/s/unknown", "/r/unknown", link + "/extra"} {
		if got := s.Links(unknown); got != nil {
			t.Fatalf("unpublished path %q returned %+v", unknown, got)
		}
	}
	w := receiveRequest(s, "GET", link, nil)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "type=\"file\"") || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("upload page = %d, headers %v", w.Code, w.Header())
	}
	if w := receiveRequest(s, "HEAD", link, nil); w.Code != 200 || w.Body.Len() != 0 {
		t.Fatalf("HEAD = %d with %d bytes", w.Code, w.Body.Len())
	}
	const name = "收件 1.txt"
	target := link + "?name=" + url.QueryEscape(name)
	for _, entry := range []struct {
		target string
		status int
	}{
		{"/r/", 404}, {"/api/upload", 404}, {"/r/invalid?name=x", 404}, {outgoing.LinkPath, 405},
		{link + "?name=..%2Foutside", 400}, {link + "?name=..%5Coutside", 400},
	} {
		if got := receiveRequest(s, "POST", entry.target, strings.NewReader("data")).Code; got != entry.status {
			t.Errorf("POST %s = %d, want %d", entry.target, got, entry.status)
		}
	}
	for _, setup := range []struct {
		change func(*http.Request)
		status int
	}{
		{func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, 415},
		{func(r *http.Request) { r.ContentLength = options.MaxBytes + 1 }, 413},
		{func(r *http.Request) {
			r.Host = "other.invalid"
			r.Header.Set("Origin", "http://other.invalid")
		}, 403},
	} {
		local := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 8000}
		ctx := context.WithValue(t.Context(), http.LocalAddrContextKey, local)
		r := httptest.NewRequestWithContext(ctx, "POST", target, strings.NewReader("data"))
		r.Header.Set("Content-Type", "application/octet-stream")
		setup.change(r)
		w := httptest.NewRecorder()
		s.serveHTTP(w, r)
		if w.Code != setup.status {
			t.Errorf("POST = %d, want %d", w.Code, setup.status)
		}
	}
	if len(s.ReceiveSnapshot()[0].Files) != 0 {
		t.Fatal("a rejected request created a transfer record")
	}
	w = receiveRequest(s, "POST", target, strings.NewReader("received"))
	var receipt struct {
		Name      string
		SizeBytes int64
	}
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &receipt) != nil || receipt.Name != name || receipt.SizeBytes != 8 {
		t.Fatalf("receipt = %d %s", w.Code, w.Body.String())
	}
	s.CloseReceive(link)
	if s.Links(link) != nil {
		t.Fatal("closed receive link remains available for copying")
	}
	if got := receiveRequest(s, "POST", target, strings.NewReader("again")).Code; got != 404 {
		t.Fatalf("revoked link = %d", got)
	}
	if got := receiveRequest(s, "GET", outgoing.LinkPath, nil).Body.String(); got != "download" {
		t.Fatalf("download after closing receiver = %q", got)
	}
	if next := openTestReceive(t, s, options); next == link {
		t.Fatal("opening a link reused a revoked path")
	}
	files := s.ReceiveSnapshot()[1].Files
	if len(files) != 1 || files[0].Status != ReceiveSaved || files[0].Name != name || files[0].IP == "" {
		t.Fatalf("history after re-opening = %+v", files)
	}
}

func TestReceiveExpiryDuringUpload(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		starts := make(chan ReceivedFile, 2)
		options := ReceiveOptions{Directory: dir, Lifetime: ReceiveLinkLifetime, MaxBytes: 1024}
		options.OnStart = func(f ReceivedFile) { starts <- f }
		openTestReceive(t, s, options)
		state := s.ReceiveSnapshot()[0]
		if state.ExpiresAt.Sub(time.Now()) != ReceiveLinkLifetime {
			t.Fatalf("expiry = %v", state.ExpiresAt)
		}
		time.Sleep(9 * time.Minute)
		page := receiveRequest(s, "GET", state.LinkPath, nil)
		deadline := state.ExpiresAt.UTC().Format("2006-01-02T15:04:05.000Z")
		if page.Code != http.StatusOK || !strings.Contains(page.Body.String(), `datetime="`+deadline+`"`) {
			t.Fatal("reopening the page must show the original receive deadline")
		}
		if !strings.Contains(page.Body.String(), fmt.Sprintf(`data-server-now-ms="%d"`, time.Now().UnixMilli())) {
			t.Fatal("the countdown must start from the receiver's current time when the page is opened")
		}
		read, write := io.Pipe()
		finished := make(chan *httptest.ResponseRecorder, 1)
		go func() { finished <- receiveRequest(s, "POST", state.LinkPath+"?name=file.txt", read) }()
		synctest.Wait()
		if len(starts) != 0 || len(s.ReceiveSnapshot()[0].Files) != 0 {
			t.Fatal("headers started a transfer")
		}
		if _, err := io.WriteString(write, "before"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		f := <-starts
		live := s.ReceiveSnapshot()[0].Files[0]
		if f.Name != "file.txt" || live.Bytes != 6 || live.Status != ReceiveActive ||
			f.ID == 0 || live.ID != f.ID || !live.FinishedAt.IsZero() {
			t.Fatalf("start %+v, live %+v", f, live)
		}
		next := openTestReceive(t, s, options)
		revision := s.ReceiveRevision()
		time.Sleep(time.Minute)
		if got := s.ReceiveRevision(); got != revision+1 || s.ReceiveRevision() != got {
			t.Fatalf("expiry changed revision %d to %d", revision, got)
		}
		if got := receiveRequest(s, "POST", state.LinkPath+"?name=late", strings.NewReader("x")).Code; got != 404 || s.ReceiveSnapshot()[1].Status != ReceiveExpired {
			t.Fatalf("link accepted upload after its deadline: %d", got)
		}
		s.CloseReceive(state.LinkPath)
		for range maxReceiveMisses + 1 {
			if got := receiveRequest(s, "HEAD", state.LinkPath, nil).Code; got != 404 {
				t.Fatalf("expired page = %d", got)
			}
		}
		if got := receiveRequest(s, "GET", next, nil).Code; got != 200 || len(s.Links(next)) == 0 || s.Links(state.LinkPath) != nil {
			t.Fatalf("the other link was affected by expiry: %d", got)
		}
		if _, err := io.WriteString(write, " after"); err != nil {
			t.Fatal(err)
		}
		if err := write.Close(); err != nil {
			t.Fatal(err)
		}
		if w := <-finished; w.Code != 201 {
			t.Fatal(w.Result().Status)
		}
		data, err := os.ReadFile(filepath.Join(dir, "file.txt"))
		if err != nil || string(data) != "before after" {
			t.Fatalf("file = %q, %v", data, err)
		}
		sessions := s.ReceiveSnapshot()
		end := sessions[1]
		if len(sessions[0].Files) != 0 || sessions[0].Status != ReceiveOpen || end.Status != ReceiveExpired || end.LinkPath != state.LinkPath ||
			len(end.Files) != 1 || end.Files[0].Bytes != 12 || end.Files[0].Status != ReceiveSaved || len(starts) != 0 {
			t.Fatalf("after completion = %+v", end)
		}
		if done := end.Files[0]; done.ID != f.ID || done.FinishedAt.Sub(done.StartedAt) != time.Minute {
			t.Fatalf("transfer identity or elapsed time changed across link rotation: %+v", done)
		}
	})
}

func TestReceiveAuthorizationSnapshotsExpiry(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		path := openTestReceive(t, s, ReceiveOptions{
			Directory: t.TempDir(), Lifetime: time.Minute, MaxBytes: 1024,
		})
		original := s.ReceiveSnapshot()[0].ExpiresAt
		authorization, status := s.authorizeReceive(path, "198.51.100.1", http.MethodGet)
		if status != http.StatusOK {
			t.Fatalf("authorization status = %d", status)
		}
		if !authorization.expiresAt.Equal(original) {
			t.Fatalf("authorization expiry = %v, want %v", authorization.expiresAt, original)
		}

		time.Sleep(time.Minute)
		if !s.RenewReceive(path, 30*time.Minute) {
			t.Fatal("expired receive link did not renew")
		}
		if authorization.expiresAt.Equal(s.ReceiveSnapshot()[0].ExpiresAt) {
			t.Fatal("authorization expiry changed when the session was renewed")
		}
	})
}

func TestReceiveIncompleteFirstReadKeepsHTTPError(t *testing.T) {
	s := handlerServer(t)
	path := openTestReceive(t, s, ReceiveOptions{Directory: t.TempDir(), MaxBytes: 1024})
	r := httptest.NewRequest(http.MethodPost, path+"?name=empty.txt", strings.NewReader(""))
	r.ContentLength = 1
	r.Header.Set("Content-Type", "application/octet-stream")
	w := httptest.NewRecorder()
	s.serveHTTP(w, r)
	if w.Code != http.StatusBadRequest || w.Body.String() != "Incomplete upload\n" {
		t.Fatalf("incomplete first read = %d %q", w.Code, w.Body.String())
	}
	if files := s.ReceiveSnapshot()[0].Files; len(files) != 0 {
		t.Fatalf("incomplete first read created records: %+v", files)
	}
}

func TestReceiveIdleLinkAndGuessLimit(t *testing.T) {
	dir := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		s := handlerServer(t)
		options := ReceiveOptions{Directory: dir, Lifetime: ReceiveLinkLifetime, MaxBytes: 1024}
		link := openTestReceive(t, s, options)
		for range maxReceiveMisses {
			if got := receiveRequest(s, "HEAD", "/r/wrong", nil).Code; got != 404 {
				t.Fatal(got)
			}
		}
		next := openTestReceive(t, s, options)
		for _, path := range []string{link, next} {
			if got := receiveRequest(s, "HEAD", path, nil).Code; got != 429 {
				t.Fatalf("throttled peer on %q = %d", path, got)
			}
		}
		otherPeer := httptest.NewRequest("HEAD", next, nil)
		otherPeer.RemoteAddr = "192.0.2.8:1234"
		w := httptest.NewRecorder()
		s.serveHTTP(w, otherPeer)
		if w.Code != 200 {
			t.Fatalf("rate limit affected another peer: %d", w.Code)
		}
		time.Sleep(9 * time.Minute)
		if got := receiveRequest(s, "HEAD", link, nil).Code; got != 200 {
			t.Fatal(got)
		}
		read, write := io.Pipe()
		result := make(chan int, 1)
		go func() { result <- receiveRequest(s, "POST", link+"?name=delayed", read).Code }()
		synctest.Wait()
		time.Sleep(time.Minute)
		if _, err := io.WriteString(write, "late first byte"); err != nil {
			t.Fatal(err)
		}
		if got := <-result; got != 404 || len(s.ReceiveSnapshot()[1].Files) != 0 {
			t.Fatalf("expired pending request = %d", got)
		}
		write.Close()
		if got := receiveRequest(s, "GET", link, nil).Code; got != 404 {
			t.Fatalf("expired page = %d", got)
		}
	})
}

func TestReceiveAbortsWhenShutdownPrecedesSocketClose(t *testing.T) {
	s := handlerServer(t)
	link := openTestReceive(t, s, ReceiveOptions{
		Directory: t.TempDir(), MaxBytes: 1024,
		OnStart: func(ReceivedFile) {
			// Close marks the server closed before it interrupts the sockets.
			s.mu.Lock()
			s.closed = true
			s.mu.Unlock()
		},
	})
	defer func() {
		if p := recover(); p != http.ErrAbortHandler {
			t.Fatalf("upload during shutdown recovered %v, want http.ErrAbortHandler", p)
		}
	}()
	receiveRequest(s, http.MethodPost, link+"?name=partial", strings.NewReader("a"))
}

func TestStopServiceInterruptsReceive(t *testing.T) {
	s, err := Start(nil, 0, memoryStore(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	start := make(chan ReceivedFile, 1)
	var conns []net.Conn
	for _, lifetime := range []time.Duration{0, ReceiveLinkLifetime} {
		link := openTestReceive(t, s, ReceiveOptions{
			Directory: t.TempDir(), Lifetime: lifetime, MaxBytes: 1024,
			OnStart: func(f ReceivedFile) { start <- f },
		})
		u, err := url.Parse(s.Links(link)[0].URL)
		if err != nil {
			t.Fatal(err)
		}
		conn, err := net.Dial("tcp4", u.Host)
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		conns = append(conns, conn)
		_, err = fmt.Fprintf(conn, "POST %s?name=partial HTTP/1.1\r\nHost: %s\r\nContent-Type: application/octet-stream\r\nContent-Length: 100\r\n\r\na", u.Path, u.Host)
		if err != nil {
			t.Fatal(err)
		}
		select {
		case <-start:
		case <-time.After(5 * time.Second):
			t.Fatal("did not receive first byte")
		}
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	for _, conn := range conns {
		if _, err := bufio.NewReader(conn).ReadByte(); err == nil {
			t.Fatal("stopped connection stayed open")
		}
	}
	sessions := s.ReceiveSnapshot()
	if len(sessions) != len(conns) {
		t.Fatalf("after stop = %+v", sessions)
	}
	for _, state := range sessions {
		if state.Status != ReceiveRevoked || s.Links(state.LinkPath) != nil || len(state.Files) != 1 || state.Files[0].Status != ReceiveFailed {
			t.Fatalf("after stop = %+v", state)
		}
		if file := state.Files[0]; file.FinishedAt.Before(file.StartedAt) || file.Error == "" {
			t.Fatalf("failed transfer did not record its result: %+v", file)
		}
		if entries, err := os.ReadDir(state.Directory); err != nil || len(entries) != 0 {
			t.Fatalf("partial files after stop = %v, %v", entries, err)
		}
	}
	if link, err := s.OpenReceive(ReceiveOptions{Directory: t.TempDir(), Lifetime: time.Minute, MaxBytes: 1}); link != "" || !errors.Is(err, net.ErrClosed) {
		t.Fatalf("opening a link after stop = %q, %v", link, err)
	}
}

func TestReceiveEmptyFileOnDefaultHTTPPort(t *testing.T) {
	s := handlerServer(t)
	s.port = 80
	started := 0
	path := openTestReceive(t, s, ReceiveOptions{
		Directory: t.TempDir(), Lifetime: ReceiveLinkLifetime, MaxBytes: 1,
		OnStart: func(ReceivedFile) { started++ },
	})
	links := s.Links(path)
	if len(links) != 1 || links[0].URL != "http://127.0.0.1"+path {
		t.Fatalf("links on port 80 = %+v", links)
	}
	local := &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 80}
	ctx := context.WithValue(t.Context(), http.LocalAddrContextKey, local)
	r := httptest.NewRequestWithContext(ctx, "POST", links[0].URL+"?name=empty", nil)
	r.Header.Set("Origin", "http://127.0.0.1")
	r.Header.Set("Content-Type", "application/octet-stream")
	w := httptest.NewRecorder()
	s.serveHTTP(w, r)
	files := s.ReceiveSnapshot()[0].Files
	if w.Code != 201 || started != 1 || len(files) != 1 || files[0].Status != ReceiveSaved || files[0].Bytes != 0 {
		t.Fatalf("empty upload = %d, %d starts, files %+v", w.Code, started, files)
	}
}
