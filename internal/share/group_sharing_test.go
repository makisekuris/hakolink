package share

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"hakolink/internal/history"
)

func TestSetGroupSharingSkipsEnabledMembersAndChangesOnlyClosedOnes(t *testing.T) {
	s := handlerServer(t)
	firstPath, first := addLimitedFile(t, s, "first.txt", []byte("first"), history.ShareLimits{
		LifetimeHours: 2, MaxRequests: 3,
	})
	secondPath, second := addLimitedFile(t, s, "second.txt", []byte("second"), history.ShareLimits{
		LifetimeHours: 2, MaxRequests: 3,
	})
	for _, link := range []Share{first, second} {
		if out := request(s, "GET", link.LinkPath, nil); out.Code != http.StatusOK {
			t.Fatal(out.Code)
		}
	}
	if err := s.Revoke(second.ID); err != nil {
		t.Fatal(err)
	}
	firstBefore := summaryForPath(t, s, firstPath)
	secondBefore := summaryForPath(t, s, secondPath)
	group, err := s.store.CreateGroup("Project", []history.Summary{firstBefore, secondBefore})
	if err != nil {
		t.Fatal(err)
	}

	results := s.SetGroupSharing(group.ID, true, []history.Summary{
		summaryForPath(t, s, firstPath), summaryForPath(t, s, secondPath),
	})
	if len(results) != 2 || results[0].Changed || results[0].Err != nil ||
		!results[1].Changed || results[1].Err != nil {
		t.Fatalf("mixed enable result = %+v", results)
	}
	firstAfter := summaryForPath(t, s, firstPath)
	secondAfter := summaryForPath(t, s, secondPath)
	if !firstAfter.File.SharedAt.Equal(firstBefore.File.SharedAt) ||
		firstAfter.UsedRequests != firstBefore.UsedRequests {
		t.Fatalf("enabled member was renewed: before %+v after %+v", firstBefore, firstAfter)
	}
	if secondAfter.UsedRequests != 0 || !secondAfter.Link.Enabled || secondAfter.Link.ID != secondBefore.Link.ID ||
		!secondAfter.File.SharedAt.After(secondBefore.File.SharedAt) || len(s.store.Downloads(secondPath)) != 1 {
		t.Fatalf("closed member did not reopen: %+v", secondAfter)
	}

	again := s.SetGroupSharing(group.ID, true, []history.Summary{
		firstAfter, secondAfter,
	})
	if again[0].Changed || again[1].Changed || again[0].Err != nil || again[1].Err != nil {
		t.Fatalf("idempotent enable result = %+v", again)
	}

	off := s.SetGroupSharing(group.ID, false, []history.Summary{firstAfter, secondAfter})
	if !off[0].Changed || !off[1].Changed || off[0].Err != nil || off[1].Err != nil {
		t.Fatalf("disable result = %+v", off)
	}
	offAgain := s.SetGroupSharing(group.ID, false, []history.Summary{
		summaryForPath(t, s, firstPath), summaryForPath(t, s, secondPath),
	})
	if offAgain[0].Changed || offAgain[1].Changed || offAgain[0].Err != nil || offAgain[1].Err != nil {
		t.Fatalf("idempotent disable result = %+v", offAgain)
	}
}

func TestSetGroupSharingRejectsMovedMemberWithoutPublishing(t *testing.T) {
	s := handlerServer(t)
	path, link := addFile(t, s, "stale.txt", []byte("stale"))
	row := summaryForPath(t, s, path)
	first, err := s.store.CreateGroup("First", []history.Summary{row})
	if err != nil {
		t.Fatal(err)
	}
	second, err := s.store.CreateGroup("Second", nil)
	if err != nil {
		t.Fatal(err)
	}
	row = summaryForPath(t, s, path)
	if err := s.store.MoveFiles([]history.Summary{row}, second.ID); err != nil {
		t.Fatal(err)
	}
	results := s.SetGroupSharing(first.ID, false, []history.Summary{row})
	if len(results) != 1 || !errors.Is(results[0].Err, history.ErrGroupMemberChanged) {
		t.Fatalf("stale result = %+v", results)
	}
	if got := request(s, "GET", link.LinkPath, nil); got.Code != 200 {
		t.Fatalf("stale operation changed direct link: %d", got.Code)
	}
}

func TestSetGroupSharingTreatsWaitingSourceAsEnabled(t *testing.T) {
	s := handlerServer(t)
	path, link := addFile(t, s, "waiting.txt", []byte("waiting"))
	row := summaryForPath(t, s, path)
	group, err := s.store.CreateGroup("Drive", []history.Summary{row})
	if err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	s.files[link.ID].share.Source = SourceStatus{Kind: SourceWaiting, Err: errors.New("drive")}
	s.mu.Unlock()
	before := summaryForPath(t, s, path)
	results := s.SetGroupSharing(group.ID, true, []history.Summary{before})
	if len(results) != 1 || results[0].Changed || results[0].Err != nil {
		t.Fatalf("waiting source result = %+v", results)
	}
	after := summaryForPath(t, s, path)
	if !after.File.SharedAt.Equal(before.File.SharedAt) {
		t.Fatal("waiting source was renewed")
	}
	if status := s.Snapshot()[0].Source.Kind; status != SourceWaiting {
		t.Fatalf("waiting member was probed: %v", status)
	}
	off := s.SetGroupSharing(group.ID, false, []history.Summary{before})
	s.CheckSources()
	if !off[0].Changed || off[0].Err != nil || len(s.Snapshot()) != 0 || summaryForPath(t, s, path).Link.Enabled {
		t.Fatalf("group off did not cancel pending recovery: %+v", off)
	}
}

