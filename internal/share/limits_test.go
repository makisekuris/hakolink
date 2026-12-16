package share

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"hakolink/internal/history"
)

func TestDownloadLimitsIgnoreNonFileResponses(t *testing.T) {
	s := handlerServer(t)
	path := filepath.Join(t.TempDir(), "limited.txt")
	if err := os.WriteFile(path, []byte("limited"), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 2})
	if err != nil {
		t.Fatal(err)
	}

	if page := linkRequest(s, http.MethodGet, f.LinkPath, "text/html"); page.Code != http.StatusOK {
		t.Fatalf("landing page status = %d", page.Code)
	}
	if head := request(s, http.MethodHead, f.LinkPath, nil); head.Code != http.StatusOK {
		t.Fatalf("HEAD status = %d", head.Code)
	}
	if invalid := request(s, http.MethodGet, f.LinkPath, map[string]string{"Range": "bytes=99-"}); invalid.Code != http.StatusRequestedRangeNotSatisfiable {
		t.Fatalf("invalid range status = %d", invalid.Code)
	}
	if cached := request(s, http.MethodGet, f.LinkPath, map[string]string{"If-Modified-Since": f.ModifiedAt.UTC().Format(http.TimeFormat)}); cached.Code != http.StatusNotModified {
		t.Fatalf("conditional request status = %d", cached.Code)
	}
	if got := request(s, http.MethodGet, f.LinkPath, map[string]string{"Range": "bytes=0-2"}); got.Code != http.StatusPartialContent || got.Body.String() != "lim" {
		t.Fatalf("first file response = %d %q", got.Code, got.Body)
	}
	if row := s.Snapshot(); len(row) != 1 || row[0].UsedRequests != 1 {
		t.Fatalf("first range did not consume exactly one request: %+v", row)
	}
	if same, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 2}); err != nil || same.ID != f.ID || same.UsedRequests != 1 {
		t.Fatalf("same limits did not preserve deadline and count: %+v, %v", same, err)
	}
	if got := request(s, http.MethodGet, f.LinkPath, nil); got.Code != http.StatusOK || got.Body.String() != "limited" {
		t.Fatalf("second file response = %d %q", got.Code, got.Body)
	}
	if got := request(s, http.MethodGet, f.LinkPath, nil); got.Code != http.StatusNotFound {
		t.Fatalf("request after max = %d", got.Code)
	}
	if rows := s.store.Downloads(path); len(rows) != 2 {
		t.Fatalf("non-file responses consumed quota: %+v", rows)
	}
}

func TestSingleUseRechecksBeforeSendingHeaders(t *testing.T) {
	s := handlerServer(t)
	path, _ := addFile(t, s, "once.txt", []byte("one download"))
	f, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 1})
	if err != nil {
		t.Fatal(err)
	}
	// Let a second client finish after the first has passed the source
	// check, before ServeContent has admitted that first file response.
	out := httptest.NewRecorder()
	first := pausedDownloadHeaders{ResponseWriter: out, beforeBegin: true, pause: sync.OnceFunc(func() {
		if got := request(s, "GET", f.LinkPath, nil); got.Code != http.StatusOK {
			t.Fatalf("second client returned %d", got.Code)
		}
	})}
	s.serveHTTP(first, httptest.NewRequest("GET", f.LinkPath, nil))
	if out.Code != http.StatusNotFound || out.Header().Get("Content-Disposition") != "" || len(s.store.Downloads(path)) != 1 {
		t.Fatalf("first client was served after the single send completed: %d %v", out.Code, out.Header())
	}
	if vary := out.Header().Values("Vary"); len(vary) != 1 || vary[0] != "Accept" {
		t.Fatalf("late rejection returned Vary %q", vary)
	}
}

func TestExpiryLetsAcceptedRequestFinish(t *testing.T) {
	s := handlerServer(t)
	path, _ := addFile(t, s, "timed.txt", []byte("already accepted"))
	f, err := s.ShareWithLimits(path, history.ShareLimits{LifetimeHours: 1})
	if err != nil {
		t.Fatal(err)
	}
	out := httptest.NewRecorder()
	s.serveHTTP(headerObserver{out, func() {
		s.mu.Lock()
		s.files[f.ID].share.SharedAt = time.Now().Add(-time.Hour)
		s.mu.Unlock()
		if got := linkRequest(s, "GET", f.LinkPath, "text/html"); got.Code != http.StatusNotFound {
			t.Fatalf("expired landing page returned %d", got.Code)
		}
		if s.CheckedLinks(f.LinkPath) != nil {
			t.Fatal("expired link could still be copied")
		}
	}}, httptest.NewRequest("GET", f.LinkPath, nil))
	if out.Code != http.StatusOK || out.Body.String() != "already accepted" || len(s.Snapshot()) != 0 {
		t.Fatalf("response across expiry = %d %q", out.Code, out.Body)
	}
}

