package share

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hakolink/internal/history"
)

func launchWithHistory(t *testing.T, path string) *Server {
	t.Helper()
	store, err := history.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	s, err := Start(nil, 0, store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}

func restartServer(t *testing.T, s *Server, path string) *Server {
	t.Helper()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	return launchWithHistory(t, path)
}

func TestRestartPreservesURLDeadlineAndAllowance(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	s := launchWithHistory(t, target)
	path, _ := addFile(t, s, "report", []byte("1234"))
	first, err := s.ShareWithLimits(path, history.ShareLimits{LifetimeHours: 24, MaxRequests: 3})
	if err != nil {
		t.Fatal(err)
	}
	url := s.Links(first.LinkPath)[0].URL
	if got := request(s, "GET", first.LinkPath, map[string]string{"Range": "bytes=0-1"}); got.Code != 206 {
		t.Fatal(got.Code)
	}
	s.serveHTTP(interruptedWriter{httptest.NewRecorder()}, httptest.NewRequest("GET", first.LinkPath, nil))
	s = restartServer(t, s, target)
	s.inFlight.Wait() // No explicit source check or download triggers recovery.
	if got := s.Links(first.LinkPath); len(got) != 1 || got[0].URL != url {
		t.Fatalf("original URL %s, restored links %+v", url, got)
	}
	if page := linkRequest(s, "GET", first.LinkPath, "text/html"); page.Code != http.StatusOK {
		t.Fatal(page.Code)
	}
	got := s.Snapshot()[0]
	if got.LinkPath != first.LinkPath || got.Limits != first.Limits || !got.SharedAt.Equal(first.SharedAt) ||
		got.UsedRequests != 2 || len(s.store.Downloads(path)) != 2 {
		t.Fatalf("restored %+v, original %+v", got, first)
	}
	if out := request(s, "GET", first.LinkPath+"?download=1", nil); out.Code != 200 || out.Body.String() != "1234" {
		t.Fatalf("last download = %d %q", out.Code, out.Body)
	}
	s = restartServer(t, s, target)
	if got := request(s, "GET", first.LinkPath, nil); got.Code != 404 || len(s.Snapshot()) != 0 {
		t.Fatalf("exhausted link restored: %d", got.Code)
	}
}

func TestReconnectDuringSessionAndAcrossRestart(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	s := launchWithHistory(t, target)
	dir := filepath.Join(t.TempDir(), "drive")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "file")
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	first, err := s.ShareWithLimits(path, history.ShareLimits{LifetimeHours: 1, MaxRequests: 5})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if out := request(s, "GET", first.LinkPath, nil); out.Body.String() != "original" {
			t.Fatalf("download %d: %s", i, out.Body)
		}
		if err := os.Rename(dir, dir+".offline"); err != nil {
			t.Fatal(err)
		}
		if i == 1 {
			s = restartServer(t, s, target)
		}
		s.CheckSources()
		if rows := s.Snapshot(); len(rows) != 1 || rows[0].Source.Kind != SourceWaiting || len(s.Links(first.LinkPath)) != 0 {
			t.Fatalf("offline share: %+v", rows)
		}
		if out := request(s, "GET", first.LinkPath, nil); out.Code != http.StatusServiceUnavailable {
			t.Fatalf("missing drive response: %d", out.Code)
		}
		if err := os.Rename(dir+".offline", dir); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, first.ModifiedAt, first.ModifiedAt.Add(time.Duration(i+1)*time.Hour)); err != nil {
			t.Fatal(err)
		}
		s.CheckSources()
		if rows := s.Snapshot(); len(rows) != 1 || rows[0].Source.Kind != SourceOK || rows[0].LinkPath != first.LinkPath ||
			!rows[0].SharedAt.Equal(first.SharedAt) || rows[0].UsedRequests != uint64(i+1) {
			t.Fatalf("reconnected share: %+v", rows)
		}
	}
}

