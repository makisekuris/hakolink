package history_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hakolink/internal/history"
)

func TestGroupLinkTogglesPersistWithoutChangingMembers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	if err := store.RecordShare(file, testLink("group-direct")); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Lookup(file.Path)
	group, err := store.CreateGroup("Shared files", []history.Summary{before})
	if err != nil {
		t.Fatal(err)
	}
	grouped, _ := store.Lookup(file.Path)
	group, err = store.SetGroupLink(group.ID, true, 7355, 7355)
	if err != nil {
		t.Fatal(err)
	}
	if group.Link.Key == "" || !group.Link.Enabled || group.Link.Port != 7355 || group.Link.PreferredPort != 7355 || group.Link.OpenedAt.IsZero() {
		t.Fatalf("opened group link = %+v", group.Link)
	}
	key := group.Link.Key
	member, ok := store.OpenGroupMember(key, grouped.Membership.EntryKey)
	if !ok || member.Membership != grouped.Membership {
		t.Fatalf("opened member = %+v, %v", member, ok)
	}
	if got, ok := store.OpenGroup(key); !ok || got != group {
		t.Fatalf("opened group lookup = %+v, %v", got, ok)
	}

	closed, err := store.SetGroupLink(group.ID, false, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if closed.Link.Key != key || closed.Link.Enabled || closed.Link.Port != group.Link.Port ||
		closed.Link.PreferredPort != group.Link.PreferredPort || !closed.Link.OpenedAt.Equal(group.Link.OpenedAt) {
		t.Fatalf("closed group link lost metadata = %+v", closed.Link)
	}
	if _, ok := store.OpenGroup(key); ok {
		t.Fatal("closed group remained open")
	}
	if got, _ := store.Lookup(file.Path); got != grouped {
		t.Fatalf("closing group changed member = %+v, before %+v", got, before)
	}

	reopened, err := store.SetGroupLink(group.ID, true, 9000, 7355)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Link.Key != key || !reopened.Link.Enabled || reopened.Link.Port != 9000 || reopened.Link.PreferredPort != 7355 ||
		!reopened.Link.OpenedAt.After(group.Link.OpenedAt) {
		t.Fatalf("reopened group link = %+v, first %+v", reopened.Link, group.Link)
	}
	if got, _ := store.Lookup(file.Path); got != grouped {
		t.Fatalf("reopening group changed member = %+v, before %+v", got, before)
	}

	reopenedStore := open(t, path)
	got := reopenedStore.Catalog()
	if len(got.Groups) != 1 || got.Groups[0].ID != reopened.ID || got.Groups[0].Name != reopened.Name ||
		got.Groups[0].Link.Key != reopened.Link.Key || got.Groups[0].Link.Enabled != reopened.Link.Enabled ||
		got.Groups[0].Link.Port != reopened.Link.Port || got.Groups[0].Link.PreferredPort != reopened.Link.PreferredPort ||
		!got.Groups[0].Link.OpenedAt.Equal(reopened.Link.OpenedAt) || len(got.Files) != 1 || got.Files[0] != grouped {
		t.Fatalf("reopened history = %+v", got)
	}
}

