package share

import (
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"hakolink/internal/history"
	"hakolink/internal/lan"
)

func persistentHandlerServer(t *testing.T) (*Server, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "history.json")
	store, err := history.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	return &Server{
		addresses: []lan.Address{lan.Loopback()}, port: 8000, store: store,
		files: make(map[string]*sharedFile), byKey: make(map[string]*sharedFile), byPath: make(map[string]*sharedFile),
	}, path
}

func TestImportGroupFilePublishesNewSelection(t *testing.T) {
	s := handlerServer(t)
	path := filepath.Join(t.TempDir(), "new.txt")
	if err := os.WriteFile(path, []byte("new source"), 0600); err != nil {
		t.Fatal(err)
	}
	target, err := s.store.CreateGroup("Target", nil)
	if err != nil {
		t.Fatal(err)
	}
	before := s.store.Revision()
	if err := s.ImportGroupFile(target, path, nil, history.ShareLimits{MaxRequests: 2}); err != nil {
		t.Fatal(err)
	}
	row, ok := s.store.Lookup(path)
	if !ok || row.Membership.GroupID != target.ID || row.Membership.EntryKey == "" || !row.Link.Enabled || row.File.Limits.MaxRequests != 2 {
		t.Fatalf("new group file = %+v, %v", row, ok)
	}
	if s.store.Revision() != before+1 || len(s.Snapshot()) != 1 || s.Snapshot()[0].ID != row.Link.ID {
		t.Fatalf("new publication state: revision=%d snapshot=%+v", s.store.Revision(), s.Snapshot())
	}
}

func TestImportGroupFileRejectsDuplicateAndSkipsSameTarget(t *testing.T) {
	s := handlerServer(t)
	path, published := addFile(t, s, "duplicate.txt", []byte("duplicate"))
	target, err := s.store.CreateGroup("Target", []history.Summary{summaryForPath(t, s, path)})
	if err != nil {
		t.Fatal(err)
	}
	saved := summaryForPath(t, s, path)
	revision := s.store.Revision()
	if err := s.ImportGroupFile(target, path, &saved, history.ShareLimits{MaxRequests: 99}); err != nil {
		t.Fatal(err)
	}
	got := summaryForPath(t, s, path)
	if s.store.Revision() != revision || got != saved {
		t.Fatalf("same-target import wrote or changed state: revision=%d row=%+v saved=%+v", s.store.Revision(), got, saved)
	}

	if err := s.ImportGroupFile(target, path, nil, history.ShareLimits{}); err == nil {
		t.Fatalf("duplicate without a saved row = %v", err)
	}
	if got := summaryForPath(t, s, path); got.Link.ID != published.ID || got.Membership.GroupID != target.ID {
		t.Fatalf("duplicate changed current row: %+v", got)
	}
	if err := s.ImportGroupFile(history.Group{}, path, nil, history.ShareLimits{}); err == nil {
		t.Fatal("zero target was accepted")
	}
}

func TestImportGroupFileMovesAcrossGroupsWithoutRepublishing(t *testing.T) {
	s := handlerServer(t)
	path, published := addLimitedFile(t, s, "move.txt", []byte("move me"), history.ShareLimits{LifetimeHours: 3, MaxRequests: 3})
	if got := request(s, "GET", published.LinkPath, nil); got.Code != 200 {
		t.Fatal(got.Code)
	}
	from, err := s.store.CreateGroup("From", []history.Summary{summaryForPath(t, s, path)})
	if err != nil {
		t.Fatal(err)
	}
	to, err := s.store.CreateGroup("To", nil)
	if err != nil {
		t.Fatal(err)
	}
	before := summaryForPath(t, s, path)
	downloads := s.store.Downloads(path)
	if err := s.ImportGroupFile(to, path, &before, history.ShareLimits{}); err != nil {
		t.Fatal(err)
	}
	after := summaryForPath(t, s, path)
	if after.Membership.GroupID != to.ID || after.Membership.EntryKey == before.Membership.EntryKey {
		t.Fatalf("destination membership = %+v, before=%+v", after.Membership, before.Membership)
	}
	if after.File != before.File || after.Link != before.Link || after.UsedRequests != before.UsedRequests ||
		after.Completed != before.Completed || after.BytesSent != before.BytesSent || len(s.store.Downloads(path)) != len(downloads) {
		t.Fatalf("existing publication changed: before=%+v after=%+v", before, after)
	}
	if len(s.Snapshot()) != 1 || s.Snapshot()[0].ID != published.ID {
		t.Fatalf("live link was republished: %+v", s.Snapshot())
	}
	if from.ID == after.Membership.GroupID {
		t.Fatal("cross-group move stayed in the source group")
	}
}

