package share

import (
	"net/http"
	"slices"
	"testing"

	"hakolink/internal/history"
)

func TestRemoveFilesAcrossGroupsKeepsGroupsAndRemainingLinks(t *testing.T) {
	s := handlerServer(t)
	selectedAPath, selectedA := addFile(t, s, "selected-a.txt", []byte("selected a"))
	keptAPath, keptA := addFile(t, s, "kept-a.txt", []byte("kept a"))
	selectedBPath, selectedB := addFile(t, s, "selected-b.txt", []byte("selected b"))
	selectedUngroupedPath, selectedUngrouped := addFile(t, s, "selected-ungrouped.txt", []byte("selected ungrouped"))
	selectedOffPath, selectedOff := addFile(t, s, "selected-off.txt", []byte("selected off"))
	keptUngroupedPath, keptUngrouped := addFile(t, s, "kept-ungrouped.txt", []byte("kept ungrouped"))
	if err := s.Revoke(selectedOff.ID); err != nil {
		t.Fatal(err)
	}

	groupA := createTestGroup(t, s, "A", []history.Summary{
		summaryForPath(t, s, selectedAPath), summaryForPath(t, s, keptAPath),
	})
	groupB := createTestGroup(t, s, "B", []history.Summary{summaryForPath(t, s, selectedBPath)})
	selected := []history.Summary{
		summaryForPath(t, s, selectedAPath),
		summaryForPath(t, s, selectedBPath),
		summaryForPath(t, s, selectedUngroupedPath),
		summaryForPath(t, s, selectedOffPath),
	}
	beforeGroups := s.store.Catalog().Groups

	if err := s.RemoveFiles(selected); err != nil {
		t.Fatal(err)
	}
	if groups := s.store.Catalog().Groups; !slices.Equal(groups, beforeGroups) {
		t.Fatalf("removing selected files changed groups: before=%+v after=%+v", beforeGroups, groups)
	}
	for _, path := range []string{selectedAPath, selectedBPath, selectedUngroupedPath, selectedOffPath} {
		if _, ok := s.store.Lookup(path); ok {
			t.Fatalf("removed file %q remains in history", path)
		}
	}
	for _, file := range []Share{selectedA, selectedB, selectedUngrouped, selectedOff} {
		if len(s.Links(file.LinkPath)) != 0 || request(s, http.MethodGet, file.LinkPath, nil).Code != http.StatusNotFound {
			t.Fatalf("removed link remains usable: %s", file.LinkPath)
		}
	}

	keptAPathInGroup := groupMemberPath(groupA, summaryForPath(t, s, keptAPath))
	if got := request(s, http.MethodGet, GroupLinkPath(groupA), nil); got.Code != http.StatusOK {
		t.Fatalf("group with a remaining member returned %d", got.Code)
	}
	if got := request(s, http.MethodGet, keptAPathInGroup, nil); got.Code != http.StatusOK || got.Body.String() != "kept a" {
		t.Fatalf("remaining group member = %d %q", got.Code, got.Body)
	}
	if got := request(s, http.MethodGet, GroupLinkPath(groupB), nil); got.Code != http.StatusNotFound {
		t.Fatalf("empty group after removal returned %d", got.Code)
	}
	for _, file := range []struct {
		path string
		link Share
		body string
	}{
		{keptAPath, keptA, "kept a"},
		{keptUngroupedPath, keptUngrouped, "kept ungrouped"},
	} {
		if got := request(s, http.MethodGet, file.link.LinkPath, nil); got.Code != http.StatusOK || got.Body.String() != file.body {
			t.Fatalf("remaining direct link %q = %d %q", file.path, got.Code, got.Body)
		}
	}
}

func TestRemoveFilesFailureLeavesAllSelectedLinks(t *testing.T) {
	s := handlerServer(t)
	firstPath, first := addFile(t, s, "first.txt", []byte("first"))
	secondPath, second := addFile(t, s, "second.txt", []byte("second"))
	group := createTestGroup(t, s, "Project", []history.Summary{summaryForPath(t, s, firstPath)})
	selection := []history.Summary{summaryForPath(t, s, firstPath), summaryForPath(t, s, secondPath)}
	before := s.store.Catalog()
	selection[1].File.SharedAt = selection[1].File.SharedAt.Add(1)

	if err := s.RemoveFiles(selection); err == nil {
		t.Fatal("stale selection was removed")
	}
	after := s.store.Catalog()
	if !slices.Equal(after.Groups, before.Groups) || !slices.Equal(after.Files, before.Files) {
		t.Fatalf("failed removal changed history: before=%+v after=%+v", before, after)
	}
	for _, file := range []struct {
		link Share
		body string
	}{
		{first, "first"}, {second, "second"},
	} {
		if got := request(s, http.MethodGet, file.link.LinkPath, nil); got.Code != http.StatusOK || got.Body.String() != file.body {
			t.Fatalf("link after failed removal %s = %d %q", file.link.LinkPath, got.Code, got.Body)
		}
	}
	if got := request(s, http.MethodGet, GroupLinkPath(group), nil); got.Code != http.StatusOK {
		t.Fatalf("group after failed removal = %d", got.Code)
	}
}