func TestGroupLinkKeysAreStableAndDistinct(t *testing.T) {
	store := open(t, "")
	first, err := store.CreateGroup("First", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := store.CreateGroup("Second", nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err = store.SetGroupLink(first.ID, true, 7355, 7355)
	if err != nil {
		t.Fatal(err)
	}
	second, err = store.SetGroupLink(second.ID, true, 7355, 7355)
	if err != nil {
		t.Fatal(err)
	}
	if first.Link.Key == "" || second.Link.Key == "" || first.Link.Key == second.Link.Key {
		t.Fatalf("group keys = %q and %q", first.Link.Key, second.Link.Key)
	}
	again, err := store.SetGroupLink(first.ID, true, 7355, 7355)
	if err != nil {
		t.Fatal(err)
	}
	if again != first {
		t.Fatalf("idempotent enable changed link = %+v, before %+v", again.Link, first.Link)
	}
}

func TestGroupLinkSaveFailureRollsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	if err := store.RecordShare(file, testLink("group-save-failure")); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Lookup(file.Path)
	group, err := store.CreateGroup("Save failure", []history.Summary{before})
	if err != nil {
		t.Fatal(err)
	}
	grouped, _ := store.Lookup(file.Path)
	if err := os.Rename(path, path+".backup"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGroupLink(group.ID, true, 7355, 7355); err == nil {
		t.Fatal("group link enable unexpectedly succeeded")
	}
	if got := store.Catalog(); len(got.Groups) != 1 || got.Groups[0].Link != (history.GroupLink{}) || got.Files[0] != grouped {
		t.Fatalf("failed enable changed state = %+v", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".backup", path); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetGroupLink(group.ID, true, 7355, 7355); err != nil {
		t.Fatal(err)
	}
	if got := store.Catalog(); got.Groups[0].Link.Key == "" {
		t.Fatal("group link did not enable after storage recovered")
	}
}

func TestOpenRejectsInvalidPersistedGroupLinks(t *testing.T) {
	opened := time.Date(2026, 12, 19, 12, 0, 0, 0, time.UTC).Format(time.RFC3339Nano)
	for _, document := range []string{
		`{"version":2,"files":{},"groups":{"group":{"id":"group","name":"Group","link":{"key":"unsafe/key","port":7355,"openedAt":"` + opened + `"}}}}`,
		`{"version":2,"files":{},"groups":{"group":{"id":"group","name":"Group","link":{"key":"key","port":0,"openedAt":"` + opened + `"}}}}`,
		`{"version":2,"files":{},"groups":{"group":{"id":"group","name":"Group","link":{"key":"key","port":7355}}}}`,
		`{"version":2,"files":{},"groups":{"first":{"id":"first","name":"First","link":{"key":"same","port":7355,"openedAt":"` + opened + `"}},"second":{"id":"second","name":"Second","link":{"key":"same","port":7355,"openedAt":"` + opened + `"}}}}`,
	} {
		path := filepath.Join(t.TempDir(), "history.json")
		if err := os.WriteFile(path, []byte(document), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := history.Open(path); err == nil {
			t.Fatalf("invalid group link was accepted: %s", document)
		}
	}
}

func TestGroupDownloadStaleAuthorizationAndAdmission(t *testing.T) {
	store := open(t, "")
	file := testFile()
	file.Limits.MaxRequests = 1
	if err := store.RecordShare(file, testLink("group-admission")); err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	group, err := store.CreateGroup("Admission", []history.Summary{row})
	if err != nil {
		t.Fatal(err)
	}
	row, _ = store.Lookup(file.Path)
	group, err = store.SetGroupLink(group.ID, true, 7355, 7355)
	if err != nil {
		t.Fatal(err)
	}
	member, ok := store.OpenGroupMember(group.Link.Key, row.Membership.EntryKey)
	if !ok || store.CheckGroupDownload(group.Link.Key, member) != nil {
		t.Fatalf("current member was not authorized: %+v, %v", member, ok)
	}
	start := history.Attempt{IP: "192.0.2.1", UserAgent: "test", StartedAt: epoch}
	id, err := store.BeginGroupDownload(group.Link.Key, member, start)
	if err != nil || id == "" {
		t.Fatalf("first group admission = %q, %v", id, err)
	}
	if _, err := store.BeginGroupDownload(group.Link.Key, member, start); err == nil {
		t.Fatal("second single-use admission unexpectedly succeeded")
	}
	if _, files, open := store.OpenGroupFiles(group.Link.Key); !open || len(files) != 1 || files[0].UsedRequests != 1 {
		t.Fatalf("single-use member disappeared while admitted: open=%v files=%+v", open, files)
	}
}

func TestGroupDownloadRejectsStaleMemberAfterMoveOrRepublish(t *testing.T) {
	store := open(t, "")
	file := testFile()
	if err := store.RecordShare(file, testLink("group-stale-download")); err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	first, err := store.CreateGroup("First download", []history.Summary{row})
	if err != nil {
		t.Fatal(err)
	}
	row, _ = store.Lookup(file.Path)
	first, err = store.SetGroupLink(first.ID, true, 7355, 7355)
	if err != nil {
		t.Fatal(err)
	}
	member, ok := store.OpenGroupMember(first.Link.Key, row.Membership.EntryKey)
	if !ok {
		t.Fatal("missing group member")
	}
	second, err := store.CreateGroup("Second download", nil)
	if err != nil {
		t.Fatal(err)
	}
	current, _ := store.Lookup(file.Path)
	if err := store.MoveFiles([]history.Summary{current}, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckGroupDownload(first.Link.Key, member); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("stale member after move = %v", err)
	}

	current, _ = store.Lookup(file.Path)
	if err := store.MoveFiles([]history.Summary{current}, first.ID); err != nil {
		t.Fatal(err)
	}
	current, _ = store.Lookup(file.Path)
	freshMember, ok := store.OpenGroupMember(first.Link.Key, current.Membership.EntryKey)
	if !ok {
		t.Fatal("missing member after rejoin")
	}
	republished := current.File
	republished.SharedAt = republished.SharedAt.Add(time.Hour)
	if err := store.RecordShare(republished, current.Link); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckGroupDownload(first.Link.Key, freshMember); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("stale member after republish = %v", err)
	}
}
