package history_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hakolink/internal/history"
)

func TestGroupLinkFollowsMembersAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file, link := testFile(), testLink("group-direct")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	group, err := store.CreateGroup("Shared files", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	key := group.LinkKey
	member, _ := store.Lookup(file.Path)
	if key == "" || key == group.ID || key == link.ID || key == member.Membership.EntryKey {
		t.Fatalf("expected a separate group key, got %+v", group)
	}
	if got, ok := store.OpenGroupMember(key, member.Membership.EntryKey); !ok || got != member {
		t.Fatalf("opened member = %+v, %v", got, ok)
	}
	if err := store.Revoke(file, link.ID); err != nil {
		t.Fatal(err)
	}
	store = open(t, path)
	if _, _, ok := store.OpenGroupFiles(key); ok {
		t.Fatal("the group remained open after its last member was revoked")
	}
	if err := store.CheckGroupDownload(key, member); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("closed member admitted: %v", err)
	}
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	store = open(t, path)
	if got, rows, ok := store.OpenGroupFiles(key); !ok || got != group || len(rows) != 1 || rows[0] != member {
		t.Fatalf("reopened group or membership changed: %+v, %+v", got, rows)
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
	if err := store.RevokeGroupShare(grouped); err == nil {
		t.Fatal("group member revocation unexpectedly succeeded")
	}
	if got, ok := store.OpenGroupMember(group.LinkKey, grouped.Membership.EntryKey); !ok || got != grouped {
		t.Fatalf("failed revocation changed group access: %+v", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".backup", path); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeGroupShare(grouped); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := store.OpenGroupFiles(group.LinkKey); ok {
		t.Fatal("group remained accessible after storage recovered")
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
	member, ok := store.OpenGroupMember(group.LinkKey, row.Membership.EntryKey)
	if !ok || store.CheckGroupDownload(group.LinkKey, member) != nil {
		t.Fatalf("current member was not authorized: %+v, %v", member, ok)
	}
	start := history.Attempt{IP: "192.0.2.1", UserAgent: "test", StartedAt: epoch}
	id, err := store.BeginGroupDownload(group.LinkKey, member, start)
	if err != nil || id == "" {
		t.Fatalf("first group admission = %q, %v", id, err)
	}
	if _, err := store.BeginGroupDownload(group.LinkKey, member, start); err == nil {
		t.Fatal("second single-use admission unexpectedly succeeded")
	}
	if _, files, open := store.OpenGroupFiles(group.LinkKey); !open || len(files) != 1 || files[0].UsedRequests != 1 {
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
	member, ok := store.OpenGroupMember(first.LinkKey, row.Membership.EntryKey)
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
	if err := store.CheckGroupDownload(first.LinkKey, member); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("stale member after move = %v", err)
	}

	current, _ = store.Lookup(file.Path)
	if err := store.MoveFiles([]history.Summary{current}, first.ID); err != nil {
		t.Fatal(err)
	}
	current, _ = store.Lookup(file.Path)
	freshMember, ok := store.OpenGroupMember(first.LinkKey, current.Membership.EntryKey)
	if !ok {
		t.Fatal("missing member after rejoin")
	}
	republished := current.File
	republished.SharedAt = republished.SharedAt.Add(time.Hour)
	if err := store.RecordShare(republished, current.Link); err != nil {
		t.Fatal(err)
	}
	if err := store.CheckGroupDownload(first.LinkKey, freshMember); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("stale member after republish = %v", err)
	}
}
