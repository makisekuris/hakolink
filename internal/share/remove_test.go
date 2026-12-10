package share

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"lanshare/internal/history"
)

type pausedDownloadHeaders struct {
	http.ResponseWriter
	beforeBegin bool
	pause       func()
}

func (w pausedDownloadHeaders) Header() http.Header {
	if w.beforeBegin {
		w.pause()
	}
	return w.ResponseWriter.Header()
}

func (w pausedDownloadHeaders) WriteHeader(status int) {
	w.ResponseWriter.WriteHeader(status)
	if !w.beforeBegin {
		w.pause()
	}
}

func TestRemoveDrainsAcceptedDownloadAcrossReshare(t *testing.T) {
	for _, tc := range []struct {
		name        string
		beforeBegin bool
	}{{"before history begins", true}, {"during download", false}} {
		t.Run(tc.name, func(t *testing.T) {
			s := handlerServer(t)
			const data = "abcdefgh"
			path, old := addFile(t, s, "removed.txt", []byte(data))
			_, other := addFile(t, s, "retained.txt", []byte("retained"))
			handle := s.files[old.ID].file
			request(s, "GET", old.LinkPath, nil)

			paused, proceed := make(chan struct{}), make(chan struct{})
			pause := sync.OnceFunc(func() { close(paused); <-proceed })
			resume := sync.OnceFunc(func() { close(proceed) })
			ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				s.serveHTTP(pausedDownloadHeaders{w, tc.beforeBegin, pause}, r)
			}))
			defer ts.Close()
			req, err := http.NewRequestWithContext(t.Context(), "GET", ts.URL+old.LinkPath, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("User-Agent", "remove-test")
			done := make(chan struct{})
			go func() {
				defer close(done)
				resp, err := ts.Client().Do(req)
				if err != nil {
					t.Error(err)
					return
				}
				defer resp.Body.Close()
				body, err := io.ReadAll(resp.Body)
				if err != nil || resp.StatusCode != http.StatusOK || string(body) != data {
					t.Errorf("accepted download returned %d %q, %v", resp.StatusCode, body, err)
				}
			}()
			defer func() { resume(); <-done }()
			select {
			case <-paused:
			case <-done:
				t.Fatal("download finished before the pause")
			case <-time.After(5 * time.Second):
				t.Fatal("download did not reach the pause")
			}

			s.Revoke(old.ID)
			current, err := s.Share(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Remove(path); err != nil {
				t.Fatal(err)
			}
			for _, link := range []Share{old, current} {
				if s.Links(link.LinkPath) != nil || request(s, "GET", link.LinkPath, nil).Code != http.StatusNotFound {
					t.Fatalf("removed link still usable: %s", link.LinkPath)
				}
			}
			if rows := s.Snapshot(); len(rows) != 1 || rows[0].ID != other.ID {
				t.Fatalf("visible links after removal = %+v", rows)
			}
			if rows := s.store.Files(); len(rows) != 1 || rows[0].File != other.File || len(s.store.Downloads(path)) != 0 {
				t.Fatalf("saved shares after removal = %+v", rows)
			}

			fresh, err := s.Share(path)
			if err != nil || fresh.ID == old.ID || fresh.ID == current.ID {
				t.Fatalf("new share = %+v, %v", fresh, err)
			}
			// The same client can resume a new download while its removed link
			// still has an accepted request for this exact file version.
			r := httptest.NewRequest("GET", fresh.LinkPath, nil)
			r.RemoteAddr = ts.Listener.Addr().String()
			r.Header.Set("User-Agent", req.UserAgent())
			s.serveHTTP(interruptedWriter{httptest.NewRecorder()}, r)
			interrupted := s.store.Downloads(path)
			if len(interrupted) != 1 || interrupted[0].Attempts[0].Status != history.Interrupted {
				t.Fatalf("fresh interrupted history = %+v", interrupted)
			}
			r.Header.Set("Range", "bytes=3-")
			out := httptest.NewRecorder()
			s.serveHTTP(out, r)
			if out.Code != http.StatusPartialContent || out.Body.String() != data[3:] {
				t.Fatalf("new range returned %d %q", out.Code, out.Body)
			}
			resume()
			<-done
			s.inFlight.Wait()
			if rows := s.store.Downloads(path); len(rows) != 1 || rows[0].ID != interrupted[0].ID ||
				len(rows[0].Attempts) != 2 || rows[0].Attempts[1].Status != history.Completed {
				t.Fatalf("history after removed download finished = %+v", rows)
			}
			if row, err := s.Share(path); err != nil || row.ID != fresh.ID || row.Completed != 1 || row.BytesSent != uint64(len(data)) {
				t.Fatalf("new link after the old transfer drained = %+v, %v", row, err)
			}
			if _, err := handle.Stat(); !errors.Is(err, os.ErrClosed) {
				t.Fatalf("drained file handle = %v", err)
			}
		})
	}
}

