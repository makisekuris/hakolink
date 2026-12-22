package history_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"hakolink/internal/history"
)

func manualFiles(t *testing.T, store *history.Store, names ...string) []history.File {
	t.Helper()
	files := make([]history.File, 0, len(names))
	for _, name := range names {
		file := namedMoveFile(name)
		if err := store.RecordShare(file, testLink("manual-"+name)); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	return files
}

func manualRows(t *testing.T, store *history.Store, groupID string) []history.Summary {
	t.Helper()
	rows := make([]history.Summary, 0)
	for _, row := range store.Catalog().Files {
		if row.Membership.GroupID == groupID {
			rows = append(rows, row)
		}
	}
	return rows
}

func manualNames(rows []history.Summary) []string {
	names := make([]string, 0, len(rows))
	for _, row := range rows {
		names = append(names, row.File.Name)
	}
	return names
}

func requireManualNames(t *testing.T, store *history.Store, groupID string, want ...string) {
	t.Helper()
	got := manualNames(manualRows(t, store, groupID))
	if !slices.Equal(got, want) {
		t.Fatalf("manual order = %v, want %v", got, want)
	}
}

func summaryByName(t *testing.T, store *history.Store, name string) history.Summary {
	t.Helper()
	for _, row := range store.Catalog().Files {
		if row.File.Name == name {
			return row
		}
	}
	t.Fatalf("missing summary %q", name)
	return history.Summary{}
}

func TestManualOrderStartsByNameAndPersistsAcrossModeAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	manualFiles(t, store, "zeta", "alpha", "middle")
	// Reopen the document before enabling the feature. This is the legacy
	// document shape that has no manual-order fields yet.
	store = open(t, path)

	if store.Catalog().ManualOrder {
		t.Fatal("new history unexpectedly opened in manual order")
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	if !store.Catalog().ManualOrder {
		t.Fatal("manual order was not enabled")
	}
	requireManualNames(t, store, "", "alpha", "middle", "zeta")
	for _, row := range store.Catalog().Files {
		if row.Position == 0 {
			t.Fatalf("manual row has no saved position: %+v", row)
		}
	}
	// Change the saved order before leaving manual mode.
	zeta := summaryByName(t, store, "zeta")
	alpha := summaryByName(t, store, "alpha")
	undo, err := store.ReorderFilesWithUndo([]history.Summary{zeta}, history.Group{}, history.Insertion{Neighbor: alpha})
	if err != nil || undo == nil {
		t.Fatalf("initial reorder = %v, %v", err, undo)
	}
	requireManualNames(t, store, "", "zeta", "alpha", "middle")

	// A restart while manual mode is enabled restores the changed sequence.
	store = open(t, path)
	if !store.Catalog().ManualOrder {
		t.Fatal("manual mode was lost on restart")
	}
	requireManualNames(t, store, "", "zeta", "alpha", "middle")

	if err := store.SetManualOrder(false); err != nil {
		t.Fatal(err)
	}
	if store.Catalog().ManualOrder {
		t.Fatal("manual order stayed enabled after switching to names")
	}
	// Name mode deliberately ignores the saved sequence. Moving an existing
	// file and adding a name that sorts first must not destroy it.
	newFile := namedMoveFile("aardvark")
	if err := store.RecordShare(newFile, testLink("manual-aardvark")); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, "", "aardvark", "alpha", "middle", "zeta")
	group, err := store.CreateGroup("Project", []history.Summary{summaryByName(t, store, "middle")})
	if err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, group.ID, "middle")
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	// Existing positions survive the mode switch. The new ungrouped file is
	// appended to that section even though its name would sort first.
	requireManualNames(t, store, group.ID, "middle")
	requireManualNames(t, store, "", "zeta", "alpha", "aardvark")

	store = open(t, path)
	if !store.Catalog().ManualOrder {
		t.Fatal("manual mode was not persisted after returning to it")
	}
	requireManualNames(t, store, group.ID, "middle")
	requireManualNames(t, store, "", "zeta", "alpha", "aardvark")
	if err := store.SetManualOrder(false); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, "", "aardvark", "alpha", "zeta")
	store = open(t, path)
	if store.Catalog().ManualOrder {
		t.Fatal("manual mode was not persisted as disabled")
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, group.ID, "middle")
	requireManualNames(t, store, "", "zeta", "alpha", "aardvark")
}

