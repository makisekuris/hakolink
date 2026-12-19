package history_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"hakolink/internal/history"
)

func TestRemoveGroupRequiresTheCompleteConfirmedSelection(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	addTestShares(t, store, "a", "b", "c")
	group, err := store.CreateGroup("Project", store.Files()[:2])
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.CreateGroup("Other", store.Files()[2:])
	if err != nil {
		t.Fatal(err)
	}
	before := store.Catalog()
	a, b, c := before.Files[0], before.Files[1], before.Files[2]
	stale := a
	stale.File.SharedAt = stale.File.SharedAt.Add(time.Hour)
	for name, members := range map[string][]history.Summary{
		"missing":       {a},
		"duplicate":     {a, b, a},
		"another group": {a, b, c},
		"republished":   {stale, b},
	} {
		if err := store.RemoveGroup(group, members); err == nil {
			t.Fatalf("accepted %s selection", name)
		}
	}
	if got := store.Catalog(); !slices.Equal(got.Files, before.Files) || !slices.Equal(got.Groups, before.Groups) {
		t.Fatalf("a rejected selection changed the catalog: %+v", got)
	}

	// Downloads can complete or start while the confirmation is visible.
	record(t, store, a.File, connection(1, 0, 100, history.Completed))
	attempt := connection(2, 0, 100, history.Completed)
	id, err := store.Begin(b.File, startOf(attempt))
	if err != nil {
		t.Fatal(err)
	}
	revision := store.Revision()
	if err := store.RemoveGroup(group, []history.Summary{b, a}); err != nil {
		t.Fatal(err)
	}
	if store.Revision() != revision+1 || len(store.Downloads(a.File.Path)) != 0 {
		t.Fatal("group removal should clear the history in one save")
	}
	if err := store.Finish(id, b.File, attempt); err == nil {
		t.Fatal("removed file kept a download reservation")
	}
	got := open(t, path).Catalog()
	if len(got.Groups) != 1 || got.Groups[0] != other || len(got.Files) != 1 || got.Files[0] != c {
		t.Fatalf("remaining catalog after restart: %+v", got)
	}
}

func TestRemoveGroupSaveFailurePreservesSingleUseReservation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	file.Limits.MaxRequests = 1
	if err := store.RecordShare(file, testLink("single")); err != nil {
		t.Fatal(err)
	}
	group, err := store.CreateGroup("Project", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	selection := store.Files()
	attempt := connection(1, 0, 0, history.Interrupted)
	id, err := store.Begin(file, startOf(attempt))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.RemoveGroup(group, selection); err == nil || store.Err() == nil {
		t.Fatal("expected history write to fail")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, file, attempt); err != nil {
		t.Fatal(err)
	}
	got := open(t, path).Catalog()
	if len(got.Groups) != 1 || got.Groups[0] != group || len(got.Files) != 1 ||
		got.Files[0].Membership != selection[0].Membership || got.Files[0].UsedRequests != 0 || !got.Files[0].Link.Enabled {
		t.Fatalf("failed removal lost the group or the single-use refund: %+v", got)
	}
}