func TestGroupCloseAllowsAdmittedDownloadToFinish(t *testing.T) {
	s := handlerServer(t)
	path, link := addLimitedFile(t, s, "track.txt", []byte("complete"), history.ShareLimits{MaxRequests: 1})
	g, err := s.store.CreateGroup("Downloads", s.store.Files())
	if err != nil {
		t.Fatal(err)
	}
	snapshot := s.store.Files()
	out := httptest.NewRecorder()
	s.serveHTTP(headerObserver{out, func() {
		result := s.SetGroupSharing(g.ID, false, snapshot)
		if !result[0].Changed || result[0].Err != nil || request(s, "GET", link.LinkPath, nil).Code != http.StatusNotFound {
			t.Fatalf("batch failed to stop new requests: %+v", result)
		}
	}}, httptest.NewRequest("GET", link.LinkPath, nil))
	row := summaryForPath(t, s, path)
	if out.Body.String() != "complete" || row.Link.Enabled || row.Completed != 1 || row.UsedRequests != 1 {
		t.Fatalf("accepted response %q, saved state %+v", out.Body, row)
	}
}

func TestGroupReopensExpiredAndLegacyMembers(t *testing.T) {
	s := handlerServer(t)
	path, first := addLimitedFile(t, s, "expired", []byte("expired"), history.ShareLimits{LifetimeHours: 1})
	_, old := addFile(t, s, "legacy", []byte("legacy"))
	for _, f := range []Share{first, old} {
		if err := s.Revoke(f.ID); err != nil {
			t.Fatal(err)
		}
	}
	legacy := old.File
	legacy.CreatedAt, legacy.Identity = time.Time{}, ""
	if err := s.store.RecordShare(legacy, history.Link{}); err != nil {
		t.Fatal(err)
	}
	expired := summaryForPath(t, s, path)
	expired.File.SharedAt = time.Now().Add(-2 * time.Hour)
	if err := s.store.RecordShare(expired.File, expired.Link); err != nil {
		t.Fatal(err)
	}
	g, err := s.store.CreateGroup("Archives", s.store.Files())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range s.SetGroupSharing(g.ID, true, s.store.Files()) {
		fresh := summaryForPath(t, s, r.Member.File.Path)
		if !r.Changed || r.Err != nil || fresh.Membership != r.Member.Membership || !fresh.Link.Enabled || !fresh.File.SharedAt.After(r.Member.File.SharedAt) {
			t.Fatalf("reopening %q: %+v, %+v", r.Member.File.Name, r, fresh)
		}
	}
	if got := request(s, "GET", first.LinkPath, nil); got.Code != http.StatusOK {
		t.Fatal(got.Code)
	}
}

func TestGroupSwitchPersistsAcrossRestarts(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	s := launchWithHistory(t, target)
	_, first := addFile(t, s, "first.txt", []byte("first"))
	_, second := addFile(t, s, "second.txt", []byte("second"))
	g, err := s.store.CreateGroup("Files", s.store.Files())
	if err != nil {
		t.Fatal(err)
	}
	for _, enable := range []bool{false, true} {
		results := s.SetGroupSharing(g.ID, enable, s.store.Files())
		if len(results) != 2 || !results[0].Changed || !results[1].Changed {
			t.Fatalf("switch to %t: %+v", enable, results)
		}
		s = restartServer(t, s, target)
		s.inFlight.Wait()
		for _, old := range []Share{first, second} {
			row := summaryForPath(t, s, old.Path)
			if row.Membership.GroupID != g.ID || row.Link.Enabled != enable || (len(s.Links(old.LinkPath)) == 1) != enable {
				t.Fatalf("switch to %t after restart: %+v", enable, row)
			}
		}
	}
}

func TestSetGroupSharingReturnsPerMemberFailuresAndHonorsStop(t *testing.T) {
	s := handlerServer(t)
	path, _ := addFile(t, s, "one.txt", []byte("one"))
	row := summaryForPath(t, s, path)
	group, err := s.store.CreateGroup("Batch", []history.Summary{row})
	if err != nil {
		t.Fatal(err)
	}
	row = summaryForPath(t, s, path)
	invalid := row
	invalid.File.Path = row.File.Path + "-missing"
	results := s.SetGroupSharing(group.ID, true, []history.Summary{row, invalid})
	if len(results) != 2 || results[0].Err != nil || !errors.Is(results[1].Err, history.ErrGroupMemberChanged) {
		t.Fatalf("per-member result = %+v", results)
	}
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	stopped := s.SetGroupSharing(group.ID, false, []history.Summary{summaryForPath(t, s, path)})
	if len(stopped) != 1 || !errors.Is(stopped[0].Err, net.ErrClosed) {
		t.Fatalf("stopped result = %+v", stopped)
	}
}