func TestManualOrderUndoCannotReuseAnOccupiedPosition(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	manualFiles(t, store, "a", "b")
	target, err := store.CreateGroup("Target", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	undo, err := store.MoveFilesWithUndo([]history.Summary{summaryByName(t, store, "b")}, target)
	if err != nil || undo == nil {
		t.Fatalf("move = %v, %v", undo, err)
	}
	// The newly published file now occupies b's old slot. Undo must not
	// write a duplicate position into the catalog.
	manualFiles(t, store, "c")
	if err := store.UndoMove(undo); err == nil {
		t.Fatal("stale undo accepted after a new publication reused its position")
	}
	reopened := open(t, path)
	requireManualNames(t, reopened, "", "a", "c")
	requireManualNames(t, reopened, target.ID, "b")
}

func TestManualOrderDistinguishesEqualNamesAndReplacements(t *testing.T) {
	store := open(t, "")
	a, b := namedMoveFile("notes.txt"), namedMoveFile("notes.txt")
	a.Path = filepath.Join(filepath.Dir(a.Path), "a", a.Name)
	b.Path = filepath.Join(filepath.Dir(b.Path), "b", b.Name)
	if err := store.RecordShare(b, testLink("second")); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordShare(a, testLink("first")); err != nil {
		t.Fatal(err)
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	rows := store.Catalog().Files
	if rows[0].File != a || rows[1].File != b {
		t.Fatal("equal names should start in path order")
	}
	if _, err := store.ReorderFilesWithUndo(rows[1:], history.Group{}, history.Insertion{Neighbor: rows[0]}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordShare(b, testLink("second")); err != nil {
		t.Fatal(err)
	}
	if store.Catalog().Files[0].File != b {
		t.Fatal("a verified republication lost its position")
	}
	b.Identity = "new source"
	if err := store.RecordShare(b, testLink("replacement")); err != nil {
		t.Fatal(err)
	}
	if store.Catalog().Files[1].File != b {
		t.Fatal("a different source at the same path inherited the previous position")
	}
}

func TestManualOrderReordersInSectionWithoutChangingAccessAndUndoRestores(t *testing.T) {
	store := open(t, "")
	files := manualFiles(t, store, "alpha", "bravo", "charlie")
	group, err := store.CreateGroup("Project", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, group.ID, "alpha", "bravo", "charlie")

	before := summaryByName(t, store, "bravo")
	charlie := summaryByName(t, store, "charlie")
	undo, err := store.ReorderFilesWithUndo([]history.Summary{before}, group, history.Insertion{
		Neighbor: charlie,
		After:    true,
	})
	if err != nil || undo == nil {
		t.Fatalf("reorder = %v, %v", err, undo)
	}
	requireManualNames(t, store, group.ID, "alpha", "charlie", "bravo")
	after, _ := store.Lookup(files[1].Path)
	if after.Link != before.Link || after.Membership != before.Membership {
		t.Fatalf("reorder changed access state: before=%+v after=%+v", before, after)
	}
	if _, ok := store.OpenGroupMember(group.LinkKey, before.Membership.EntryKey); !ok {
		t.Fatal("reorder invalidated the existing group member URL")
	}
	if changes := undo.Changes(); len(changes) != 0 {
		t.Fatalf("pure reorder recorded membership changes: %+v", changes)
	}
	if err := store.UndoMove(undo); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, group.ID, "alpha", "bravo", "charlie")
	restored, _ := store.Lookup(files[1].Path)
	if restored.Link != before.Link || restored.Membership != before.Membership {
		t.Fatalf("undo changed access state: %+v", restored)
	}
}

func TestManualOrderSelectionKeepsDisplayOrderAndNoOpDoesNotSave(t *testing.T) {
	store := open(t, "")
	manualFiles(t, store, "alpha", "bravo", "charlie", "delta")
	group, err := store.CreateGroup("Project", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	rows := make(map[string]history.Summary)
	for _, row := range manualRows(t, store, group.ID) {
		rows[row.File.Name] = row
	}
	// The caller supplies the selection in reverse order. The saved display
	// sequence remains the order in which the selected cards appeared.
	undo, err := store.ReorderFilesWithUndo([]history.Summary{rows["charlie"], rows["bravo"]}, group, history.Insertion{
		Neighbor: rows["alpha"],
	})
	if err != nil || undo == nil {
		t.Fatalf("multi-file reorder = %v, %v", err, undo)
	}
	requireManualNames(t, store, group.ID, "bravo", "charlie", "alpha", "delta")
	if err := store.UndoMove(undo); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, group.ID, "alpha", "bravo", "charlie", "delta")

	beforeRevision := store.Revision()
	current := summaryByName(t, store, "bravo")
	alpha := summaryByName(t, store, "alpha")
	undo, err = store.ReorderFilesWithUndo([]history.Summary{current}, group, history.Insertion{
		Neighbor: alpha,
		After:    true,
	})
	if err != nil || undo != nil {
		t.Fatalf("equivalent insertion = %v, %v", err, undo)
	}
	if store.Revision() != beforeRevision {
		t.Fatalf("no-op insertion changed revision from %d to %d", beforeRevision, store.Revision())
	}
}

func TestManualOrderCrossGroupMoveAppendsAndUndoRestoresPositions(t *testing.T) {
	store := open(t, "")
	manualFiles(t, store, "alpha", "bravo", "charlie", "delta")
	all := store.Files()
	a, err := store.CreateGroup("A", all[:2])
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.CreateGroup("B", []history.Summary{all[2]})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, a.ID, "alpha", "bravo")
	requireManualNames(t, store, b.ID, "charlie")

	alpha := summaryByName(t, store, "alpha")
	bravo := summaryByName(t, store, "bravo")
	beforeKeys := map[string]string{"alpha": alpha.Membership.EntryKey, "bravo": bravo.Membership.EntryKey}
	undo, err := store.MoveFilesWithUndo([]history.Summary{bravo, alpha}, b)
	if err != nil || undo == nil {
		t.Fatalf("cross-group move = %v, %v", err, undo)
	}
	requireManualNames(t, store, a.ID)
	requireManualNames(t, store, b.ID, "charlie", "alpha", "bravo")
	for _, name := range []string{"alpha", "bravo"} {
		row := summaryByName(t, store, name)
		if row.Membership.GroupID != b.ID || row.Membership.EntryKey == beforeKeys[name] {
			t.Fatalf("moved %q membership = %+v", name, row.Membership)
		}
	}
	if err := store.UndoMove(undo); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, a.ID, "alpha", "bravo")
	requireManualNames(t, store, b.ID, "charlie")
}