func TestDownloadMaxRequestsIsAtomic(t *testing.T) {
	s := handlerServer(t)
	path, f := addFile(t, s, "limited.bin", bytes.Repeat([]byte("x"), 32<<10))
	s.Revoke(f.ID)
	f, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 3})
	if err != nil {
		t.Fatal(err)
	}
	const clients = 32
	statuses := make(chan int, clients)
	var usedMu sync.Mutex
	maxUsed := 0
	var wg sync.WaitGroup
	for range clients {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out := headerObserver{httptest.NewRecorder(), func() {
				for _, row := range s.Snapshot() {
					usedMu.Lock()
					if row.UsedRequests > uint64(maxUsed) {
						maxUsed = int(row.UsedRequests)
					}
					usedMu.Unlock()
				}
			}}
			s.serveHTTP(out, httptest.NewRequest(http.MethodGet, f.LinkPath, nil))
			statuses <- out.Code
		}()
	}
	wg.Wait()
	close(statuses)
	var accepted int
	for status := range statuses {
		if status == http.StatusOK {
			accepted++
		}
	}
	if accepted != 3 {
		t.Fatalf("accepted %d requests, want 3", accepted)
	}
	if maxUsed != 3 {
		t.Fatalf("used request count peaked at %d, want 3", maxUsed)
	}
	if s.Links(f.LinkPath) != nil {
		t.Fatal("link remained copyable after the final admission")
	}
}

func TestSingleUseDownloadIgnoresRangeAndClosesAfterCompletion(t *testing.T) {
	s := handlerServer(t)
	path := filepath.Join(t.TempDir(), "single-use.bin")
	data := bytes.Repeat([]byte("single-use"), 1024)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 1})
	if err != nil {
		t.Fatal(err)
	}
	out := request(s, http.MethodGet, f.LinkPath, map[string]string{
		"Range":  "bytes=2-5",
		"Accept": "text/html",
	})
	if out.Code != http.StatusOK || !bytes.Equal(out.Body.Bytes(), data) {
		t.Fatalf("single-use range response = %d, %d bytes", out.Code, out.Body.Len())
	}
	if out.Header().Get("Accept-Ranges") != "" || out.Header().Get("Content-Range") != "" {
		t.Fatalf("single-use response advertised a range: %v", out.Header())
	}
	if got := request(s, http.MethodGet, f.LinkPath, nil); got.Code != http.StatusNotFound {
		t.Fatalf("single-use link after completion = %d", got.Code)
	}
}

func TestSingleUseConflictAndInterruptedRetry(t *testing.T) {
	s := handlerServer(t)
	path := filepath.Join(t.TempDir(), "single-use.bin")
	data := bytes.Repeat([]byte("single-use"), 1<<14)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 1})
	if err != nil {
		t.Fatal(err)
	}
	w := &pausedWriter{ResponseRecorder: httptest.NewRecorder(), paused: make(chan struct{}), proceed: make(chan struct{})}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.serveHTTP(w, httptest.NewRequest(http.MethodGet, f.LinkPath, nil))
	}()
	select {
	case <-w.paused:
	case <-done:
		t.Fatal("single-use response finished before conflict check")
	case <-time.After(5 * time.Second):
		t.Fatal("single-use response did not pause")
	}
	conflict := request(s, http.MethodGet, f.LinkPath, nil)
	if conflict.Code != http.StatusConflict || conflict.Header().Get("Content-Disposition") != "" ||
		conflict.Header().Get("Content-Length") != "" {
		t.Fatalf("single-use conflict = %d, headers %v", conflict.Code, conflict.Header())
	}
	close(w.proceed)
	<-done
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), data) {
		t.Fatalf("single-use response = %d, %d bytes", w.Code, w.Body.Len())
	}

	// A failed body does not consume the one-use close; the next whole-file GET
	// may retry. The retry then closes the link after completion.
	f, err = s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 1})
	if err != nil {
		t.Fatal(err)
	}
	s.serveHTTP(interruptedWriter{httptest.NewRecorder()}, httptest.NewRequest(http.MethodGet, f.LinkPath, nil))
	if row := s.Snapshot(); len(row) != 1 || row[0].UsedRequests != 0 {
		t.Fatalf("interrupted single-use request consumed quota: %+v", row)
	}
	if got := request(s, http.MethodGet, f.LinkPath, nil); got.Code != http.StatusOK || !bytes.Equal(got.Body.Bytes(), data) {
		t.Fatalf("single-use retry = %d, %d bytes", got.Code, got.Body.Len())
	}
	if got := request(s, http.MethodGet, f.LinkPath, nil); got.Code != http.StatusNotFound {
		t.Fatalf("single-use link after retry = %d", got.Code)
	}
}

