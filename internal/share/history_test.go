package share

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	"lanshare/internal/history"
)

func TestInterruptedDownloadResumesSameHistory(t *testing.T) {
	s := handlerServer(t)
	path, f := addFile(t, s, "resume.txt", []byte("abcdefgh"))
	r := httptest.NewRequest("GET", f.LinkPath, nil)
	r.Header.Set("User-Agent", "test-client/1")
	s.serveFile(interruptedWriter{httptest.NewRecorder()}, r)

	downloads := s.store.Downloads(path)
	if len(downloads) != 1 || len(downloads[0].Attempts) != 1 {
		t.Fatalf("interrupted history = %+v", downloads)
	}
	first := downloads[0].Attempts[0]
	if first.Status != history.Interrupted || first.Offset != 0 || first.BytesSent != 3 || first.TotalBytes != 8 ||
		first.IP != "192.0.2.1" || first.UserAgent != "test-client/1" || first.StartedAt.IsZero() ||
		first.EndedAt.Before(first.StartedAt) {
		t.Fatalf("interrupted attempt = %+v", first)
	}
	r = httptest.NewRequest("GET", f.LinkPath, nil)
	r.Header.Set("Range", "bytes=3-")
	r.Header.Set("User-Agent", first.UserAgent)
	var reader Transfer
	out := headerObserver{httptest.NewRecorder(), func() { reader = s.Snapshot()[0].Active[0] }}
	s.serveFile(out, r)
	if out.Code != 206 || out.Body.String() != "defgh" || reader.DownloadID != downloads[0].ID || reader.Offset != 3 {
		t.Fatalf("resumed response = %d %q, reader = %+v", out.Code, out.Body, reader)
	}
	downloads = s.store.Downloads(path)
	if len(downloads) != 1 || len(downloads[0].Attempts) != 2 || downloads[0].CoveredBytes != 8 {
		t.Fatalf("resumed history = %+v", downloads)
	}
	last := downloads[0].Attempts[1]
	if last.Status != history.Completed || last.Offset != 3 || last.BytesSent != 5 || last.TotalBytes != 5 ||
		last.StartedAt.Before(first.EndedAt) || last.EndedAt.Before(last.StartedAt) {
		t.Fatalf("resumed attempt = %+v", last)
	}
}

func TestConcurrentFileSelectionPublishesOneLink(t *testing.T) {
	path := filepath.Join(t.TempDir(), "selected")
	s := handlerServer(t)
	if err := os.WriteFile(path, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	const count = 8
	results := make(chan Share, count)
	var wg sync.WaitGroup
	for range count {
		wg.Go(func() {
			f, err := s.Share(path)
			if err != nil {
				t.Error(err)
				return
			}
			results <- f
		})
	}
	wg.Wait()
	close(results)
	rows, files := s.Snapshot(), s.store.Files()
	if len(rows) != 1 || len(files) != 1 || len(results) != count || files[0].File != rows[0].File {
		t.Fatalf("published links = %+v, history files = %+v, results = %d", rows, files, len(results))
	}
	for f := range results {
		if f.ID != rows[0].ID || f.LinkPath != rows[0].LinkPath || f.Path != path || f.Name != "selected" || f.Size != 4 ||
			f.SharedAt.IsZero() || f.ModifiedAt.IsZero() || !f.SharedAt.Equal(rows[0].SharedAt) {
			t.Fatalf("selection returned %+v", f)
		}
		if runtime.GOOS == "darwin" && (f.CreatedAt.IsZero() || f.Identity == "") {
			t.Fatalf("missing macOS descriptor metadata: %+v", f)
		}
	}
}

func TestHistoryWriteFailurePreventsPublishingLink(t *testing.T) {
	dir := t.TempDir()
	s := handlerServer(t)
	target := filepath.Join(dir, "history.json")
	store, err := history.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	s.store = store
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "example.txt")
	if err := os.WriteFile(path, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Share(path); err == nil || len(s.Snapshot()) != 0 || store.Err() == nil {
		t.Fatalf("share after failed history write = %v, links = %+v, history error = %v", err, s.Snapshot(), store.Err())
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if f, err := s.Share(path); err != nil || f.Path != path || store.Err() != nil {
		t.Fatalf("share after restoring storage = %+v, %v", f, err)
	}
}
