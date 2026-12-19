package history_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"hakolink/internal/history"
)

var epoch = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)

func testFile() history.File {
	return history.File{
		Path: filepath.Join(os.TempDir(), "shared", "example.bin"), Name: "example.bin", Identity: "5:123", Size: 100,
		CreatedAt: epoch, ModifiedAt: epoch.Add(time.Hour), SharedAt: epoch.Add(2 * time.Hour),
	}
}

func testLink(id string) history.Link {
	return history.Link{
		ID: id, Enabled: true, SampleSHA256: strings.Repeat("a", 64),
		VolumeID: "volume", RelativePath: "dir/example.bin", Port: 7355, PreferredPort: 7355,
	}
}

func connection(sequence int, offset int64, sent uint64, status history.Status) history.Attempt {
	start := epoch.Add(3*time.Hour + time.Duration(sequence)*time.Minute)
	return history.Attempt{
		IP: "192.168.1.10", UserAgent: "test client", StartedAt: start, EndedAt: start.Add(time.Second),
		Offset: offset, BytesSent: sent, TotalBytes: uint64(100 - max(int64(0), offset)), Status: status,
	}
}

func startOf(a history.Attempt) history.Attempt {
	a.EndedAt, a.BytesSent, a.Status = time.Time{}, 0, ""
	return a
}

func open(t *testing.T, path string) *history.Store {
	t.Helper()
	store, err := history.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return store
}

func record(t *testing.T, store *history.Store, file history.File, a history.Attempt) string {
	t.Helper()
	id, err := store.Begin(file, startOf(a))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, file, a); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestReopenResumeAndFreshDownload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "private", "history.json")
	store := open(t, path)
	if _, err := os.Stat(filepath.Dir(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("opening a missing store created its directory: %v", err)
	}
	file := testFile()
	if err := store.RecordShare(file, history.Link{}); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("private history file: %v, %v", info, err)
	}
	first := connection(1, 0, 50, history.Stopped)
	id, err := store.Begin(file, startOf(first))
	if err != nil {
		t.Fatal(err)
	}
	if rows := store.Downloads(file.Path); len(rows) != 0 {
		t.Fatalf("received terminal records during Begin: %+v", rows)
	}
	if err := store.Finish(id, file, first); err != nil {
		t.Fatal(err)
	}
	store = open(t, path)
	rows := store.Downloads(file.Path)
	if len(rows) != 1 || rows[0].ID != id || !reflect.DeepEqual(rows[0].Attempts, []history.Attempt{first}) {
		t.Fatalf("reopened stopped attempt: %+v", rows)
	}
	oldFile := file
	file.SharedAt = file.SharedAt.Add(time.Hour)
	if err := store.RecordShare(file, history.Link{}); err != nil {
		t.Fatal(err)
	}
	overlap := connection(2, 30, 35, history.Interrupted)
	if got := record(t, store, file, overlap); got != id {
		t.Fatal("overlapping retry did not match after re-sharing")
	}
	tail := connection(3, 65, 35, history.Completed)
	if got := record(t, store, file, tail); got != id {
		t.Fatal("retry at the next byte did not match")
	}
	fresh := connection(4, 0, 100, history.Completed)
	freshID := record(t, store, file, fresh)
	if freshID == id {
		t.Fatal("plain access continued the previous record")
	}
	store = open(t, path)
	rows = store.Downloads(file.Path)
	if len(rows) != 2 || rows[0].ID != freshID || rows[0].CoveredBytes != 100 ||
		rows[1].ID != id || rows[1].CoveredBytes != 100 || rows[1].File != oldFile ||
		!reflect.DeepEqual(rows[1].Attempts, []history.Attempt{first, overlap, tail}) {
		t.Fatalf("reopened download groups: %+v", rows)
	}
	rows[1].Attempts[0].BytesSent = 7
	if target := store.Downloads(file.Path)[1].Attempts[0]; target != first {
		t.Fatalf("caller modified stored attempt: %+v", target)
	}
	want := []history.Summary{{File: file, HasRequests: true, Completed: 2, BytesSent: 220}}
	if got := store.Files(); !reflect.DeepEqual(got, want) {
		t.Fatalf("summary = %+v, want %+v", got, want)
	}
}

