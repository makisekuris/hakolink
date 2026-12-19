package share

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hakolink/internal/history"
)

func makeFolderSource(t *testing.T, root, relative string) string {
	t.Helper()
	path := filepath.Join(root, relative)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(relative), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func selectedFolderFiles(t *testing.T, s *Server, root string) []FolderItem {
	t.Helper()
	scan, err := ScanFolder(t.Context(), root, FolderOptions{Recursive: true})
	if err != nil || len(scan.Issues) > 0 {
		t.Fatalf("scan: %v %+v", err, scan.Issues)
	}
	items := make([]FolderItem, len(scan.Files))
	for i, file := range scan.Files {
		items[i].FolderFile = file
		if old, ok := s.store.Lookup(file.Path); ok {
			items[i].Saved = &old
		}
	}
	return items
}

func TestFolderImportFlatOriginalsAndOneSave(t *testing.T) {
	s := handlerServer(t)
	root := t.TempDir()
	one := makeFolderSource(t, root, "A/report.txt")
	two := makeFolderSource(t, root, "B/report.txt")
	makeFolderSource(t, root, "empty")
	items := selectedFolderFiles(t, s, root)
	makeFolderSource(t, root, "late.txt")
	limits := history.ShareLimits{MaxRequests: 1, LifetimeHours: 4}
	before := s.store.Revision()
	result, err := s.ImportFolder(t.Context(), history.Group{Name: "Reports"}, items, limits, func(n int) {
		if len(s.Snapshot()) != 0 || len(s.store.Files()) != 0 {
			t.Fatalf("published while preparing file %d", n)
		}
	})
	if err != nil || result.Imported != 3 || result.Group.Link.Enabled || s.store.Revision() != before+1 {
		t.Fatalf("group creation: %+v, %v", result, err)
	}
	group, err := s.SetGroupLink(result.Group.ID, true)
	if err != nil {
		t.Fatal(err)
	}
	page := request(s, "GET", GroupLinkPath(group), nil).Body.String()
	if strings.Count(page, "report.txt") != 2 || strings.Contains(page, root) || strings.Contains(page, "late.txt") ||
		strings.Contains(page, "A/report.txt") || strings.Contains(page, "B/report.txt") {
		t.Fatalf("unexpected member list, %d bytes", len(page))
	}
	for _, path := range []string{one, two} {
		row := summaryForPath(t, s, path)
		if row.File.Limits != limits || row.Membership.GroupID != group.ID || row.File.Name != "report.txt" {
			t.Fatalf("metadata: %+v", row)
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			t.Fatal(err)
		}
		resp := request(s, "GET", groupMemberPath(group, row), nil)
		if resp.Code != 200 || resp.Body.String() != filepath.ToSlash(rel) {
			t.Fatalf("original: %d %q", resp.Code, resp.Body)
		}
		if request(s, "GET", downloadPrefix+row.Link.ID, nil).Code != 404 {
			t.Fatal("direct link gained a separate allowance")
		}
	}
}

func TestFolderImportKeepsAssignedLinksAndAcceptsOnlyConfirmedMoves(t *testing.T) {
	s := handlerServer(t)
	root := t.TempDir()
	active := makeFolderSource(t, root, "active")
	closed := makeFolderSource(t, root, "closed")
	activeLink, err := s.ShareWithLimits(active, history.ShareLimits{MaxRequests: 3})
	if err != nil {
		t.Fatal(err)
	}
	closedLink, err := s.Share(closed)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Revoke(closedLink.ID); err != nil {
		t.Fatal(err)
	}
	from := openTestGroup(t, s, "From", []history.Summary{summaryForPath(t, s, active)})
	to := openTestGroup(t, s, "To", nil)
	previous := groupMemberPath(from, summaryForPath(t, s, active))
	items := selectedFolderFiles(t, s, root)
	if request(s, "GET", activeLink.LinkPath, nil).Code != 200 {
		t.Fatal("existing download failed")
	}
	before := s.store.Files()
	result, err := s.ImportFolder(t.Context(), to, items, history.ShareLimits{MaxRequests: 1}, nil)
	if err != nil || result.Imported != 2 {
		t.Fatalf("move: %+v, %v", result, err)
	}
	for _, want := range before {
		got := summaryForPath(t, s, want.File.Path)
		if got.Membership.GroupID != to.ID {
			t.Fatalf("wrong membership: %+v", got)
		}
		want.Membership = got.Membership
		if got != want {
			t.Fatalf("move changed a file: %+v, want %+v", got, want)
		}
	}
	if request(s, "GET", previous, nil).Code != 404 || request(s, "GET", closedLink.LinkPath, nil).Code != 404 {
		t.Fatal("a stale or closed link is available")
	}
	page := request(s, "GET", GroupLinkPath(to), nil).Body.String()
	if !strings.Contains(page, ">active<") || strings.Contains(page, ">closed<") {
		t.Fatal("active group did not reflect only downloadable files")
	}
	beforeRevision := s.store.Revision()
	again, err := s.ImportFolder(t.Context(), to, selectedFolderFiles(t, s, root), history.ShareLimits{}, nil)
	if err != nil || again.Imported != 0 || s.store.Revision() != beforeRevision {
		t.Fatalf("repeated import changed the catalog: %+v %v", again, err)
	}
}

func TestFolderImportSkipsChangedAndMissingSources(t *testing.T) {
	s := handlerServer(t)
	root := t.TempDir()
	makeFolderSource(t, root, "ok")
	missing := makeFolderSource(t, root, "gone")
	changed := makeFolderSource(t, root, "changed")
	if _, err := s.Share(changed); err != nil {
		t.Fatal(err)
	}
	before := summaryForPath(t, s, changed)
	items := selectedFolderFiles(t, s, root)
	if err := os.Remove(missing); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(changed, []byte("different bytes"), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := s.ImportFolder(t.Context(), history.Group{Name: "Only valid files"}, items, history.ShareLimits{}, nil)
	if err != nil || got.Imported != 1 || len(got.Issues) != 2 || summaryForPath(t, s, changed) != before {
		t.Fatalf("partial import: %+v %v", got, err)
	}
}

func TestFolderImportCancellationAndTargetChangeCannotPublish(t *testing.T) {
	s := handlerServer(t)
	root := t.TempDir()
	makeFolderSource(t, root, "one")
	makeFolderSource(t, root, "two")
	items := selectedFolderFiles(t, s, root)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	_, err := s.ImportFolder(ctx, history.Group{Name: "Cancelled"}, items, history.ShareLimits{}, func(n int) {
		if n == len(items) {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) || len(s.store.Catalog().Groups) != 0 || len(s.Snapshot()) != 0 {
		t.Fatalf("cancelled import: %v", err)
	}
	g, err := s.store.CreateGroup("Closed", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.ImportFolder(t.Context(), g, items, history.ShareLimits{}, func(n int) {
		if n == 1 {
			if _, err := s.SetGroupLink(g.ID, true); err != nil {
				t.Fatal(err)
			}
		}
	})
	if err == nil || len(s.store.Files()) != 0 || len(s.Snapshot()) != 0 {
		t.Fatal("a group opened after confirmation received files")
	}
}
