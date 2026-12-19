package share

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"hakolink/internal/history"
)

func summaryForPath(t *testing.T, s *Server, path string) history.Summary {
	t.Helper()
	row, ok := s.store.Lookup(path)
	if !ok {
		t.Fatalf("missing saved file %q", path)
	}
	return row
}

func TestGroupingPreservesLiveDownloadAndRemainingAllowance(t *testing.T) {
	s := handlerServer(t)
	path, link := addLimitedFile(t, s, "grouped.txt", []byte("grouped"), history.ShareLimits{
		LifetimeHours: 24,
		MaxRequests:   2,
	})
	if out := request(s, http.MethodGet, link.LinkPath, nil); out.Code != http.StatusOK {
		t.Fatal(out.Code)
	}
	before := summaryForPath(t, s, path)

	group, err := s.store.CreateGroup("Project", []history.Summary{before})
	if err != nil {
		t.Fatal(err)
	}
	if group.ID == "" || group.Name != "Project" {
		t.Fatalf("created group = %+v", group)
	}
	row := summaryForPath(t, s, path)
	if row.Membership.GroupID != group.ID || row.Membership.EntryKey == "" {
		t.Fatalf("membership = %+v, group = %+v", row.Membership, group)
	}
	if row.Link != before.Link || row.File != before.File || row.UsedRequests != 1 || len(s.store.Downloads(path)) != 1 {
		t.Fatalf("grouping changed file link or limits: before %+v, after %+v", before, row)
	}

	if live := s.Snapshot(); len(live) != 1 || live[0].ID != link.ID || live[0].LinkPath != link.LinkPath {
		t.Fatalf("live link after grouping = %+v", live)
	}

	if err := s.store.MoveFiles([]history.Summary{row}, ""); err != nil {
		t.Fatal(err)
	}
	ungrouped := summaryForPath(t, s, path)
	if ungrouped.Membership != (history.Membership{}) || ungrouped.Link.ID != before.Link.ID {
		t.Fatalf("moving file out changed its state: %+v", ungrouped)
	}
	if out := request(s, http.MethodGet, link.LinkPath, nil); out.Code != http.StatusOK || out.Body.String() != "grouped" {
		t.Fatalf("direct link after moving out returned %d %q", out.Code, out.Body)
	}
	if out := request(s, http.MethodGet, link.LinkPath, nil); out.Code != http.StatusNotFound {
		t.Fatalf("exhausted link after move returned %d", out.Code)
	}
}

func TestGroupedFileRestartAndReplacement(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	s := launchWithHistory(t, target)
	path, old := addFile(t, s, "report.txt", []byte("original"))
	if _, err := s.store.CreateGroup("Reports", s.store.Files()); err != nil {
		t.Fatal(err)
	}
	member := summaryForPath(t, s, path).Membership
	s = restartServer(t, s, target)
	s.inFlight.Wait()
	if row := summaryForPath(t, s, path); row.Membership != member || len(s.Links(old.LinkPath)) != 1 {
		t.Fatalf("restart lost membership or link: %+v", row)
	}
	if err := os.WriteFile(path, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	next, err := s.Share(path)
	if err != nil {
		t.Fatal(err)
	}
	if next.LinkPath == old.LinkPath || summaryForPath(t, s, path).Membership != (history.Membership{}) {
		t.Fatal("a different file inherited the original link or group")
	}
}

func TestGroupMoveKeepsDisabledLinkAndReenable(t *testing.T) {
	s := handlerServer(t)
	path, first := addLimitedFile(t, s, "paused.txt", []byte("paused"), history.ShareLimits{MaxRequests: 1})
	if err := s.Revoke(first.ID); err != nil {
		t.Fatal(err)
	}
	paused := summaryForPath(t, s, path)
	if paused.Link.Enabled {
		t.Fatalf("revoked link remained enabled: %+v", paused)
	}
	group, err := s.store.CreateGroup("Paused", []history.Summary{paused})
	if err != nil {
		t.Fatal(err)
	}
	member := summaryForPath(t, s, path).Membership
	if member.GroupID != group.ID || member.EntryKey == "" {
		t.Fatalf("disabled file membership = %+v", member)
	}

	reopened, err := s.ShareSaved(paused.File)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.ID == first.ID || reopened.LinkPath != first.LinkPath {
		t.Fatalf("re-enabled file did not reuse its direct URL generation: first %+v, reopened %+v", first, reopened)
	}
	reenabled := summaryForPath(t, s, path)
	if reenabled.Membership != member || !reenabled.Link.Enabled || reenabled.UsedRequests != 0 {
		t.Fatalf("re-enabling changed group or allowance: %+v", reenabled)
	}
}

func TestGroupMoveWhileDownloadIsAccepted(t *testing.T) {
	s := handlerServer(t)
	data := bytes.Repeat([]byte("group"), 1<<16)
	path, link := addLimitedFile(t, s, "active.bin", data, history.ShareLimits{MaxRequests: 2})
	initial := summaryForPath(t, s, path)
	first, err := s.store.CreateGroup("First", []history.Summary{initial})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.store.CreateGroup("Second", nil)
	if err != nil {
		t.Fatal(err)
	}

	out := httptest.NewRecorder()
	s.serveHTTP(headerObserver{out, func() {
		accepted := summaryForPath(t, s, path)
		if accepted.Membership.GroupID != first.ID || accepted.UsedRequests != 1 {
			t.Fatalf("expected one admitted download in first group, got %+v", accepted)
		}
		if err := s.store.MoveFiles([]history.Summary{accepted}, second.ID); err != nil {
			t.Fatal(err)
		}
	}}, httptest.NewRequest(http.MethodGet, link.LinkPath, nil))
	if out.Code != http.StatusOK || !bytes.Equal(out.Body.Bytes(), data) {
		t.Fatalf("accepted download after move returned %d and %d bytes", out.Code, out.Body.Len())
	}
	final := summaryForPath(t, s, path)
	if final.Membership.GroupID != second.ID || final.UsedRequests != 1 || len(s.store.Downloads(path)) != 1 {
		t.Fatalf("active move lost membership or history: %+v, downloads=%+v", final, s.store.Downloads(path))
	}
}

func TestDissolveGroupKeepsDirectLink(t *testing.T) {
	s := handlerServer(t)
	path, link := addLimitedFile(t, s, "dissolve.txt", []byte("dissolve"), history.ShareLimits{MaxRequests: 3})
	row := summaryForPath(t, s, path)
	group, err := s.store.CreateGroup("Temporary", []history.Summary{row})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.store.RenameGroup(group.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	catalog := s.store.Catalog()
	if len(catalog.Groups) != 1 || catalog.Groups[0].Name != "Renamed" {
		t.Fatalf("renamed group catalog = %+v", catalog.Groups)
	}
	if err := s.store.DissolveGroup(group.ID); err != nil {
		t.Fatal(err)
	}
	if catalog := s.store.Catalog(); len(catalog.Groups) != 0 || len(catalog.Files) != 1 || catalog.Files[0].Membership != (history.Membership{}) {
		t.Fatalf("dissolved group catalog = %+v", catalog)
	}
	if out := request(s, http.MethodGet, link.LinkPath, nil); out.Code != http.StatusOK || out.Body.String() != "dissolve" {
		t.Fatalf("direct link after dissolve returned %d %q", out.Code, out.Body)
	}
}
