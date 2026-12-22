package history_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"hakolink/internal/history"
)

func namedMoveFile(name string) history.File {
	file := testFile()
	file.Name = name
	file.Path = filepath.Join(filepath.Dir(file.Path), name)
	return file
}

func TestMoveFilesWithUndoRestoresMultiOriginWithFreshKeys(t *testing.T) {
	store := open(t, "")
	files := []history.File{namedMoveFile("first"), namedMoveFile("second"), namedMoveFile("third")}
	for _, file := range files {
		if err := store.RecordShare(file, testLink("move-"+file.Name)); err != nil {
			t.Fatal(err)
		}
	}
	rows := store.Files()
	firstGroup, err := store.CreateGroup("First", rows[:1])
	if err != nil {
		t.Fatal(err)
	}
	secondGroup, err := store.CreateGroup("Second", rows[1:2])
	if err != nil {
		t.Fatal(err)
	}
	target, err := store.CreateGroup("Target", nil)
	if err != nil {
		t.Fatal(err)
	}
	first, _ := store.Lookup(files[0].Path)
	second, _ := store.Lookup(files[1].Path)
	third, _ := store.Lookup(files[2].Path)
	oldFirstKey, oldSecondKey := first.Membership.EntryKey, second.Membership.EntryKey

	undo, err := store.MoveFilesWithUndo([]history.Summary{first, second, third}, target)
	if err != nil {
		t.Fatal(err)
	}
	changes := undo.Changes()
	if len(changes) != 3 || changes[0].PreviousGroupID != firstGroup.ID ||
		changes[1].PreviousGroupID != secondGroup.ID || changes[2].PreviousGroupID != "" {
		t.Fatalf("move changes = %+v", changes)
	}
	for _, change := range changes {
		if change.Current.Membership.GroupID != target.ID || change.Current.Membership.EntryKey == "" {
			t.Fatalf("move current = %+v", change.Current)
		}
	}
	if changes[0].Current.Membership.EntryKey == oldFirstKey || changes[1].Current.Membership.EntryKey == oldSecondKey {
		t.Fatalf("move reused entry key: %+v", changes)
	}

	// A caller may update its own copy of the results.
	changes[0].Current.Membership.EntryKey = "mutated"
	if undo.Changes()[0].Current.Membership.EntryKey == "mutated" {
		t.Fatal("Changes exposed the undo token")
	}
	if _, ok := store.OpenGroupMember(firstGroup.LinkKey, oldFirstKey); ok {
		t.Fatal("old source URL remained valid after move")
	}

	if err := store.UndoMove(undo); err != nil {
		t.Fatal(err)
	}
	gotFirst, _ := store.Lookup(files[0].Path)
	gotSecond, _ := store.Lookup(files[1].Path)
	gotThird, _ := store.Lookup(files[2].Path)
	if gotFirst.Membership.GroupID != firstGroup.ID || gotSecond.Membership.GroupID != secondGroup.ID || gotThird.Membership != (history.Membership{}) {
		t.Fatalf("restored memberships = %+v, %+v, %+v", gotFirst.Membership, gotSecond.Membership, gotThird.Membership)
	}
	if gotFirst.Membership.EntryKey == oldFirstKey || gotSecond.Membership.EntryKey == oldSecondKey {
		t.Fatalf("undo reused old entry key = %+v, %+v", gotFirst.Membership, gotSecond.Membership)
	}
	if _, ok := store.OpenGroupMember(firstGroup.LinkKey, oldFirstKey); ok {
		t.Fatal("old source URL revived after undo")
	}
	if _, ok := store.OpenGroupMember(firstGroup.LinkKey, gotFirst.Membership.EntryKey); !ok {
		t.Fatal("fresh source URL did not resolve after undo")
	}
	if err := store.UndoMove(undo); err == nil {
		t.Fatal("undo token was reusable")
	}
}

func TestMoveFilesWithUndoNoOpAndTargetSnapshotValidation(t *testing.T) {
	store := open(t, "")
	file := namedMoveFile("no-op")
	if err := store.RecordShare(file, testLink("move-no-op")); err != nil {
		t.Fatal(err)
	}
	group, err := store.CreateGroup("No-op target", []history.Summary{store.Files()[0]})
	if err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	revision := store.Revision()
	if undo, err := store.MoveFilesWithUndo([]history.Summary{row}, group); err != nil || undo != nil {
		t.Fatalf("same-target move = %v, %v", err, undo)
	}
	if store.Revision() != revision {
		t.Fatal("same-target move wrote history")
	}
	staleTarget := group
	staleTarget.Name = "renamed"
	if _, err := store.MoveFilesWithUndo([]history.Summary{row}, staleTarget); err == nil {
		t.Fatal("stale target snapshot was accepted")
	}
	if _, err := store.MoveFilesWithUndo([]history.Summary{row, row}, history.Group{}); err == nil {
		t.Fatal("duplicate paths were accepted")
	}

	// A closed snapshot is valid when its enabled bit still matches the store;
	// changing that bit behind the drag must be rejected.
	if err := store.Revoke(file, row.Link.ID); err != nil {
		t.Fatal(err)
	}
	closed, _ := store.Lookup(file.Path)
	if _, err := store.MoveFilesWithUndo([]history.Summary{row}, history.Group{}); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("stale enabled bit = %v", err)
	}
	undo, err := store.MoveFilesWithUndo([]history.Summary{closed}, history.Group{})
	if err != nil || undo == nil {
		t.Fatalf("closed file move = %v, %v", err, undo)
	}
}