func TestMaxRequestsAndEmptyFiles(t *testing.T) {
	s := handlerServer(t)
	path := filepath.Join(t.TempDir(), "empty.bin")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	f, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 1})
	if err != nil {
		t.Fatal(err)
	}
	if out := request(s, http.MethodGet, f.LinkPath, nil); out.Code != http.StatusOK || out.Body.Len() != 0 {
		t.Fatalf("empty single-use response = %d, %d bytes", out.Code, out.Body.Len())
	}
	if got := request(s, http.MethodGet, f.LinkPath, nil); got.Code != http.StatusNotFound {
		t.Fatalf("empty combined link after completion = %d", got.Code)
	}

	data := []byte("retry me")
	path = filepath.Join(t.TempDir(), "retry.bin")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	f, err = s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 2})
	if err != nil {
		t.Fatal(err)
	}
	s.serveHTTP(interruptedWriter{httptest.NewRecorder()}, httptest.NewRequest(http.MethodGet, f.LinkPath, nil))
	if row := s.Snapshot(); len(row) != 1 || row[0].UsedRequests != 1 {
		t.Fatalf("interrupted counted request = %+v", row)
	}
	var live []Share
	out := headerObserver{httptest.NewRecorder(), func() { live = s.Snapshot() }}
	s.serveHTTP(out, httptest.NewRequest(http.MethodGet, f.LinkPath, nil))
	if out.Code != http.StatusOK || out.Body.String() != string(data) {
		t.Fatalf("second request = %d %q", out.Code, out.Body)
	}
	if len(live) != 1 || live[0].UsedRequests != 2 {
		t.Fatalf("second request count = %+v", live)
	}
	if got := request(s, http.MethodGet, f.LinkPath, nil); got.Code != http.StatusNotFound {
		t.Fatalf("link after second request = %d", got.Code)
	}
}

func TestShareWithLimitsReplacementAndExpiry(t *testing.T) {
	s := handlerServer(t)
	path := filepath.Join(t.TempDir(), "limited.txt")
	if err := os.WriteFile(path, []byte("limited"), 0600); err != nil {
		t.Fatal(err)
	}
	limits := history.ShareLimits{LifetimeHours: 1, MaxRequests: 3}
	first, err := s.ShareWithLimits(path, limits)
	if err != nil {
		t.Fatal(err)
	}
	if same, err := s.ShareWithLimits(path, limits); err != nil || same.ID != first.ID {
		t.Fatalf("same limits were not idempotent: %+v, %v", same, err)
	}
	different, err := s.ShareWithLimits(path, history.ShareLimits{LifetimeHours: 1, MaxRequests: 2})
	if err != nil || different.ID == first.ID || different.LinkPath != first.LinkPath || s.Links(first.LinkPath) == nil {
		t.Fatalf("changing limits should keep the URL with a fresh allowance: %+v, %v", different, err)
	}
	if different.Limits.MaxRequests != 2 {
		t.Fatalf("replacement limits = %+v", different.Limits)
	}
	if different.UsedRequests != 0 {
		t.Fatalf("replacement did not reset the request count: %+v", different)
	}

	s.mu.Lock()
	s.files[different.ID].share.SharedAt = time.Now().Add(-2 * time.Hour)
	s.mu.Unlock()
	if links := s.Links(different.LinkPath); links != nil {
		t.Fatalf("expired link remained copyable: %+v", links)
	}
	fresh, err := s.ShareSaved(different.File)
	if err != nil || fresh.ID == different.ID || fresh.SharedAt.Before(time.Now().Add(-time.Minute)) {
		t.Fatalf("expired link was not republished: %+v, %v", fresh, err)
	}
}

func TestLimitSaveFailurePreservesExistingLink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "history.json")
	store, err := history.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	s := handlerServer(t)
	s.store = store
	path := filepath.Join(dir, "saved.txt")
	if err := os.WriteFile(path, []byte("saved"), 0600); err != nil {
		t.Fatal(err)
	}
	old, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(target, target+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 2}); err == nil {
		t.Fatal("limit replacement succeeded with an unavailable history file")
	}
	if links := s.Links(old.LinkPath); len(links) != 1 {
		t.Fatalf("failed replacement removed the old link: %+v", links)
	}
	if row := s.Snapshot(); len(row) != 1 || row[0].ID != old.ID || row[0].Limits.MaxRequests != 1 {
		t.Fatalf("failed replacement changed live metadata: %+v", row)
	}
}
