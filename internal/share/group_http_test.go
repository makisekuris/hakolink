package share

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"hakolink/internal/history"
)

func createTestGroup(t *testing.T, s *Server, name string, rows []history.Summary) history.Group {
	t.Helper()
	group, err := s.store.CreateGroup(name, rows)
	if err != nil {
		t.Fatal(err)
	}
	if group.LinkKey == "" || group.LinkKey == group.ID {
		t.Fatal("expected a separate public key")
	}
	return group
}

func TestDesktopReorderKeepsGroupPageAndDownloadLinks(t *testing.T) {
	s := handlerServer(t)
	path, direct := addFile(t, s, "first.txt", []byte("first"))
	second, _ := addFile(t, s, "second.txt", []byte("second"))
	group := createTestGroup(t, s, "Files", s.store.Files())
	member := groupMemberPath(group, summaryForPath(t, s, path))
	if err := s.store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	undo, err := s.store.InsertFilesWithUndo([]history.Summary{summaryForPath(t, s, path)}, group,
		history.Insertion{Neighbor: summaryForPath(t, s, second), After: true})
	if err != nil || undo == nil || s.store.Catalog().Files[0].File.Path != second {
		t.Fatalf("desktop reorder failed: %v", err)
	}
	page := request(s, "GET", GroupLinkPath(group), nil)
	body := page.Body.String()
	if page.Code != 200 || strings.Index(body, "first.txt") < 0 || strings.Index(body, "first.txt") >= strings.Index(body, "second.txt") {
		t.Fatal("the recipient page lost name order")
	}
	if got := request(s, "GET", member, nil); got.Code != 200 || got.Body.String() != "first" {
		t.Fatalf("original member URL after reorder: %d", got.Code)
	}
	if err := s.store.UndoMove(undo); err != nil {
		t.Fatal(err)
	}
	if got := request(s, "GET", direct.LinkPath, nil); got.Code != 200 || got.Body.String() != "first" {
		t.Fatalf("direct download after undo: %d", got.Code)
	}
	if row := summaryForPath(t, s, path); row.Completed != 2 || groupMemberPath(group, row) != member {
		t.Fatalf("reorder or undo changed the URL or download history: %+v", row)
	}
}

func TestCrossGroupInsertionOnlyReplacesMovedMemberURL(t *testing.T) {
	s := handlerServer(t)
	path, direct := addFile(t, s, "z.txt", []byte("incoming"))
	source := createTestGroup(t, s, "Source", s.store.Files())
	anchor, _ := addFile(t, s, "a.txt", []byte("existing"))
	target := createTestGroup(t, s, "Target", []history.Summary{summaryForPath(t, s, anchor)})
	if err := s.store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	moving, neighbor := summaryForPath(t, s, path), summaryForPath(t, s, anchor)
	oldURL, stableURL := groupMemberPath(source, moving), groupMemberPath(target, neighbor)
	undo, err := s.store.InsertFilesWithUndo([]history.Summary{moving}, target, history.Insertion{Neighbor: neighbor})
	if err != nil || undo == nil || s.store.Catalog().Files[0].File.Path != path {
		t.Fatalf("cross-group insertion failed: %v", err)
	}
	newURL := groupMemberPath(target, summaryForPath(t, s, path))
	page := request(s, "GET", GroupLinkPath(target), nil).Body.String()
	if strings.Index(page, stableURL) < 0 || strings.Index(page, stableURL) >= strings.Index(page, newURL) {
		t.Fatal("recipient page lost name order or the existing member URL")
	}
	if request(s, "GET", oldURL, nil).Code != 404 || request(s, "GET", newURL, nil).Code != 200 ||
		request(s, "GET", stableURL, nil).Code != 200 {
		t.Fatal("insertion did not preserve access for the shifted file and move access for the incoming file")
	}
	if err := s.store.UndoMove(undo); err != nil {
		t.Fatal(err)
	}
	restored := summaryForPath(t, s, path)
	if restored.Completed != 1 || summaryForPath(t, s, anchor).Completed != 1 ||
		request(s, "GET", oldURL, nil).Code != 404 || request(s, "GET", newURL, nil).Code != 404 ||
		request(s, "GET", groupMemberPath(source, restored), nil).Code != 200 ||
		request(s, "GET", direct.LinkPath, nil).Code != 200 || request(s, "GET", stableURL, nil).Code != 200 {
		t.Fatal("undo lost downloads, restored obsolete URLs or revoked a stable URL")
	}
}

