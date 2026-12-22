package history_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hakolink/internal/history"
)

func TestGroupMembershipOperationsAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	first := testFile()
	second := first
	second.Path = filepath.Join(filepath.Dir(first.Path), "second.bin")
	second.Name = filepath.Base(second.Path)
	if err := store.RecordShare(first, testLink("group-first")); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordShare(second, testLink("group-second")); err != nil {
		t.Fatal(err)
	}
	firstBefore, _ := store.Lookup(first.Path)
	secondBefore, _ := store.Lookup(second.Path)

	group, err := store.CreateGroup("  Project files  ", []history.Summary{firstBefore, secondBefore})
	if err != nil {
		t.Fatal(err)
	}
	if group.Name != "Project files" || group.ID == "" {
		t.Fatalf("created group = %+v", group)
	}
	catalog := store.Catalog()
	if len(catalog.Groups) != 1 || catalog.Groups[0] != group || len(catalog.Files) != 2 {
		t.Fatalf("catalog after create = %+v", catalog)
	}
	firstGrouped, _ := store.Lookup(first.Path)
	secondGrouped, _ := store.Lookup(second.Path)
	if firstGrouped.Membership.GroupID != group.ID || firstGrouped.Membership.EntryKey == "" ||
		secondGrouped.Membership.GroupID != group.ID || secondGrouped.Membership.EntryKey == "" ||
		firstGrouped.Membership.EntryKey == secondGrouped.Membership.EntryKey {
		t.Fatalf("created memberships = %+v, %+v", firstGrouped.Membership, secondGrouped.Membership)
	}
	if firstGrouped.Link.ID != firstBefore.Link.ID || firstGrouped.UsedRequests != firstBefore.UsedRequests {
		t.Fatalf("grouping changed file state = %+v, before %+v", firstGrouped, firstBefore)
	}

	other, err := store.CreateGroup("Other", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MoveFiles([]history.Summary{firstGrouped}, other.ID); err != nil {
		t.Fatal(err)
	}
	moved, _ := store.Lookup(first.Path)
	if moved.Membership.GroupID != other.ID || moved.Membership.EntryKey == firstGrouped.Membership.EntryKey {
		t.Fatalf("moved membership = %+v, before %+v", moved.Membership, firstGrouped.Membership)
	}
	if err := store.MoveFiles([]history.Summary{moved}, ""); err != nil {
		t.Fatal(err)
	}
	ungrouped, _ := store.Lookup(first.Path)
	if ungrouped.Membership != (history.Membership{}) {
		t.Fatalf("removed membership = %+v", ungrouped.Membership)
	}
	if err := store.RenameGroup(other.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	if err := store.DissolveGroup(other.ID); err != nil {
		t.Fatal(err)
	}
	if got := store.Catalog(); len(got.Groups) != 1 || got.Groups[0].ID != group.ID {
		t.Fatalf("dissolve removed wrong groups = %+v", got.Groups)
	}

	reopened := open(t, path)
	got := reopened.Catalog()
	if len(got.Groups) != 1 || got.Groups[0] != group {
		t.Fatalf("reopened groups = %+v", got.Groups)
	}
	if got.Files[0].Membership != (history.Membership{}) {
		t.Fatalf("reopened ungrouped file = %+v", got.Files[0].Membership)
	}
	if got.Files[1].Membership != secondGrouped.Membership {
		t.Fatalf("unrelated member changed: %+v", got.Files[1])
	}
}

func TestGroupRejectsStaleSelectionsAndDuplicateNames(t *testing.T) {
	store := open(t, "")
	file := testFile()
	if err := store.RecordShare(file, testLink("group-stale")); err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	if _, err := store.CreateGroup("", nil); err == nil {
		t.Fatal("blank group name was accepted")
	}
	group, err := store.CreateGroup("Project", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateGroup("Project", nil); err == nil {
		t.Fatal("duplicate group name was accepted")
	}
	changed := row
	changed.File.SharedAt = changed.File.SharedAt.Add(time.Minute)
	if err := store.MoveFiles([]history.Summary{changed}, group.ID); err == nil {
		t.Fatal("stale selection was accepted")
	}
	if err := store.MoveFiles([]history.Summary{row}, "missing"); err == nil {
		t.Fatal("missing target group was accepted")
	}
}

func TestGroupEditSaveFailureRollsBack(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	if err := store.RecordShare(file, testLink("group-rollback")); err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	if err := os.Rename(path, path+".backup"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateGroup("Broken", []history.Summary{row}); err == nil {
		t.Fatal("group edit unexpectedly succeeded")
	}
	if got := store.Catalog(); len(got.Groups) != 0 || got.Files[0].Membership != (history.Membership{}) {
		t.Fatalf("failed edit changed memory = %+v", got)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".backup", path); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateGroup("Recovered", []history.Summary{row}); err != nil {
		t.Fatal(err)
	}
}

func TestHistoryDocumentWithAndWithoutGroups(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	checkDocument := func(files, groups int) {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var doc map[string]map[string]json.RawMessage
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		if len(doc) != 2 || doc["files"] == nil || doc["groups"] == nil ||
			len(doc["files"]) != files || len(doc["groups"]) != groups {
			t.Fatalf("want %d files and %d groups, got %s", files, groups, data)
		}
	}

	store := open(t, path)
	file, link := testFile(), testLink("file")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	checkDocument(1, 0)
	group, err := store.CreateGroup("Project", nil)
	if err != nil {
		t.Fatal(err)
	}
	checkDocument(1, 1)
	before, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	store = open(t, path)
	if after, err := os.Stat(path); err != nil || !os.SameFile(before, after) {
		t.Fatalf("opening history replaced the file: %v", err)
	}
	if groups := store.Catalog().Groups; len(groups) != 1 || groups[0] != group {
		t.Fatalf("empty group lost after restart: %+v", groups)
	}
	if err := store.DissolveGroup(group.ID); err != nil {
		t.Fatal(err)
	}
	checkDocument(1, 0)
	store = open(t, path)
	if row, ok := store.Lookup(file.Path); !ok || row.Link != link {
		t.Fatalf("removing last group changed file: %+v", row)
	}
	if err := store.Remove(file.Path); err != nil {
		t.Fatal(err)
	}
	checkDocument(0, 0)
}

func TestOpenRejectsInvalidHistoryDocuments(t *testing.T) {
	for _, invalid := range []string{
		`{"files":{}}`,
		`{"groups":{}}`,
		`{"files":null,"groups":{}}`,
		`{"files":{},"groups":null}`,
		`{"files":{},"groups":{},"extra":true}`,
		`{"files":{},"files":{},"groups":{}}`,
		`{"files":{},"groups":{}} {}`,
		`{"files":{"bad":null},"groups":{}}`,
		`{"files":{"a":{"file":{"path":"a"}}},"groups":{},"manualOrder":true}`,
		`{"files":{"a":{"file":{"path":"a"},"position":1}},"groups":{}}`,
		`{"files":{"a":{"file":{"path":"a"},"position":1},"b":{"file":{"path":"b"},"position":1}},"groups":{},"manualOrder":false}`,
		`{"files":{},"groups":{"a":{"id":"b","name":"Project","linkKey":"key"}}}`,
		`{"files":{"item":{"file":{"path":"item"},"membership":{"groupID":"missing","entryKey":"key"}}},"groups":{}}`,
		`{"files":{},"groups":{"a":{"id":"a","name":"A"}}}`,
		`{"files":{},"groups":{"a":{"id":"a","name":"A","linkKey":"bad/key"}}}`,
		`{"files":{},"groups":{"a":{"id":"a","name":"A","linkKey":"k"},"b":{"id":"b","name":"B","linkKey":"k"}}}`,
	} {
		path := filepath.Join(t.TempDir(), "history.json")
		if err := os.WriteFile(path, []byte(invalid), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := history.Open(path); err == nil {
			t.Fatalf("invalid history accepted: %s", invalid)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != invalid {
			t.Fatalf("opening invalid history changed its contents: %v", err)
		}
	}
}

func TestRecordShareKeepsOrDropsMembershipBySource(t *testing.T) {
	store := open(t, "")
	file := testFile()
	if err := store.RecordShare(file, history.Link{}); err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	group, err := store.CreateGroup("Sources", []history.Summary{row})
	if err != nil {
		t.Fatal(err)
	}
	republished := file
	republished.SharedAt = file.SharedAt.Add(time.Hour)
	if err := store.RecordShare(republished, testLink("new-link")); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Lookup(file.Path); got.Membership.GroupID != group.ID {
		t.Fatalf("republishing the same source lost membership = %+v", got.Membership)
	}
	changed := republished
	changed.Identity = "different-source"
	changed.SharedAt = changed.SharedAt.Add(time.Hour)
	if err := store.RecordShare(changed, testLink("different-link")); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Lookup(file.Path); got.Membership != (history.Membership{}) {
		t.Fatalf("different source kept membership = %+v", got.Membership)
	}
}

func TestOpenRejectsDuplicateGroupEntryKeys(t *testing.T) {
	first := testFile()
	second := first
	second.Path = filepath.Join(filepath.Dir(first.Path), "duplicate.bin")
	second.Name = filepath.Base(second.Path)
	document := map[string]any{
		"groups": map[string]any{"group": map[string]any{"id": "group", "name": "Group", "linkKey": "public-key"}},
		"files": map[string]any{
			first.Path:  map[string]any{"file": first, "membership": map[string]string{"groupID": "group", "entryKey": "same"}},
			second.Path: map[string]any{"file": second, "membership": map[string]string{"groupID": "group", "entryKey": "same"}},
		},
	}
	data, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "history.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := history.Open(path); err == nil {
		t.Fatal("duplicate group entry key was accepted")
	}
}

func TestMovingSingleUseFileKeepsReservationRefund(t *testing.T) {
	store := open(t, "")
	file := testFile()
	file.Limits.MaxRequests = 1
	if err := store.RecordShare(file, testLink("group-single-use")); err != nil {
		t.Fatal(err)
	}
	group, err := store.CreateGroup("Single use", nil)
	if err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	if err := store.MoveFiles([]history.Summary{row}, group.ID); err != nil {
		t.Fatal(err)
	}
	row, _ = store.Lookup(file.Path)
	id, err := store.Begin(file, startOf(connection(1, 0, 0, history.Interrupted)))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MoveFiles([]history.Summary{row}, ""); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, file, connection(1, 0, 0, history.Interrupted)); err != nil {
		t.Fatal(err)
	}
	if got, _ := store.Lookup(file.Path); got.UsedRequests != 0 || got.Membership != (history.Membership{}) {
		t.Fatalf("reservation refund after move = %+v", got)
	}
}

func TestGroupPublicationAndRevocationRequireCurrentMember(t *testing.T) {
	store := open(t, "")
	file := testFile()
	link := testLink("group-current")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Lookup(file.Path)
	group, err := store.CreateGroup("Current", []history.Summary{before})
	if err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	if row.Membership.GroupID != group.ID {
		t.Fatalf("membership = %+v", row.Membership)
	}
	if err := store.RevokeGroupShare(row); err != nil {
		t.Fatal(err)
	}
	// A disabled member is still the same generation. Re-enabling it through
	// the group operation must preserve the membership and durable URL.
	if err := store.RecordGroupShare(row, file, link); err != nil {
		t.Fatal(err)
	}
	current, _ := store.Lookup(file.Path)
	if current.Membership != row.Membership || current.Link.ID != link.ID || !current.Link.Enabled {
		t.Fatalf("group publication changed current member = %+v", current)
	}
}

func TestGroupOperationsRejectMovedOrReplacedMembers(t *testing.T) {
	store := open(t, "")
	file := testFile()
	if err := store.RecordShare(file, testLink("group-stale-current")); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Lookup(file.Path)
	first, err := store.CreateGroup("First", []history.Summary{before})
	if err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	second, err := store.CreateGroup("Second", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MoveFiles([]history.Summary{row}, second.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeGroupShare(row); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("revoke after move = %v, want ErrGroupMemberChanged", err)
	}
	moved, _ := store.Lookup(file.Path)
	if err := store.MoveFiles([]history.Summary{moved}, first.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeGroupShare(row); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("revoke after rejoin = %v, want ErrGroupMemberChanged", err)
	}
	if err := store.RecordGroupShare(row, file, row.Link); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("publication after rejoin = %v, want ErrGroupMemberChanged", err)
	}
	row, _ = store.Lookup(file.Path)
	replaced := file
	replaced.SharedAt = file.SharedAt.Add(time.Hour)
	if err := store.RecordShare(replaced, testLink("group-replaced")); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeGroupShare(row); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("revoke after replacement = %v, want ErrGroupMemberChanged", err)
	}
}

func TestGroupPublicationRejectsStaleGeneration(t *testing.T) {
	store := open(t, "")
	file := testFile()
	if err := store.RecordShare(file, testLink("group-publication-stale")); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Lookup(file.Path)
	if _, err := store.CreateGroup("Publication", []history.Summary{before}); err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	replaced := file
	replaced.SharedAt = file.SharedAt.Add(time.Hour)
	if err := store.RecordShare(replaced, row.Link); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordGroupShare(row, replaced, row.Link); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("publication after replacement = %v, want ErrGroupMemberChanged", err)
	}
	current, _ := store.Lookup(file.Path)
	if err := store.Remove(file.Path); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordGroupShare(current, replaced, current.Link); !errors.Is(err, history.ErrGroupMemberChanged) {
		t.Fatalf("publication after removal = %v, want ErrGroupMemberChanged", err)
	}
}

func TestGroupShareOperationsRollBackOnSaveFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	link := testLink("group-save-failure")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	before, _ := store.Lookup(file.Path)
	if _, err := store.CreateGroup("Save failure", []history.Summary{before}); err != nil {
		t.Fatal(err)
	}
	row, _ := store.Lookup(file.Path)
	if err := os.Rename(path, path+".backup"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := store.RevokeGroupShare(row); err == nil {
		t.Fatal("revoke unexpectedly succeeded")
	}
	afterRevoke, _ := store.Lookup(file.Path)
	if afterRevoke != row {
		t.Fatalf("revoke changed state after failed save: %+v", afterRevoke)
	}
	renewed := file
	renewed.SharedAt = file.SharedAt.Add(time.Hour)
	if err := store.RecordGroupShare(row, renewed, link); err == nil {
		t.Fatal("publication unexpectedly succeeded")
	}
	afterShare, _ := store.Lookup(file.Path)
	if afterShare != row {
		t.Fatalf("publication changed state after failed save: %+v", afterShare)
	}
}