func TestManualOrderRejectsStaleSelectionAndNeighbor(t *testing.T) {
	store := open(t, "")
	manualFiles(t, store, "alpha", "bravo", "charlie")
	group, err := store.CreateGroup("Project", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	alpha := summaryByName(t, store, "alpha")
	bravo := summaryByName(t, store, "bravo")
	charlie := summaryByName(t, store, "charlie")
	other, err := store.CreateGroup("Other", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MoveFiles([]history.Summary{bravo}, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReorderFilesWithUndo([]history.Summary{alpha}, group, history.Insertion{Neighbor: bravo}); err == nil {
		t.Fatal("stale neighbor was accepted")
	}

	current := summaryByName(t, store, "alpha")
	if err := store.Revoke(current.File, current.Link.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.ReorderFilesWithUndo([]history.Summary{alpha}, group, history.Insertion{Neighbor: charlie, After: true}); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("stale selection error = %v", err)
	}
}

func blockOrderSave(t *testing.T, path string) func() {
	t.Helper()
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return func() {
		t.Helper()
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(path+".saved", path); err != nil {
			t.Fatal(err)
		}
	}
}

func TestManualOrderSaveFailureLeavesOrderUnchanged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	manualFiles(t, store, "alpha", "bravo", "charlie")
	group, err := store.CreateGroup("Project", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	alpha := summaryByName(t, store, "alpha")
	charlie := summaryByName(t, store, "charlie")
	restore := blockOrderSave(t, path)
	if undo, err := store.ReorderFilesWithUndo([]history.Summary{alpha}, group, history.Insertion{Neighbor: charlie, After: true}); err == nil || undo != nil {
		t.Fatalf("failed reorder = %v, %v", err, undo)
	}
	requireManualNames(t, store, group.ID, "alpha", "bravo", "charlie")
	restore()
}

func TestManualOrderEnableSaveFailureRollsBackModeAndPositions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	manualFiles(t, store, "alpha", "bravo")
	restore := blockOrderSave(t, path)
	if err := store.SetManualOrder(true); err == nil {
		t.Fatal("manual mode unexpectedly enabled with an unwritable history")
	}
	if store.Catalog().ManualOrder {
		t.Fatal("failed mode switch changed the in-memory mode")
	}
	for _, row := range store.Catalog().Files {
		if row.Position != 0 {
			t.Fatalf("failed mode switch left a position behind: %+v", row)
		}
	}
	restore()
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, "", "alpha", "bravo")
}

func TestManualOrderUndoSaveFailureCanRetry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	manualFiles(t, store, "alpha", "bravo", "charlie")
	group, err := store.CreateGroup("Project", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	alpha := summaryByName(t, store, "alpha")
	charlie := summaryByName(t, store, "charlie")
	undo, err := store.ReorderFilesWithUndo([]history.Summary{alpha}, group, history.Insertion{Neighbor: charlie, After: true})
	if err != nil || undo == nil {
		t.Fatalf("reorder = %v, %v", err, undo)
	}
	requireManualNames(t, store, group.ID, "bravo", "charlie", "alpha")

	restore := blockOrderSave(t, path)
	if err := store.UndoMove(undo); err == nil {
		t.Fatal("undo unexpectedly succeeded with an unwritable history")
	}
	requireManualNames(t, store, group.ID, "bravo", "charlie", "alpha")
	restore()
	if err := store.UndoMove(undo); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, group.ID, "alpha", "bravo", "charlie")
}

func TestManualOrderImportAppendsNewMemberAndRemountKeepsPosition(t *testing.T) {
	store := open(t, "")
	manualFiles(t, store, "alpha", "bravo")
	group, err := store.CreateGroup("Project", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	// This name would sort before the existing members in name mode. Manual
	// mode still appends it after the current section.
	newFile := namedMoveFile("aardvark")
	if _, err := store.ImportGroup(group, []history.Publication{{File: newFile, Link: testLink("manual-aardvark")}}, nil); err != nil {
		t.Fatal(err)
	}
	requireManualNames(t, store, group.ID, "alpha", "bravo", "aardvark")
	aardvark := summaryByName(t, store, "aardvark")
	position := aardvark.Position
	remounted := newFile
	remounted.Path = filepath.Join(filepath.Dir(newFile.Path), "remounted", newFile.Name)
	remounted.Name = filepath.Base(remounted.Path)
	if err := store.RefreshSource(newFile.Path, remounted); err != nil {
		t.Fatal(err)
	}
	got, ok := store.Lookup(remounted.Path)
	if !ok || got.Position != position {
		t.Fatalf("remount lost position: %+v, want %d", got, position)
	}
}