func TestUnrelatedRequestsStartFreshRecords(t *testing.T) {
	file := testFile()
	tests := []struct {
		name    string
		changed func(*history.File, *history.Attempt)
	}{
		{"whole response", func(_ *history.File, a *history.Attempt) { a.Offset = 0 }},
		{"multipart or suffix", func(_ *history.File, a *history.Attempt) { a.Offset = -1 }},
		{"gap", func(_ *history.File, a *history.Attempt) { a.Offset = 51 }},
		{"IP", func(_ *history.File, a *history.Attempt) { a.IP = "192.168.1.15" }},
		{"user agent", func(_ *history.File, a *history.Attempt) { a.UserAgent = "other" }},
		{"path", func(f *history.File, _ *history.Attempt) { f.Path += ".copy" }},
		{"identity", func(f *history.File, _ *history.Attempt) { f.Identity += ".new" }},
		{"size", func(f *history.File, _ *history.Attempt) { f.Size++ }},
		{"creation time", func(f *history.File, _ *history.Attempt) { f.CreatedAt = f.CreatedAt.Add(time.Second) }},
		{"modification time", func(f *history.File, _ *history.Attempt) { f.ModifiedAt = f.ModifiedAt.Add(time.Second) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			store := open(t, "")
			previous := record(t, store, file, connection(1, 0, 50, history.Interrupted))
			f, a := file, connection(2, 30, 10, history.Completed)
			tc.changed(&f, &a)
			if got := record(t, store, f, a); got == previous {
				t.Fatal("unrelated requests were merged")
			}
		})
	}
	for _, tc := range []struct {
		name   string
		first  history.Attempt
		offset int64
	}{
		{"completed group", connection(1, 0, 100, history.Completed), 10},
		{"opaque group", connection(1, -1, 50, history.Interrupted), 10},
		{"same initial range", connection(1, 15, 20, history.Interrupted), 15},
		{"before initial range", connection(1, 15, 20, history.Interrupted), 10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := open(t, "")
			previous := record(t, store, file, tc.first)
			if got := record(t, store, file, connection(2, tc.offset, 10, history.Completed)); got == previous {
				t.Fatal("unrelated requests were merged")
			}
		})
	}
	t.Run("nonzero initial range", func(t *testing.T) {
		store := open(t, "")
		previous := record(t, store, file, connection(1, 15, 20, history.Interrupted))
		if got := record(t, store, file, connection(2, 25, 20, history.Completed)); got != previous {
			t.Fatal("retry did not match a contiguous range")
		}
		if got := store.Downloads(file.Path)[0].CoveredBytes; got != 30 {
			t.Fatalf("covered %d bytes, want 30", got)
		}
	})
}

func TestModifiedSourceAttemptPersistsAndCannotResume(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	id := record(t, store, file, connection(1, 0, 50, history.SourceModified))
	reopened := open(t, path)
	if attempts := reopened.Downloads(file.Path)[0].Attempts; attempts[0].Status != history.SourceModified {
		t.Fatalf("reopened attempt = %+v", attempts)
	}
	if totals := reopened.Files()[0]; totals.Completed != 0 || totals.BytesSent != 50 {
		t.Fatalf("totals for modified source = %+v", totals)
	}
	if next := record(t, reopened, file, connection(2, 50, 50, history.Completed)); next == id {
		t.Fatal("a new range resumed the transfer stopped by a source change")
	}
}

