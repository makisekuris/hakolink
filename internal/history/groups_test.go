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

func TestLegacyHistoryUpgradesOnFirstGroupEdit(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	file := testFile()
	// A path in an older, archived record may be relative.
	file.Path = "version"
	legacy, err := json.Marshal(map[string]any{
		file.Path: map[string]any{"file": file},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, legacy, 0o600); err != nil {
		t.Fatal(err)
	}
	store := open(t, path)
	if err := store.RecordShare(file, history.Link{}); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var original map[string]struct{ File history.File }
	if err := json.Unmarshal(before, &original); err != nil || original[file.Path].File.Path != file.Path {
		t.Fatalf("ordinary save changed the old format: %s, %v", before, err)
	}
	group, err := store.CreateGroup("Legacy", nil)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var document struct {
		Version int            `json:"version"`
		Files   map[string]any `json:"files"`
	}
	if err := json.Unmarshal(data, &document); err != nil {
		t.Fatal(err)
	}
	if document.Version != 2 || len(document.Files) != 1 {
		t.Fatalf("upgraded history = %s", data)
	}
	reopened := open(t, path)
	if groups := reopened.Catalog().Groups; len(groups) != 1 || groups[0] != group {
		t.Fatalf("empty group lost after restart: %+v", groups)
	}
	if err := reopened.DissolveGroup(group.ID); err != nil {
		t.Fatal(err)
	}
	if got := open(t, path).Catalog(); len(got.Groups) != 0 || len(got.Files) != 1 {
		t.Fatalf("removing last group changed legacy record: %+v", got)
	}
}

func TestRejectInvalidGroupDocuments(t *testing.T) {
	for _, invalid := range []string{
		`{"version":3,"files":{},"groups":{}}`,
		`{"version":2,"files":{},"groups":{"a":{"id":"b","name":"Project"}}}`,
		`{"version":2,"files":{"item":{"file":{"path":"item"},"membership":{"groupID":"missing","entryKey":"key"}}},"groups":{}}`,
	} {
		path := filepath.Join(t.TempDir(), "history.json")
		if err := os.WriteFile(path, []byte(invalid), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := history.Open(path); err == nil {
			t.Fatalf("invalid group history accepted: %s", invalid)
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
		t.Fatalf("legacy same source lost membership = %+v", got.Membership)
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
		"version": 2,
		"groups":  map[string]any{"group": map[string]any{"id": "group", "name": "Group"}},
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