func TestRestoreRejectsChangedBytesWithOriginalMetadata(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	s := launchWithHistory(t, target)
	path, old := addFile(t, s, "report.txt", []byte("abc"))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("xyz"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, old.ModifiedAt, old.ModifiedAt); err != nil {
		t.Fatal(err)
	}
	s = launchWithHistory(t, target)
	if got := request(s, "GET", old.LinkPath, nil); got.Code != 404 || len(s.store.Downloads(path)) != 0 {
		t.Fatalf("replacement exposed under old URL: %d %q", got.Code, got.Body)
	}
	if _, err := s.ShareSaved(old.File); err == nil {
		t.Fatal("the saved switch accepted a changed fingerprint")
	}
	next, err := s.Share(path)
	if err != nil || next.LinkPath == old.LinkPath {
		t.Fatalf("explicit replacement: %+v, %v", next, err)
	}
}

func TestIdleLinkRequiresIdentityUntilRecovery(t *testing.T) {
	s := handlerServer(t)
	path, link := addFile(t, s, "report", []byte("original"))
	file, info, err := openRegularSource(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	// Isolate a change in file ID from creation time and content on every OS.
	f := s.files[link.ID]
	f.share.Identity = "previous file ID"
	if _, status := f.verifySource(file, info, false); status.Kind != SourceReplaced {
		t.Fatalf("reopened idle link: %+v", status)
	}
	if _, status := f.verifySource(file, info, true); status.Kind != SourceOK {
		t.Fatalf("verified recovery: %+v", status)
	}
}

func TestIdleLinkRechecksTimestampWithoutHoldingTheDrive(t *testing.T) {
	s := handlerServer(t)
	path, _ := addFile(t, s, "file.bin", []byte("original"))
	link, err := s.ShareWithLimits(path, history.ShareLimits{LifetimeHours: 1, MaxRequests: 3})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 2 {
		if s.files[link.ID].file != nil {
			t.Fatal("idle link kept its file open")
		}
		if err := os.Chtimes(path, link.ModifiedAt, link.ModifiedAt.Add(time.Duration(i+1)*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if out := request(s, "GET", link.LinkPath, nil); out.Code != 200 || out.Body.String() != "original" {
			t.Fatalf("timestamp-only edit: %d %q", out.Code, out.Body)
		}
	}
	s.CheckSources()
	row := s.Snapshot()[0]
	if s.files[link.ID].file != nil || !row.SharedAt.Equal(link.SharedAt) || row.UsedRequests != 2 {
		t.Fatalf("idle link after recheck: %+v", row)
	}
}

func TestChangedVolumeIDRequiresMatchingOriginalPathAndContents(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	s := launchWithHistory(t, target)
	path, link := addFile(t, s, "report.bin", []byte("original"))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	row, _ := s.store.Lookup(path)
	row.Link.VolumeID, row.Link.RelativePath = "previous-volume", link.Name
	if err := s.store.RecordShare(row.File, row.Link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("different"), 0600); err != nil {
		t.Fatal(err)
	}
	s = launchWithHistory(t, target)
	if got := request(s, "GET", link.LinkPath, nil); got.Code != http.StatusServiceUnavailable {
		t.Fatalf("different file on another drive: %d", got.Code)
	}
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := request(s, "GET", link.LinkPath, nil); got.Code != 200 || got.Body.String() != "original" {
		t.Fatalf("matching file with changed volume ID: %d %q", got.Code, got.Body)
	}
}

func TestSingleSendRestoresOnlyAfterInterruption(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	s := launchWithHistory(t, target)
	path, _ := addFile(t, s, "once", []byte("example"))
	one, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 1})
	if err != nil {
		t.Fatal(err)
	}
	s.serveHTTP(interruptedWriter{httptest.NewRecorder()}, httptest.NewRequest("GET", one.LinkPath, nil))
	s = restartServer(t, s, target)
	if out := request(s, "GET", one.LinkPath, nil); out.Code != 200 || out.Body.String() != "example" {
		t.Fatalf("retry failed: %d %s", out.Code, out.Body)
	}
	s = restartServer(t, s, target)
	if got := request(s, "GET", one.LinkPath, nil); got.Code != 404 {
		t.Fatal("completed single-use link restored")
	}
}

func TestCancelPendingRestore(t *testing.T) {
	for _, action := range []string{"revoke", "remove", "expire"} {
		t.Run(action, func(t *testing.T) {
			target := filepath.Join(t.TempDir(), "history.json")
			s := launchWithHistory(t, target)
			path, _ := addFile(t, s, "notes", []byte("abc"))
			first, err := s.ShareWithLimits(path, history.ShareLimits{LifetimeHours: 1})
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path, path+".offline"); err != nil {
				t.Fatal(err)
			}
			s = launchWithHistory(t, target)
			s.CheckSources()
			current := s.Snapshot()[0]
			switch action {
			case "revoke":
				err = s.Revoke(current.ID)
			case "remove":
				err = s.Remove(path)
			case "expire":
				s.mu.Lock()
				s.downloadOpen(s.files[current.ID], current.SharedAt.Add(time.Hour))
				s.mu.Unlock()
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path+".offline", path); err != nil {
				t.Fatal(err)
			}
			s = restartServer(t, s, target)
			if out := request(s, "GET", first.LinkPath, nil); out.Code != 404 || len(s.Snapshot()) != 0 {
				t.Fatalf("restored cancelled link: %d", out.Code)
			}
			next, err := s.Share(path)
			if err != nil || (next.LinkPath == first.LinkPath) != (action != "remove") {
				t.Fatalf("unexpected key after %s: %+v %v", action, next, err)
			}
		})
	}
}

