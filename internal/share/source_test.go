package share

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"hakolink/internal/history"
)

func TestSavedSourceAndExplicitSelection(t *testing.T) {
	s := handlerServer(t)
	path, old := addFile(t, s, "version.bin", []byte("data"))
	if (runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows") && old.Identity == "" {
		t.Fatal("missing published file identity")
	}
	if got := CheckSource(old.File); got.Kind != SourceOK {
		t.Fatalf("newly saved file = %+v", got)
	}
	if err := os.Rename(path, path+".original"); err != nil {
		t.Fatal(err)
	}
	if got := CheckSource(old.File); got.Kind != SourceMissing {
		t.Fatalf("saved file after rename = %+v", got)
	}
	if err := os.WriteFile(path, []byte("copy"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, old.ModifiedAt, old.ModifiedAt); err != nil {
		t.Fatal(err)
	}
	if got := CheckSource(old.File); got.Kind != SourceReplaced {
		t.Fatalf("replacement with the original size and timestamp = %+v", got)
	}
	legacy := old.File
	legacy.CreatedAt, legacy.Identity = time.Time{}, ""
	if got := CheckSource(legacy); got.Kind != SourceOK {
		t.Fatalf("legacy record with only size and mtime = %+v", got)
	}
	if _, err := s.ShareSaved(old.File); err == nil || len(s.store.Files()) != 1 || s.store.Files()[0].File != old.File {
		t.Fatalf("row toggle accepted a replacement or changed saved metadata: %v", err)
	}
	next, err := s.Share(path)
	if err != nil || next.ID == old.ID || next.Source.Kind != SourceOK {
		t.Fatalf("explicit selection = %+v, %v", next, err)
	}
	if out := request(s, "GET", next.LinkPath, nil); out.Code != 200 || out.Body.String() != "copy" {
		t.Fatalf("replacement link returned %d %q", out.Code, out.Body)
	}
	// A stale row click must not revoke another owner's newer selection.
	if _, err := s.ShareSaved(old.File); err == nil || s.CheckedLinks(next.LinkPath) == nil {
		t.Fatalf("stale row toggle affected the new link: %v", err)
	}
	s.Revoke(next.ID)
	if current, err := s.ShareSaved(next.File); err != nil || current.ID == old.ID || current.ID == next.ID {
		t.Fatalf("row toggle for the saved version = %+v, %v", current, err)
	}
}

func TestExplicitSelectionAfterInPlaceEdit(t *testing.T) {
	s := handlerServer(t)
	path, old := addFile(t, s, "edited", []byte("old"))
	if err := os.WriteFile(path, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	modified := old.ModifiedAt.Add(time.Minute)
	if err := os.Chtimes(path, modified, modified); err != nil {
		t.Fatal(err)
	}
	if got := CheckSource(old.File); got.Kind != SourceModified {
		t.Fatalf("in-place edit = %+v", got)
	}
	next, err := s.Share(path)
	if err != nil || next.ID == old.ID || next.Size != old.Size || next.Identity != old.Identity {
		t.Fatalf("selection after an edit = %+v, %v", next, err)
	}
	if s.CheckedLinks(old.LinkPath) != nil || request(s, "HEAD", old.LinkPath, nil).Code != http.StatusNotFound {
		t.Fatal("old URL survived explicit selection of an edited file")
	}
}

func TestCheckedLinksAndConditionalRequestsDetectChanges(t *testing.T) {
	for _, action := range []string{"use link", "conditional HEAD", "range GET"} {
		t.Run(action, func(t *testing.T) {
			s := handlerServer(t)
			path, f := addFile(t, s, "local.txt", []byte("original"))
			if err := os.Rename(path, path+".moved"); err != nil {
				t.Fatal(err)
			}
			if s.Links(f.LinkPath) == nil {
				t.Fatal("render-time link lookup unexpectedly probed the file")
			}
			switch action {
			case "use link":
				if links := s.CheckedLinks(f.LinkPath); links != nil {
					t.Fatalf("copy action returned stale URLs: %+v", links)
				}
			case "conditional HEAD":
				h := map[string]string{"If-Modified-Since": f.ModifiedAt.UTC().Format(http.TimeFormat)}
				if got := request(s, "HEAD", f.LinkPath, h); got.Code != http.StatusNotFound {
					t.Fatalf("conditional HEAD returned %d", got.Code)
				}
			case "range GET":
				if got := request(s, "GET", f.LinkPath, map[string]string{"Range": "bytes=1-"}); got.Code != http.StatusNotFound {
					t.Fatalf("range GET returned %d", got.Code)
				}
			}
			if err := os.Rename(path+".moved", path); err != nil {
				t.Fatal(err)
			}
			s.CheckSources()
			if s.CheckedLinks(f.LinkPath) != nil || request(s, "GET", f.LinkPath, nil).Code != 404 || len(s.store.Downloads(path)) != 0 {
				t.Fatal("restoring the original path revived a revoked URL or recorded a rejected request")
			}
		})
	}
}

func TestTemporarySourceErrorRecoversSameURL(t *testing.T) {
	s := handlerServer(t)
	path, f := addFile(t, s, "temporary", []byte("abc"))
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	// A symlink loop produces a repeatable lookup error even when running as
	// root. It supplies no evidence about the identity of the selected file.
	if err := os.Symlink(path, path); err != nil {
		t.Skipf("cannot create a symlink: %v", err)
	}
	if got := CheckSource(f.File); got.Kind != SourceUnavailable || got.Detail == "" {
		t.Fatalf("temporary saved-file error = %+v", got)
	}
	s.CheckSources()
	if row := s.Snapshot()[0]; row.Revoked || row.Source.Kind != SourceUnavailable || row.Source.Detail == "" {
		t.Fatalf("temporarily unavailable share = %+v", row)
	}
	if s.Links(f.LinkPath) != nil || s.CheckedLinks(f.LinkPath) != nil {
		t.Fatal("temporary source error left a copyable URL")
	}
	for _, method := range []string{"GET", "HEAD"} {
		if got := request(s, method, f.LinkPath, map[string]string{"Range": "bytes=1-", "Accept": "text/html"}); got.Code != http.StatusServiceUnavailable || got.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Fatalf("%s returned %d with %v on a temporary lookup failure", method, got.Code, got.Header())
		}
	}
	if _, err := s.Share(path); err == nil || len(s.store.Downloads(path)) != 0 {
		t.Fatalf("selection with unreadable source = %v, history %+v", err, s.store.Downloads(path))
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	if got := request(s, "GET", f.LinkPath, nil); got.Code != 200 || got.Body.String() != "abc" {
		t.Fatalf("restored URL = %d %q", got.Code, got.Body)
	}
	if row := s.Snapshot()[0]; row.ID != f.ID || row.Source.Kind != SourceOK || len(s.Links(f.LinkPath)) != 1 {
		t.Fatalf("restored share = %+v", row)
	}
}

func TestAcceptedReaderDrainsAfterPathChange(t *testing.T) {
	for _, kind := range []SourceKind{SourceMissing, SourceReplaced} {
		s := handlerServer(t)
		path, f := addFile(t, s, "original", []byte("selected bytes"))
		w := headerObserver{httptest.NewRecorder(), func() {
			if kind == SourceMissing {
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			} else {
				replacement := filepath.Join(filepath.Dir(path), "replacement")
				if err := os.WriteFile(replacement, []byte("new bytes"), 0600); err != nil {
					t.Fatal(err)
				}
				// MoveFileEx may reject an open destination. Put the replacement
				// at the original path before the next source check on Windows.
				if runtime.GOOS == "windows" {
					if err := os.Rename(path, path+".moved"); err != nil {
						t.Fatal(err)
					}
				}
				if err := os.Rename(replacement, path); err != nil {
					t.Fatal(err)
				}
			}
			s.CheckSources()
			if rows := s.Snapshot(); len(rows) != 1 || rows[0].Source.Kind != kind || !rows[0].Revoked || len(rows[0].Active) != 1 {
				t.Fatalf("draining generation = %+v, want source kind %v", rows, kind)
			}
			if got := request(s, "GET", f.LinkPath, nil); got.Code != http.StatusNotFound {
				t.Fatalf("new request after path change returned %d", got.Code)
			}
		}}
		s.serveHTTP(w, httptest.NewRequest("GET", f.LinkPath, nil))
		if w.Body.String() != "selected bytes" || s.store.Downloads(path)[0].Attempts[0].Status != history.Completed {
			t.Fatalf("accepted download after path change = %q, %+v", w.Body, s.store.Downloads(path))
		}
	}
}

func TestEditOfDrainingDescriptorAbortsOnlyOldGeneration(t *testing.T) {
	s := handlerServer(t)
	path, f := addFile(t, s, "original", bytes.Repeat([]byte("x"), 128<<10))
	var handle *os.File
	var fresh Share
	w := headerObserver{httptest.NewRecorder(), func() {
		handle = s.files[f.ID].file
		if err := os.Rename(path, path+".moved"); err != nil {
			t.Fatal(err)
		}
		s.CheckSources()
		if err := os.WriteFile(path, []byte("fresh"), 0600); err != nil {
			t.Fatal(err)
		}
		var err error
		fresh, err = s.Share(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path+".moved", 17); err != nil {
			t.Fatal(err)
		}
		s.CheckSources()
	}}
	func() {
		defer func() {
			if p := recover(); p != http.ErrAbortHandler {
				t.Fatalf("changed download panic = %v", p)
			}
		}()
		s.serveHTTP(w, httptest.NewRequest("GET", f.LinkPath, nil))
	}()
	downloads := s.store.Downloads(path)
	if len(downloads) != 1 || downloads[0].File != f.File || len(downloads[0].Attempts) != 1 ||
		downloads[0].Attempts[0].Status != history.SourceModified || downloads[0].Attempts[0].BytesSent != 0 ||
		s.store.Files()[0].Completed != 0 || s.store.Files()[0].File != fresh.File {
		t.Fatalf("old attempt after editing the draining descriptor = %+v, files = %+v", downloads, s.store.Files())
	}
	if _, err := handle.Stat(); !errors.Is(err, os.ErrClosed) || s.CheckedLinks(fresh.LinkPath) == nil {
		t.Fatalf("old descriptor = %v, fresh links = %+v", err, s.CheckedLinks(fresh.LinkPath))
	}
}

type afterBodyWrite struct {
	http.ResponseWriter
	after func()
}

func (w afterBodyWrite) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w afterBodyWrite) Write(p []byte) (int, error) {
	n, err := w.ResponseWriter.Write(p)
	w.after()
	return n, err
}

func TestHTTPAbortsBeforeFlushingModifiedFile(t *testing.T) {
	s := handlerServer(t)
	path, f := addFile(t, s, "buffered", []byte("buffered bytes"))
	edited := sync.OnceFunc(func() {
		if err := os.Truncate(path, 1); err != nil {
			t.Error(err)
		}
	})
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.serveHTTP(afterBodyWrite{w, edited}, r)
	}))
	defer ts.Close()
	resp, err := ts.Client().Get(ts.URL + f.LinkPath)
	if err == nil {
		_, err = io.ReadAll(resp.Body)
		resp.Body.Close()
		if err == nil {
			t.Fatal("client received a complete HTTP response after the source changed")
		}
	}
	s.inFlight.Wait()
	downloads := s.store.Downloads(path)
	if len(downloads) != 1 || len(downloads[0].Attempts) != 1 {
		t.Fatalf("missing terminal attempt: %+v", downloads)
	}
	a := downloads[0].Attempts[0]
	if a.Status != history.SourceModified || a.BytesSent != a.TotalBytes || s.store.Files()[0].Completed != 0 {
		t.Fatalf("buffered bytes counted as a completed download: %+v", a)
	}
}