func TestRemoveFailedSaveKeepsLinkAndCanRetry(t *testing.T) {
	s := handlerServer(t)
	target := filepath.Join(t.TempDir(), "history.json")
	store, err := history.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	s.store = store
	path, f := addFile(t, s, "original.txt", []byte("original"))
	request(s, "GET", f.LinkPath, nil)
	if err := os.Rename(target, target+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	w := headerObserver{httptest.NewRecorder(), func() {
		if err := s.Remove(path); err == nil || store.Err() == nil {
			t.Fatalf("remove with failed save = %v, store error = %v", err, store.Err())
		}
		if rows := s.Snapshot(); len(rows) != 1 || rows[0].ID != f.ID || len(store.Downloads(path)) != 1 ||
			len(s.Links(f.LinkPath)) == 0 || request(s, "HEAD", f.LinkPath, nil).Code != http.StatusOK {
			t.Fatalf("failed removal changed the link or its history: %+v", rows)
		}
		if err := os.Remove(target); err != nil {
			t.Fatal(err)
		}
	}}
	s.serveHTTP(w, httptest.NewRequest("GET", f.LinkPath, nil))
	if rows := store.Downloads(path); len(rows) != 2 || store.Err() != nil {
		t.Fatalf("accepted download after failed removal = %+v, %v", rows, store.Err())
	}
	if err := s.Remove(path); err != nil || store.Err() != nil {
		t.Fatalf("remove after storage recovered = %v, store error = %v", err, store.Err())
	}
	reopened, err := history.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(reopened.Files()) != 0 || len(s.Snapshot()) != 0 || request(s, "HEAD", f.LinkPath, nil).Code != http.StatusNotFound {
		t.Fatal("retry left a saved entry or live link")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
		t.Fatalf("source file after removal = %q, %v", data, err)
	}
}

func TestRemoveDuringConcurrentDownloadFinishes(t *testing.T) {
	s := handlerServer(t)
	path, old := addFile(t, s, "concurrent.txt", []byte("file"))
	const clients = 8
	var accepted, finished sync.WaitGroup
	accepted.Add(clients)
	proceed := make(chan struct{})
	for range clients {
		finished.Go(func() {
			w := headerObserver{httptest.NewRecorder(), func() { accepted.Done(); <-proceed }}
			s.serveHTTP(w, httptest.NewRequest("GET", old.LinkPath, nil))
			if w.Body.String() != "file" {
				t.Errorf("accepted response = %q", w.Body)
			}
		})
	}
	accepted.Wait()
	removed := make(chan error, 1)
	go func() {
		<-proceed
		removed <- s.Remove(path)
	}()
	close(proceed)
	err := <-removed
	finished.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if rows := s.store.Files(); len(rows) != 0 || len(s.store.Downloads(path)) != 0 || len(s.Snapshot()) != 0 {
		t.Fatalf("removed share after racing download completions = %+v", rows)
	}
}