func TestImportGroupFilePreservesDisabledAndInFlightState(t *testing.T) {
	s := handlerServer(t)
	activePath, active := addLimitedFile(t, s, "active.txt", []byte("active"), history.ShareLimits{MaxRequests: 1})
	closedPath, closed := addFile(t, s, "closed.txt", []byte("closed"))
	if err := s.Revoke(closed.ID); err != nil {
		t.Fatal(err)
	}
	from, err := s.store.CreateGroup("From", []history.Summary{summaryForPath(t, s, activePath), summaryForPath(t, s, closedPath)})
	if err != nil {
		t.Fatal(err)
	}
	to, err := s.store.CreateGroup("To", nil)
	if err != nil {
		t.Fatal(err)
	}

	start := history.Attempt{IP: "192.0.2.1", UserAgent: "test", StartedAt: time.Now(), Offset: 0, TotalBytes: uint64(len("active"))}
	id, err := s.store.Begin(active.File, start)
	if err != nil {
		t.Fatal(err)
	}
	activeBefore := summaryForPath(t, s, activePath)
	closedBefore := summaryForPath(t, s, closedPath)
	if activeBefore.UsedRequests != 1 || !closedBefore.HasRequests && closedBefore.Link.Enabled {
		t.Fatalf("preconditions: active=%+v closed=%+v", activeBefore, closedBefore)
	}
	if err := s.ImportGroupFile(to, activePath, &activeBefore, history.ShareLimits{}); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportGroupFile(to, closedPath, &closedBefore, history.ShareLimits{}); err != nil {
		t.Fatal(err)
	}
	activeAfter := summaryForPath(t, s, activePath)
	closedAfter := summaryForPath(t, s, closedPath)
	if activeAfter.Link != activeBefore.Link || activeAfter.File != activeBefore.File || activeAfter.UsedRequests != 1 || activeAfter.Membership.GroupID != to.ID {
		t.Fatalf("active move changed state: before=%+v after=%+v", activeBefore, activeAfter)
	}
	if closedAfter.Link != closedBefore.Link || closedAfter.File != closedBefore.File || closedAfter.Membership.GroupID != to.ID || closedAfter.Link.Enabled {
		t.Fatalf("closed move changed state: before=%+v after=%+v", closedBefore, closedAfter)
	}
	if err := s.store.Finish(id, active.File, history.Attempt{
		IP: start.IP, UserAgent: start.UserAgent, StartedAt: start.StartedAt, EndedAt: time.Now(), Offset: 0,
		TotalBytes: start.TotalBytes, Status: history.Interrupted,
	}); err != nil {
		t.Fatal(err)
	}
	if got := summaryForPath(t, s, activePath); got.UsedRequests != 0 || !got.Link.Enabled || got.Membership.GroupID != to.ID {
		t.Fatalf("in-flight reservation was not preserved/refunded: %+v", got)
	}
	_ = from
}

func TestImportGroupFileRejectsStaleSourceAndDestination(t *testing.T) {
	s := handlerServer(t)
	path, published := addFile(t, s, "stale.txt", []byte("original"))
	from, err := s.store.CreateGroup("From", []history.Summary{summaryForPath(t, s, path)})
	if err != nil {
		t.Fatal(err)
	}
	to, err := s.store.CreateGroup("To", nil)
	if err != nil {
		t.Fatal(err)
	}
	saved := summaryForPath(t, s, path)
	if err := os.WriteFile(path, []byte("replaced"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, saved.File.ModifiedAt, saved.File.ModifiedAt); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportGroupFile(to, path, &saved, history.ShareLimits{}); err == nil {
		t.Fatalf("replaced source accepted: %v", err)
	}
	if got := summaryForPath(t, s, path); got.Membership != saved.Membership || got.Link.ID != published.ID {
		t.Fatalf("source failure changed row: %+v", got)
	}

	if err := s.store.RenameGroup(to.ID, "Renamed"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, saved.File.ModifiedAt, saved.File.ModifiedAt); err != nil {
		t.Fatal(err)
	}
	before := s.store.Revision()
	if err := s.ImportGroupFile(to, path, &saved, history.ShareLimits{}); err == nil {
		t.Fatal("stale destination accepted")
	}
	if s.store.Revision() != before || summaryForPath(t, s, path).Membership != saved.Membership {
		t.Fatal("stale destination changed history")
	}

	other, err := s.store.CreateGroup("Other", nil)
	if err != nil {
		t.Fatal(err)
	}
	current := summaryForPath(t, s, path)
	if err := s.store.MoveFiles([]history.Summary{current}, other.ID); err != nil {
		t.Fatal(err)
	}
	validTarget, err := s.store.CreateGroup("Valid target", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ImportGroupFile(validTarget, path, &saved, history.ShareLimits{}); err == nil {
		t.Fatal("stale saved membership accepted")
	}
	if got := summaryForPath(t, s, path); got.Membership.GroupID != other.ID {
		t.Fatalf("stale saved operation changed membership: %+v", got)
	}
	_ = from
}

func TestImportGroupFileSaveFailureAndStoppedServerLeaveNoLiveShare(t *testing.T) {
	s, historyPath := persistentHandlerServer(t)
	path := filepath.Join(t.TempDir(), "save-failure.txt")
	if err := os.WriteFile(path, []byte("save failure"), 0600); err != nil {
		t.Fatal(err)
	}
	target, err := s.store.CreateGroup("Target", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(historyPath, historyPath+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(historyPath, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.ImportGroupFile(target, path, nil, history.ShareLimits{}); err == nil {
		t.Fatal("save failure unexpectedly succeeded")
	}
	if len(s.Snapshot()) != 0 || len(s.store.Files()) != 0 {
		t.Fatalf("save failure leaked state: live=%+v history=%+v", s.Snapshot(), s.store.Files())
	}
	if err := os.Remove(historyPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(historyPath+".saved", historyPath); err != nil {
		t.Fatal(err)
	}

	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	if err := s.ImportGroupFile(target, path, nil, history.ShareLimits{}); !errors.Is(err, net.ErrClosed) {
		t.Fatalf("stopped server = %v", err)
	}
}
