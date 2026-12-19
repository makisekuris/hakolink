package history_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"hakolink/internal/history"
)

func TestImportGroupAddsFreshAndMovesExistingInOneOperation(t *testing.T) {
	store := open(t, "")
	existing := testFile()
	existing.Limits.MaxRequests = 1
	if err := store.RecordShare(existing, testLink("import-existing")); err != nil {
		t.Fatal(err)
	}
	start := connection(1, 0, 0, history.Interrupted)
	reservation, err := store.Begin(existing, startOf(start))
	if err != nil {
		t.Fatal(err)
	}
	existingSnapshot, _ := store.Lookup(existing.Path)

	fresh := testFile()
	fresh.Path = filepath.Join(filepath.Dir(fresh.Path), "imported.bin")
	fresh.Name = filepath.Base(fresh.Path)
	publication := history.Publication{File: fresh, Link: testLink("import-fresh")}
	group, err := store.ImportGroup(history.Group{Name: "Imported"}, []history.Publication{publication}, []history.Summary{existingSnapshot})
	if err != nil {
		t.Fatal(err)
	}
	if group.ID == "" || group.Name != "Imported" || group.Link != (history.GroupLink{}) {
		t.Fatalf("imported group = %+v", group)
	}

	current, ok := store.Lookup(existing.Path)
	if !ok || current.Membership.GroupID != group.ID || current.Membership.EntryKey == "" ||
		current.UsedRequests != existingSnapshot.UsedRequests || current.Link != existingSnapshot.Link {
		t.Fatalf("existing import = %+v, before %+v", current, existingSnapshot)
	}
	newCurrent, ok := store.Lookup(fresh.Path)
	if !ok || newCurrent.Membership.GroupID != group.ID || newCurrent.Membership.EntryKey == "" ||
		newCurrent.Link != publication.Link || newCurrent.HasRequests {
		t.Fatalf("fresh import = %+v, %v", newCurrent, ok)
	}

	if err := store.Finish(reservation, existing, start); err != nil {
		t.Fatal(err)
	}
	refunded, _ := store.Lookup(existing.Path)
	if refunded.UsedRequests != 0 || !refunded.Link.Enabled || refunded.Membership.GroupID != group.ID {
		t.Fatalf("single-use refund after import = %+v", refunded)
	}
}

func TestImportGroupRequiresCurrentTargetAndSwitch(t *testing.T) {
	store := open(t, "")
	file := testFile()
	link := testLink("import-stale")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	group, err := store.CreateGroup("Target", nil)
	if err != nil {
		t.Fatal(err)
	}

	if err := store.Revoke(file, link.ID); err != nil {
		t.Fatal(err)
	}
	closed, _ := store.Lookup(file.Path)
	if _, err := store.ImportGroup(group, nil, []history.Summary{row}); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("stale switch import = %v", err)
	}
	if got, _ := store.Lookup(file.Path); got.Membership != (history.Membership{}) {
		t.Fatalf("stale import changed membership = %+v", got.Membership)
	}

	if _, err := store.ImportGroup(group, nil, []history.Summary{closed}); err != nil {
		t.Fatal(err)
	}
	current, _ := store.Lookup(file.Path)
	if current.Membership.GroupID != group.ID || current.Link.Enabled {
		t.Fatalf("closed import = %+v", current)
	}

	staleTarget := group
	staleTarget.Link.Enabled = true
	if _, err := store.ImportGroup(staleTarget, nil, []history.Summary{current}); err == nil {
		t.Fatal("stale target was accepted")
	}
}

func TestImportGroupRejectsDuplicatesAndRollsBackSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	if err := store.RecordShare(file, testLink("import-duplicate")); err != nil {
		t.Fatal(err)
	}
	before := store.Catalog()

	duplicate := history.Publication{File: file, Link: testLink("import-new")}
	if _, err := store.ImportGroup(history.Group{Name: "Duplicate"}, []history.Publication{duplicate}, nil); err == nil {
		t.Fatal("duplicate path was accepted")
	}
	if got := store.Catalog(); len(got.Groups) != len(before.Groups) || len(got.Files) != len(before.Files) || got.Files[0] != before.Files[0] {
		t.Fatalf("duplicate import changed catalog = %+v", got)
	}

	if err := os.Rename(path, path+".backup"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	other := testFile()
	other.Path = filepath.Join(filepath.Dir(other.Path), "other.bin")
	other.Name = filepath.Base(other.Path)
	if _, err := store.ImportGroup(history.Group{Name: "Broken"}, []history.Publication{{File: other, Link: testLink("import-broken")}}, []history.Summary{before.Files[0]}); err == nil {
		t.Fatal("failed import unexpectedly succeeded")
	}
	got := store.Catalog()
	if len(got.Groups) != len(before.Groups) || len(got.Files) != len(before.Files) || got.Files[0] != before.Files[0] {
		t.Fatalf("failed import changed catalog = %+v", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".backup", path); err != nil {
		t.Fatal(err)
	}
}

func TestDataDirectory(t *testing.T) {
	if got := open(t, "").DataDirectory(); got != "" {
		t.Fatalf("in-memory data directory = %q", got)
	}
	path := filepath.Join(t.TempDir(), "nested", "history.json")
	if got := open(t, path).DataDirectory(); got != filepath.Dir(path) {
		t.Fatalf("data directory = %q, want %q", got, filepath.Dir(path))
	}
}
