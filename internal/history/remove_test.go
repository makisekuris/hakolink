package history_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"hakolink/internal/history"
)

func addTestShares(t *testing.T, store *history.Store, names ...string) {
	t.Helper()
	for _, name := range names {
		file := testFile()
		file.Name, file.Path = name, filepath.Join(filepath.Dir(file.Path), name)
		if err := store.RecordShare(file, testLink(name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRemoveFilesKeepsGroupsAndUnselectedDownloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	addTestShares(t, store, "a", "b", "c", "d")
	for _, row := range store.Files() {
		record(t, store, row.File, connection(1, 0, 100, history.Completed))
	}
	if _, err := store.CreateGroup("A", store.Files()[:1]); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateGroup("B", store.Files()[1:3]); err != nil {
		t.Fatal(err)
	}
	before := store.Catalog()
	a, b, keep, loose := before.Files[0], before.Files[1], before.Files[2], before.Files[3]
	revision := store.Revision()
	if err := store.RemoveFiles([]history.Summary{a, b, loose}); err != nil {
		t.Fatal(err)
	}
	if store.Revision() != revision+1 {
		t.Fatal("selection must be removed in one save")
	}
	store = open(t, path)
	got := store.Catalog()
	if !slices.Equal(got.Groups, before.Groups) || len(got.Files) != 1 || got.Files[0] != keep ||
		len(store.Downloads(keep.File.Path)) != 1 {
		t.Fatalf("unexpected catalog after restart: %+v", got)
	}
}

func TestRemoveFilesRejectsStaleSelectionAndRollsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	addTestShares(t, store, "a", "b")
	old := store.Files()
	if _, err := store.CreateGroup("Moved", old[1:]); err != nil {
		t.Fatal(err)
	}
	before := store.Files()
	for _, invalid := range [][]history.Summary{nil, old, {before[0], before[0]}} {
		if err := store.RemoveFiles(invalid); err == nil || !slices.Equal(store.Files(), before) {
			t.Fatalf("invalid selection changed history or was accepted: %v", err)
		}
	}
	attempt := connection(1, 0, 100, history.Completed)
	id, err := store.Begin(before[0].File, startOf(attempt))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveFiles(before); err == nil || !slices.Equal(store.Files(), before) {
		t.Fatalf("expected a failed save with all shares intact: %v", err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, before[0].File, attempt); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveFiles(before); err != nil || len(store.Files()) != 0 {
		t.Fatalf("retry after a completed download failed: %v", err)
	}
}