func TestMoveFilesWithUndoPreservesDownloadsAndDisabledState(t *testing.T) {
	store := open(t, "")
	file := namedMoveFile("in-flight")
	file.Limits.MaxRequests = 1
	link := testLink("move-in-flight")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	group, err := store.CreateGroup("In flight", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := connection(1, 0, 0, history.Interrupted)
	id, err := store.Begin(file, startOf(start))
	if err != nil {
		t.Fatal(err)
	}
	before, _ := store.Lookup(file.Path)
	undo, err := store.MoveFilesWithUndo([]history.Summary{before}, group)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UndoMove(undo); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, file, start); err != nil {
		t.Fatal(err)
	}
	got, _ := store.Lookup(file.Path)
	if got.Membership != (history.Membership{}) || got.UsedRequests != 0 || !got.Link.Enabled || !got.HasRequests {
		t.Fatalf("in-flight undo state = %+v", got)
	}

	// A close after a move is retained by undo; it must not revive the URL.
	row, _ := store.Lookup(file.Path)
	grouped, err := store.MoveFilesWithUndo([]history.Summary{row}, group)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Revoke(file, link.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.UndoMove(grouped); err != nil {
		t.Fatal(err)
	}
	got, _ = store.Lookup(file.Path)
	if got.Link.Enabled {
		t.Fatal("undo revived a closed URL")
	}
}

func TestMoveFilesWithUndoFailedSavesAndStaleUndo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := namedMoveFile("failed-save")
	if err := store.RecordShare(file, testLink("move-failed")); err != nil {
		t.Fatal(err)
	}
	origin, err := store.CreateGroup("Origin", []history.Summary{store.Files()[0]})
	if err != nil {
		t.Fatal(err)
	}
	target, err := store.CreateGroup("Target", nil)
	if err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if undo, err := store.MoveFilesWithUndo([]history.Summary{row}, target); err == nil || undo != nil {
		t.Fatalf("failed move save = %v, %v", err, undo)
	}
	if got, _ := store.Lookup(file.Path); got.Membership.GroupID != origin.ID {
		t.Fatalf("failed move changed membership = %+v", got.Membership)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	undo, err := store.MoveFilesWithUndo([]history.Summary{row}, target)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.UndoMove(undo); err == nil {
		t.Fatal("failed undo save unexpectedly succeeded")
	}
	if got, _ := store.Lookup(file.Path); got.Membership.GroupID != target.ID {
		t.Fatalf("failed undo changed membership = %+v", got.Membership)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".saved", path); err != nil {
		t.Fatal(err)
	}
	if err := store.UndoMove(undo); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Lookup(file.Path); got.Membership.GroupID != origin.ID {
		t.Fatalf("retry undo membership = %+v", got.Membership)
	}

	// A later ordinary membership edit consumes the one in-memory undo slot.
	row, _ = store.Lookup(file.Path)
	undo, err = store.MoveFilesWithUndo([]history.Summary{row}, target)
	if err != nil {
		t.Fatal(err)
	}
	current, _ := store.Lookup(file.Path)
	if err := store.MoveFiles([]history.Summary{current}, ""); err != nil {
		t.Fatal(err)
	}
	if err := store.UndoMove(undo); err == nil {
		t.Fatal("stale undo after another move succeeded")
	}
}

func TestMoveUndoRejectsReusedUngroupedStateAndOtherStores(t *testing.T) {
	store := open(t, "")
	file := namedMoveFile("again")
	if err := store.RecordShare(file, history.Link{}); err != nil {
		t.Fatal(err)
	}
	group, err := store.CreateGroup("A", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	first, err := store.MoveFilesWithUndo(store.Files(), history.Group{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MoveFiles(store.Files(), group.ID); err != nil {
		t.Fatal(err)
	}
	last, err := store.MoveFilesWithUndo(store.Files(), history.Group{})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.UndoMove(first); err == nil {
		t.Fatal("an earlier ungroup action replaced the last move")
	}
	if err := open(t, "").UndoMove(last); err == nil {
		t.Fatal("a different store accepted the undo token")
	}
	if err := store.UndoMove(last); err != nil {
		t.Fatal(err)
	}
}