func TestLegacyAndExpiredEntriesStayOff(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	s := launchWithHistory(t, target)
	_, legacy := addFile(t, s, "legacy", []byte("legacy"))
	path, live := addFile(t, s, "expired", []byte("expired"))
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.store.RecordShare(legacy.File, history.Link{}); err != nil {
		t.Fatal(err)
	}
	row, _ := s.store.Lookup(path)
	row.File.Limits.LifetimeHours = 1
	row.File.SharedAt = time.Now().Add(-time.Hour)
	if err := s.store.RecordShare(row.File, row.Link); err != nil {
		t.Fatal(err)
	}
	s = launchWithHistory(t, target)
	if len(s.Snapshot()) != 0 || len(s.store.Files()) != 2 || request(s, "GET", live.LinkPath, nil).Code != 404 {
		t.Fatal("startup enabled an expired or legacy entry, or lost history")
	}
}

func TestFailedReservationDoesNotSendBytesOrConsumeQuota(t *testing.T) {
	s := handlerServer(t)
	target := filepath.Join(t.TempDir(), "history.json")
	store, err := history.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	s.store = store
	path, _ := addFile(t, s, "private", []byte("private data"))
	link, err := s.ShareWithLimits(path, history.ShareLimits{MaxRequests: 2})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(target, target+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	out := request(s, "GET", link.LinkPath, nil)
	if out.Code != 503 || out.Header().Get("Content-Disposition") != "" || out.Body.String() == "private data" ||
		s.Snapshot()[0].UsedRequests != 0 || len(store.Downloads(path)) > 0 {
		t.Fatalf("failed admission: %d %q %+v", out.Code, out.Body, s.Snapshot())
	}
	if err := s.Revoke(link.ID); err == nil || len(s.Links(link.LinkPath)) == 0 {
		t.Fatal("a failed save pretended to disable the link")
	}
	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if out = request(s, "GET", link.LinkPath, nil); out.Code != 200 || s.Snapshot()[0].UsedRequests != 1 {
		t.Fatalf("retry status=%d, snapshot=%+v", out.Code, s.Snapshot())
	}
}