func TestAmbiguousAndSimultaneousRetries(t *testing.T) {
	file := testFile()
	t.Run("multiple interrupted candidates", func(t *testing.T) {
		store := open(t, "")
		a := record(t, store, file, connection(1, 0, 50, history.Interrupted))
		b := record(t, store, file, connection(2, 0, 40, history.Stopped))
		c := record(t, store, file, connection(3, 25, 5, history.Completed))
		if a == b || a == c || b == c {
			t.Fatal("ambiguous retry did not start a new record")
		}
		if got := record(t, store, file, connection(4, 45, 55, history.Completed)); got != a {
			t.Fatal("range with only one possible candidate failed to match")
		}
	})
	t.Run("fresh overlapping connection in progress", func(t *testing.T) {
		store := open(t, "")
		a := record(t, store, file, connection(1, 0, 50, history.Interrupted))
		b, err := store.Begin(file, startOf(connection(2, 0, 0, history.Interrupted)))
		if err != nil {
			t.Fatal(err)
		}
		c := record(t, store, file, connection(3, 25, 5, history.Completed))
		if a == b || a == c || b == c {
			t.Fatal("retry was attributed despite an overlapping active connection")
		}
	})
	t.Run("one reservation per record", func(t *testing.T) {
		store := open(t, "")
		original := record(t, store, file, connection(1, 0, 50, history.Interrupted))
		a := connection(2, 50, 50, history.Completed)
		const count = 8
		ids := make(chan string, count)
		var wg sync.WaitGroup
		for range count {
			wg.Go(func() {
				id, err := store.Begin(file, startOf(a))
				if err != nil {
					t.Error(err)
					return
				}
				ids <- id
			})
		}
		wg.Wait()
		close(ids)
		unique := make(map[string]bool)
		for id := range ids {
			unique[id] = true
			wg.Go(func() {
				if err := store.Finish(id, file, a); err != nil {
					t.Error(err)
				}
			})
		}
		wg.Wait()
		if len(unique) != count || !unique[original] || len(store.Downloads(file.Path)) != count {
			t.Fatalf("overlapping reservations: %v", unique)
		}
	})
}

func TestOlderDownloadDoesNotReplaceLatestFile(t *testing.T) {
	store := open(t, "")
	old := testFile()
	if err := store.RecordShare(old, history.Link{}); err != nil {
		t.Fatal(err)
	}
	a := connection(1, 0, 20, history.Stopped)
	id, err := store.Begin(old, startOf(a))
	if err != nil {
		t.Fatal(err)
	}
	latest := old
	latest.Identity = "5:124"
	latest.SharedAt = old.SharedAt.Add(time.Hour)
	if err := store.RecordShare(latest, history.Link{}); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, old, a); err != nil {
		t.Fatal(err)
	}
	if store.Files()[0].File != latest || store.Downloads(old.Path)[0].File != old {
		t.Fatal("latest share and historical version lost their distinct metadata")
	}
}