func TestGroupPageAndMemberShareTheDirectAllowance(t *testing.T) {
	s := handlerServer(t)
	path, direct := addLimitedFile(t, s, "report.txt", []byte("abcdef"), history.ShareLimits{MaxRequests: 2})
	_, hidden := addFile(t, s, "hidden.txt", []byte("hidden"))
	if err := s.Revoke(hidden.ID); err != nil {
		t.Fatal(err)
	}
	group := createTestGroup(t, s, "Reports", s.store.Files())
	page := GroupLinkPath(group)
	row := summaryForPath(t, s, path)
	member := groupMemberPath(group, row)
	get := request(s, "GET", page, nil)
	head := request(s, "HEAD", page, nil)
	if get.Code != 200 || head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") != get.Header().Get("Content-Length") ||
		!strings.Contains(get.Body.String(), `href="`+member+`"`) || !strings.Contains(get.Body.String(), direct.Name) {
		t.Fatalf("group page or HEAD incorrect: %d, %d", get.Code, head.Code)
	}
	for _, private := range []string{filepath.Dir(path), row.Link.ID, group.ID, hidden.Name, hidden.ID} {
		if strings.Contains(get.Body.String(), private) {
			t.Fatalf("page exposed %q", private)
		}
	}
	if got := request(s, "HEAD", member, nil); got.Code != 200 || got.Body.Len() != 0 {
		t.Fatalf("member HEAD = %d", got.Code)
	}
	if got := request(s, "GET", member, map[string]string{"If-Modified-Since": direct.ModifiedAt.UTC().Format(http.TimeFormat)}); got.Code != 304 {
		t.Fatalf("conditional member = %d", got.Code)
	}
	invalid := request(s, "GET", member, map[string]string{"Range": "bytes=40-50"})
	if invalid.Code != 416 || invalid.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("invalid range = %d, %v", invalid.Code, invalid.Header())
	}
	if after := summaryForPath(t, s, path); after != row || len(s.store.Downloads(path)) != 0 {
		t.Fatalf("browsing consumed a request: %+v", after)
	}
	part := request(s, "GET", member, map[string]string{"Accept": "text/html", "Range": "bytes=1-3"})
	if part.Code != 206 || part.Body.String() != "bcd" || part.Header().Get("Location") != "" ||
		strings.Contains(fmt.Sprint(part.Header()), row.Link.ID) {
		t.Fatalf("member range = %d, %v", part.Code, part.Header())
	}
	for _, headers := range []http.Header{part.Header(), head.Header(), get.Header()} {
		if headers.Get("Cache-Control") != "no-store" || headers.Get("Referrer-Policy") != "no-referrer" ||
			headers.Get("X-Content-Type-Options") != "nosniff" {
			t.Fatalf("missing private headers: %v", headers)
		}
	}
	if got := request(s, "GET", direct.LinkPath, nil); got.Code != 200 || got.Body.String() != "abcdef" {
		t.Fatalf("direct request = %d", got.Code)
	}
	if got := request(s, "GET", member, nil); got.Code != 404 || len(s.store.Downloads(path)) != 2 {
		t.Fatal("member did not share the direct link's quota and history")
	}
	if empty := request(s, "GET", page, nil); empty.Code != 404 || len(s.Links(page)) != 0 {
		t.Fatal("the group page stayed open after the last file reached its download limit")
	}
}

func TestGroupClosesAtLastMemberDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s, f := newGroupLinkFixture(t, history.ShareLimits{LifetimeHours: 1}, []byte("expires"))
		page := GroupLinkPath(f.group)
		if len(s.Links(page)) != 1 {
			t.Fatal("group missing before deadline")
		}
		time.Sleep(time.Hour)
		if got := request(s, "GET", page, nil); got.Code != 404 || len(s.Links(page)) != 0 {
			t.Fatalf("expired group page = %d", got.Code)
		}
		if got := request(s, "POST", f.controlPath(), map[string]string{groupBatchHeader: "1"}); got.Code != 410 {
			t.Fatalf("batch offer to expired group = %d", got.Code)
		}
		assertNoGroupDownload(t, s, f)
	})
}

func TestGroupDownloadFollowsVerifiedMetadataRefresh(t *testing.T) {
	s := handlerServer(t)
	path, direct := addFile(t, s, "a.txt", []byte("original"))
	group := createTestGroup(t, s, "Files", s.store.Files())
	row := summaryForPath(t, s, path)
	// The source is still the same file. Verification updates its saved
	// timestamp between resolving the group member and serving the bytes.
	if err := os.Chtimes(path, direct.ModifiedAt, direct.ModifiedAt.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := request(s, "GET", groupMemberPath(group, row), nil); got.Code != 200 || got.Body.String() != "original" {
		t.Fatalf("first download after timestamp change = %d, %q", got.Code, got.Body)
	}
	if after := summaryForPath(t, s, path); after.Membership != row.Membership || after.Completed != 1 {
		t.Fatalf("metadata refresh changed assignment or lost download: %+v", after)
	}
}

func TestGroupMembershipAndRoutesFollowCurrentAssignment(t *testing.T) {
	s := handlerServer(t)
	path, direct := addFile(t, s, "a.txt", []byte("hello"))
	first := createTestGroup(t, s, "A", nil)
	second := createTestGroup(t, s, "B", nil)
	page := GroupLinkPath(first)
	if request(s, "GET", page, nil).Code != 404 || len(s.Links(page)) != 0 {
		t.Fatal("empty group granted access")
	}
	move := func(g history.Group) string {
		t.Helper()
		if err := s.store.MoveFiles(s.store.Files(), g.ID); err != nil {
			t.Fatal(err)
		}
		return groupMemberPath(g, summaryForPath(t, s, path))
	}
	old := move(first)
	if err := s.store.RenameGroup(first.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	body := request(s, "GET", page, nil).Body.String()
	if !strings.Contains(body, old) || !strings.Contains(body, "Renamed") {
		t.Fatal("rename or add did not update the original page")
	}
	for _, route := range []string{page, old} {
		if out := request(s, "POST", route, nil); out.Code != 405 || out.Header().Get("Allow") != "GET, HEAD" {
			t.Fatalf("POST %s = %d", route, out.Code)
		}
	}
	for _, route := range []string{"/g/", page + "/", old + "/", old + "/more", page + "/files/",
		page + "/files/" + direct.ID, strings.Replace(old, "/files/", "/%66iles/", 1),
		strings.Replace(old, page, GroupLinkPath(second), 1)} {
		if out := request(s, "GET", route, nil); out.Code != 404 || out.Header().Get("Location") != "" {
			t.Fatalf("invalid path %q = %d", route, out.Code)
		}
	}
	next := move(second)
	if request(s, "GET", old, nil).Code != 404 || request(s, "GET", page, nil).Code != 404 || len(s.Links(page)) != 0 ||
		!strings.Contains(request(s, "GET", GroupLinkPath(second), nil).Body.String(), next) {
		t.Fatal("moving a member did not replace its address")
	}
	fresh := move(first)
	if fresh == old || request(s, "GET", old, nil).Code != 404 || request(s, "GET", next, nil).Code != 404 {
		t.Fatal("a former membership was resurrected")
	}
	if got := request(s, "GET", fresh, map[string]string{"Accept": "text/html"}); got.Code != 200 || got.Body.String() != "hello" {
		t.Fatalf("browser member request = %d %q", got.Code, got.Body)
	}
	if err := s.store.DissolveGroup(first.ID); err != nil {
		t.Fatal(err)
	}
	if len(s.Links(page)) != 0 || request(s, "GET", page, nil).Code != 404 || request(s, "GET", fresh, nil).Code != 404 ||
		request(s, "GET", direct.LinkPath, nil).Code != 200 {
		t.Fatal("dissolve must invalidate the group URLs alone")
	}
}

func TestGroupLinkFollowsRestoredFiles(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	s := launchWithHistory(t, target)
	path, direct := addFile(t, s, "notes", []byte("test"))
	g := createTestGroup(t, s, "Notes", s.store.Files())
	page := GroupLinkPath(g)
	member := groupMemberPath(g, summaryForPath(t, s, path))
	url := s.Links(page)[0].URL
	s = restartServer(t, s, target)
	s.inFlight.Wait()
	if links := s.Links(page); len(links) != 1 || links[0].URL != url || request(s, "GET", member, nil).Code != 200 {
		t.Fatalf("active group after restart: %+v", links)
	}
	if r := s.SetGroupSharing(g.ID, false, s.store.Files()); !r[0].Changed {
		t.Fatal(r[0].Err)
	}
	checkClosed := func() {
		t.Helper()
		if len(s.Links(page)) > 0 || request(s, "GET", page, nil).Code != 404 ||
			request(s, "GET", member, nil).Code != 404 || len(s.Links(direct.LinkPath)) != 0 {
			t.Fatal("closing all files left an accessible URL")
		}
	}
	checkClosed()
	s = restartServer(t, s, target)
	checkClosed()
	if _, err := s.ShareSaved(summaryForPath(t, s, path).File); err != nil {
		t.Fatal(err)
	}
	if len(s.Links(page)) != 1 || request(s, "GET", page, nil).Code != 200 || request(s, "GET", member, nil).Code != 200 {
		t.Fatal("reopening a member did not restore the original page and member paths")
	}
}

func TestGroupPageDoesNotProbeAndHidesWaitingSources(t *testing.T) {
	s := handlerServer(t)
	path, file := addFile(t, s, "drive.txt", []byte("drive"))
	group := createTestGroup(t, s, "Drive", s.store.Files())
	page := GroupLinkPath(group)
	member := groupMemberPath(group, summaryForPath(t, s, path))
	dir := filepath.Dir(path)
	if err := os.Rename(dir, dir+".away"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(dir+".away", dir); err != nil {
			t.Error(err)
		}
	})
	if !strings.Contains(request(s, "GET", page, nil).Body.String(), member) {
		t.Fatal("browsing should use the last checked state")
	}
	s.CheckSources()
	waiting := request(s, "GET", page, nil)
	if waiting.Code != 200 || !strings.Contains(waiting.Body.String(), "暂无可下载文件") ||
		strings.Contains(waiting.Body.String(), member) || len(s.Links(page)) != 1 ||
		request(s, "GET", member, nil).Code != 503 || !summaryForPath(t, s, path).Link.Enabled || len(s.Links(file.LinkPath)) > 0 {
		t.Fatal("waiting member was visible or permanently revoked")
	}
}