func TestShareLimitsAndRequestStatusAcrossRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	// An existing entry from before share limits were introduced.
	const legacy = `{"/shared/example.bin":{"file":{"path":"/shared/example.bin","name":"example.bin"}}}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	store := open(t, path)
	row := store.Files()[0]
	if row.File.Limits != (history.ShareLimits{}) || row.HasRequests {
		t.Fatalf("legacy share = %+v", row)
	}
	limits := history.ShareLimits{LifetimeHours: 36, MaxRequests: 5}
	row.File.Limits = limits
	if err := store.RecordShare(row.File, history.Link{}); err != nil {
		t.Fatal(err)
	}
	record(t, store, row.File, connection(1, 0, 0, history.Interrupted))
	got := open(t, path).Files()[0]
	if got.File.Limits != limits || !got.HasRequests || got.UsedRequests != 1 || got.Completed != 0 || got.BytesSent != 0 {
		t.Fatalf("reopened share with an interrupted request = %+v", got)
	}
	pending := connection(2, 0, 0, history.Interrupted)
	id, err := store.Begin(row.File, startOf(pending))
	if err != nil {
		t.Fatal(err)
	}
	renewed := row.File
	renewed.SharedAt = row.File.SharedAt.Add(time.Hour)
	if err := store.RecordShare(renewed, history.Link{}); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, row.File, pending); err != nil {
		t.Fatal(err)
	}
	if got := open(t, path).Files()[0]; got.UsedRequests != 0 || !got.HasRequests {
		t.Fatalf("old link used a download from the new link: %+v", got)
	}
}

func TestOpenSavedSingleUseAsOneDownload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	const saved = `{"/a":{"file":{"path":"/a","limits":{"singleUse":true,"maxRequests":5,"lifetimeHours":36}}}}`
	if err := os.WriteFile(path, []byte(saved), 0600); err != nil {
		t.Fatal(err)
	}
	limits := open(t, path).Files()[0].File.Limits
	if !limits.SingleUse() || limits.LifetimeHours != 36 {
		t.Fatalf("converted single-use settings = %+v", limits)
	}
}

func TestRetryInsideExistingCoverageMovesGroupToTop(t *testing.T) {
	store := open(t, "")
	file := testFile()
	original := record(t, store, file, connection(1, 0, 50, history.Interrupted))
	fresh := record(t, store, file, connection(2, 0, 100, history.Completed))
	if latest := record(t, store, file, connection(3, 20, 5, history.Stopped)); latest != original {
		t.Fatal("retry did not match the interrupted group")
	}
	rows := store.Downloads(file.Path)
	if len(rows) != 2 || rows[0].ID != original || rows[1].ID != fresh || rows[0].CoveredBytes != 50 {
		t.Fatalf("latest activity or unique coverage was lost: %+v", rows)
	}
}

func TestRemoveArchivedFileAndItsReservations(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	other := file
	other.Path = "/elsewhere/" + file.Name
	a := connection(1, 0, 50, history.Interrupted)
	record(t, store, file, a)
	keepID := record(t, store, other, a)
	store = open(t, path)
	resume := connection(2, 50, 50, history.Completed)
	obsolete, err := store.Begin(file, startOf(resume))
	if err != nil {
		t.Fatal(err)
	}
	keep, err := store.Begin(other, startOf(resume))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(file.Path); err != nil {
		t.Fatal(err)
	}
	if err := store.Remove(file.Path); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(obsolete, file, resume); err == nil {
		t.Fatal("removed download reservation was accepted")
	}
	if err := store.Finish(keep, other, resume); err != nil {
		t.Fatal(err)
	}
	reopened := open(t, path)
	if rows := reopened.Files(); len(rows) != 1 || rows[0].File != other || len(reopened.Downloads(file.Path)) != 0 {
		t.Fatalf("persisted files after removal = %+v", rows)
	}
	if rows := reopened.Downloads(other.Path); len(rows) != 1 || rows[0].ID != keepID ||
		!reflect.DeepEqual(rows[0].Attempts, []history.Attempt{a, resume}) {
		t.Fatalf("unrelated download after removal = %+v", rows)
	}
}

func TestSaveFailureRollsBackShareAndRetriesTerminalAttempt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	old := testFile()
	if err := store.RecordShare(old, history.Link{}); err != nil {
		t.Fatal(err)
	}
	initialRevision := store.Revision()
	if err := os.Rename(path, path+".backup"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	latest := old
	latest.SharedAt = latest.SharedAt.Add(time.Hour)
	other := latest
	other.Path += ".other"
	for _, f := range []history.File{latest, other} {
		if err := store.RecordShare(f, history.Link{}); err == nil {
			t.Fatal("failed share was accepted")
		}
	}
	if got := store.Files(); len(got) != 1 || got[0].File != old {
		t.Fatalf("failed selections changed the directory: %+v", got)
	}
	a := connection(1, 0, 27, history.Interrupted)
	id, err := store.Begin(old, startOf(a))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, old, a); err == nil || store.Err() == nil || store.Revision() == initialRevision {
		t.Fatalf("disk failure was not reported: %v", err)
	}
	if got := store.Downloads(old.Path); len(got) != 1 || got[0].Attempts[0] != a {
		t.Fatalf("terminal attempt lost after save failure: %+v", got)
	}
	if files, err := filepath.Glob(filepath.Join(filepath.Dir(path), ".history.json-*")); err != nil || len(files) != 0 {
		t.Fatalf("temporary file cleanup: %v, %v", files, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".backup", path); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordShare(latest, history.Link{}); err != nil || store.Err() != nil {
		t.Fatalf("retry did not clear the saved error: %v, %v", err, store.Err())
	}
	reopened := open(t, path)
	if got := reopened.Downloads(old.Path); len(got) != 1 || got[0].ID != id || got[0].Attempts[0] != a {
		t.Fatalf("retry omitted the pending terminal attempt: %+v", got)
	}
}

func TestLinkPersistsLookupAndAdmission(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	file.Limits.MaxRequests = 2
	link := testLink("stable-link")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	if got, ok := store.Lookup(file.Path); !ok || got.File != file || got.Link != link || got.UsedRequests != 0 {
		t.Fatalf("lookup = %+v, %v", got, ok)
	}
	first, err := store.Begin(file, startOf(connection(1, 0, 0, history.Interrupted)))
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Files()[0]; got.UsedRequests != 1 || got.Link != link {
		t.Fatalf("first admission = %+v", got)
	}
	if err := store.Finish(first, file, connection(1, 0, 0, history.Interrupted)); err != nil {
		t.Fatal(err)
	}
	second, err := store.Begin(file, startOf(connection(2, 0, 0, history.Completed)))
	if err != nil {
		t.Fatal(err)
	}
	row := store.Files()[0]
	if row.UsedRequests != 2 || row.Link.Enabled || row.Link.ID != link.ID {
		t.Fatalf("exhausted admission = %+v", row)
	}
	if _, err := store.Begin(file, startOf(connection(3, 0, 0, history.Completed))); err == nil {
		t.Fatal("exhausted link accepted another request")
	}
	if err := store.Finish(second, file, connection(2, 0, 0, history.Completed)); err != nil {
		t.Fatal(err)
	}
	reopened := open(t, path)
	if got := reopened.Files()[0]; got.Link != row.Link || got.UsedRequests != 2 {
		t.Fatalf("reopened exhausted link = %+v", got)
	}
}

func TestSingleUseAdmissionRefundAndRevocation(t *testing.T) {
	store := open(t, "")
	file := testFile()
	file.Limits.MaxRequests = 1
	link := testLink("single-link")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	first, err := store.Begin(file, startOf(connection(1, 0, 0, history.Interrupted)))
	if err != nil {
		t.Fatal(err)
	}
	if got := store.Files()[0]; got.UsedRequests != 1 || got.Link != link {
		t.Fatalf("single-use reservation = %+v", got)
	}
	if err := store.Finish(first, file, connection(1, 0, 0, history.Interrupted)); err != nil {
		t.Fatal(err)
	}
	if got := store.Files()[0]; got.UsedRequests != 0 || got.Link != link {
		t.Fatalf("single-use refund = %+v", got)
	}
	second, err := store.Begin(file, startOf(connection(2, 0, 0, history.Stopped)))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Revoke(file, link.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(second, file, connection(2, 0, 0, history.Stopped)); err != nil {
		t.Fatal(err)
	}
	if got := store.Files()[0]; got.UsedRequests != 0 || got.Link.Enabled {
		t.Fatalf("revoked single-use link was re-enabled = %+v", got)
	}
	if err := store.Revoke(file, link.ID); err != nil {
		t.Fatal(err)
	}
}

func TestRevokeAndRefreshSourceKeepHistory(t *testing.T) {
	store := open(t, "")
	file := testFile()
	link := testLink("refresh-link")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	a := connection(1, 0, 10, history.Completed)
	if id := record(t, store, file, a); id == "" {
		t.Fatal("empty record ID")
	}
	updated := file
	updated.Identity = "5:999"
	updated.Size = 120
	updated.ModifiedAt = updated.ModifiedAt.Add(time.Minute)
	if err := store.RefreshSource(file.Path, updated); err != nil {
		t.Fatal(err)
	}
	got, ok := store.Lookup(file.Path)
	if !ok || got.File.Name != updated.Name || got.File.Identity != updated.Identity || got.File.Size != updated.Size ||
		!got.File.ModifiedAt.Equal(updated.ModifiedAt) || got.File.SharedAt != file.SharedAt || got.Link != link ||
		got.Completed != 1 || got.BytesSent != a.BytesSent {
		t.Fatalf("refreshed source = %+v", got)
	}
	stale := updated
	stale.SharedAt = stale.SharedAt.Add(time.Hour)
	if err := store.Revoke(stale, link.ID); err != nil {
		t.Fatal(err)
	}
	if got := store.Files()[0]; !got.Link.Enabled {
		t.Fatal("stale revoke changed current link")
	}
	if err := store.Revoke(updated, link.ID); err != nil {
		t.Fatal(err)
	}
	if got := store.Files()[0]; got.Link != (history.Link{ID: link.ID, Enabled: false, SampleSHA256: link.SampleSHA256, VolumeID: link.VolumeID, RelativePath: link.RelativePath, Port: link.Port, PreferredPort: link.PreferredPort}) {
		t.Fatalf("revoked link = %+v", got.Link)
	}
	if err := store.RefreshSource(file.Path, stale); err == nil {
		t.Fatal("stale source refresh succeeded")
	}
}

func TestLinkValidationAndLegacyRecords(t *testing.T) {
	store := open(t, "")
	legacy := history.File{Path: "relative/legacy.bin"}
	if err := store.RecordShare(legacy, history.Link{}); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordShare(testFile(), history.Link{ID: "unsafe/link", SampleSHA256: strings.Repeat("a", 64)}); err == nil {
		t.Fatal("unsafe link key was accepted")
	}
	if err := store.RecordShare(testFile(), history.Link{ID: "missing-hash"}); err == nil {
		t.Fatal("incomplete link was accepted")
	}
}

func TestRemountMovesHistoryWithoutOverwritingAnotherItem(t *testing.T) {
	path := filepath.Join(t.TempDir(), "history.json")
	store := open(t, path)
	file := testFile()
	file.Limits.MaxRequests = 3
	link := testLink("original-link")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	id := record(t, store, file, connection(1, 0, 100, history.Completed))
	if _, err := store.CreateGroup("Removable drive", store.Files()); err != nil {
		t.Fatal(err)
	}
	original := store.Files()[0].Membership
	moved := file
	moved.Path = filepath.Join(t.TempDir(), file.Name)
	if err := store.RecordShare(moved, testLink("other-link")); err != nil {
		t.Fatal(err)
	}
	if err := store.RefreshSource(file.Path, moved); err == nil || len(store.Files()) != 2 {
		t.Fatal("remount overwrote an existing item")
	}
	if err := store.Remove(moved.Path); err != nil {
		t.Fatal(err)
	}
	if err := store.RefreshSource(file.Path, moved); err != nil {
		t.Fatal(err)
	}
	reopened := open(t, path)
	row, ok := reopened.Lookup(moved.Path)
	if row.Membership != original {
		t.Fatalf("remount changed membership from %+v to %+v", original, row.Membership)
	}
	if !ok || len(reopened.Files()) != 1 || row.Link != link || !row.File.SharedAt.Equal(file.SharedAt) || row.UsedRequests != 1 {
		t.Fatalf("moved share: %+v", row)
	}
	if downloads := reopened.Downloads(moved.Path); len(downloads) != 1 || downloads[0].ID != id || downloads[0].File.Path != moved.Path {
		t.Fatalf("moved downloads: %+v", downloads)
	}
}

func TestLateSingleUseCompletionDoesNotAffectReenabledLink(t *testing.T) {
	store := open(t, "")
	file := testFile()
	file.Limits.MaxRequests = 1
	link := testLink("once")
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	a := connection(1, 0, 100, history.Completed)
	id, err := store.Begin(file, startOf(a))
	if err != nil {
		t.Fatal(err)
	}
	if err := store.RecordShare(file, link); err != nil {
		t.Fatal(err)
	}
	if err := store.Finish(id, file, a); err != nil {
		t.Fatal(err)
	}
	if row := store.Files()[0]; row.Link != link || row.UsedRequests != 0 || row.Completed != 1 {
		t.Fatalf("old transfer consumed the new allowance: %+v", row)
	}
}

func TestOpenRejectsMalformedPersistedLinkState(t *testing.T) {
	cases := []struct {
		name string
		json string
	}{
		{
			name: "relative source path",
			json: `{"relative":{"file":{"path":"relative","size":1},"link":{"id":"safe","sampleSHA256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}}}`,
		},
		{
			name: "invalid sample",
			json: `{"/absolute":{"file":{"path":"/absolute","size":1},"link":{"id":"safe","sampleSHA256":"not-a-sha"}}}`,
		},
		{
			name: "count above limit",
			json: `{"/absolute":{"file":{"path":"/absolute","limits":{"maxRequests":1}},"usedRequests":2}}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "history.json")
			if err := os.WriteFile(path, []byte(tc.json), 0600); err != nil {
				t.Fatal(err)
			}
			if _, err := history.Open(path); err == nil {
				t.Fatal("malformed history was accepted")
			}
		})
	}
}
