package share

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"hakolink/internal/history"
)

type groupLinkFixture struct {
	path   string
	direct Share
	group  history.Group
	member history.Summary
}

func newGroupLinkFixture(t *testing.T, limits history.ShareLimits, data []byte) (*Server, groupLinkFixture) {
	t.Helper()
	s := handlerServer(t)
	path, direct := addLimitedFile(t, s, "group-link.bin", data, limits)
	group := openTestGroup(t, s, "Group link", s.store.Files())
	member := summaryForPath(t, s, path)
	if group.Link.Key == "" || !group.Link.Enabled || member.Membership.EntryKey == "" {
		t.Fatalf("opened group link fixture = group %+v, member %+v", group, member)
	}
	return s, groupLinkFixture{path: path, direct: direct, group: group, member: member}
}

func groupMemberPath(group history.Group, member history.Summary) string {
	return "/g/" + group.Link.Key + "/files/" + member.Membership.EntryKey
}

// Pause after the source has been verified. A change made before the initial
// URL lookup would only test resolution, missing the final admission check.
func (f groupLinkFixture) beforeAdmission(t *testing.T, s *Server, r *http.Request, edit func()) *httptest.ResponseRecorder {
	t.Helper()
	out := httptest.NewRecorder()
	paused := false
	s.serveHTTP(pausedDownloadHeaders{ResponseWriter: out, beforeBegin: true, pause: sync.OnceFunc(func() {
		s.mu.Lock()
		file := s.files[f.direct.ID]
		pinned := file != nil && file.file != nil && file.refs > 1 && len(file.active) == 0
		s.mu.Unlock()
		if !pinned {
			t.Fatal("expected a verified source before download admission")
		}
		paused = true
		edit()
	})}, r)
	if !paused {
		t.Fatal("request did not reach the admission check")
	}
	return out
}

func assertNoGroupDownload(t *testing.T, s *Server, fixture groupLinkFixture) {
	t.Helper()
	row := summaryForPath(t, s, fixture.path)
	if row.UsedRequests != 0 || row.Completed != 0 || row.BytesSent != 0 {
		t.Fatalf("group request changed counters without admission: %+v", row)
	}
	if downloads := s.store.Downloads(fixture.path); len(downloads) != 0 {
		t.Fatalf("group request created download history without admission: %+v", downloads)
	}
}

func TestGroupMemberAdmissionRechecksGroupAndMembership(t *testing.T) {
	for _, limits := range []struct {
		name  string
		value history.ShareLimits
	}{
		{name: "limited", value: history.ShareLimits{MaxRequests: 1}},
		{name: "unlimited", value: history.ShareLimits{}},
	} {
		for _, operation := range []struct {
			name string
			edit func(t *testing.T, s *Server, fixture groupLinkFixture)
		}{
			{
				name: "close",
				edit: func(t *testing.T, s *Server, fixture groupLinkFixture) {
					if _, err := s.SetGroupLink(fixture.group.ID, false); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "move",
				edit: func(t *testing.T, s *Server, fixture groupLinkFixture) {
					other, err := s.store.CreateGroup("Other", nil)
					if err != nil {
						t.Fatal(err)
					}
					member := summaryForPath(t, s, fixture.path)
					if err := s.store.MoveFiles([]history.Summary{member}, other.ID); err != nil {
						t.Fatal(err)
					}
				},
			},
			{
				name: "dissolve",
				edit: func(t *testing.T, s *Server, fixture groupLinkFixture) {
					if err := s.store.DissolveGroup(fixture.group.ID); err != nil {
						t.Fatal(err)
					}
				},
			},
		} {
			t.Run(limits.name+"/"+operation.name, func(t *testing.T) {
				s, fixture := newGroupLinkFixture(t, limits.value, []byte("group member"))

				r := httptest.NewRequest(http.MethodGet, groupMemberPath(fixture.group, fixture.member), nil)
				out := fixture.beforeAdmission(t, s, r, func() { operation.edit(t, s, fixture) })

				if out.Code != http.StatusNotFound || bytes.Contains(out.Body.Bytes(), []byte("group member")) {
					t.Fatalf("stale group member response = %d %q", out.Code, out.Body)
				}
				assertNoGroupDownload(t, s, fixture)
			})
		}
	}
}

func TestGroupMemberAdmissionRechecksHeadAndConditional(t *testing.T) {
	for _, tc := range []struct {
		name    string
		method  string
		headers map[string]string
	}{
		{name: "head", method: http.MethodHead},
		{name: "conditional", method: http.MethodGet, headers: map[string]string{"If-Modified-Since": ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, fixture := newGroupLinkFixture(t, history.ShareLimits{}, []byte("group member"))

			r := httptest.NewRequest(tc.method, groupMemberPath(fixture.group, fixture.member), nil)
			for key, value := range tc.headers {
				if key == "If-Modified-Since" {
					value = fixture.member.File.ModifiedAt.UTC().Format(http.TimeFormat)
				}
				r.Header.Set(key, value)
			}
			out := fixture.beforeAdmission(t, s, r, func() {
				if _, err := s.SetGroupLink(fixture.group.ID, false); err != nil {
					t.Fatal(err)
				}
			})

			if out.Code != http.StatusNotFound || bytes.Contains(out.Body.Bytes(), []byte("group member")) ||
				out.Header().Get("Content-Disposition") != "" || out.Header().Get("Last-Modified") != "" {
				t.Fatalf("stale %s response = %d %q", tc.name, out.Code, out.Body)
			}
			assertNoGroupDownload(t, s, fixture)
		})
	}
}

func TestAdmittedGroupMemberFinishesAfterGroupClose(t *testing.T) {
	data := bytes.Repeat([]byte("group member"), 1<<12)
	s, fixture := newGroupLinkFixture(t, history.ShareLimits{MaxRequests: 1}, data)

	member := groupMemberPath(fixture.group, fixture.member)
	pause := sync.OnceFunc(func() {
		if busy := request(s, http.MethodGet, fixture.direct.LinkPath, nil); busy.Code != http.StatusConflict {
			t.Fatalf("concurrent direct request = %d", busy.Code)
		}
		if _, err := s.SetGroupLink(fixture.group.ID, false); err != nil {
			t.Fatal(err)
		}
		if row := s.Snapshot(); len(row) != 1 || row[0].Completed != 0 || row[0].UsedRequests != 0 || len(row[0].Active) != 1 {
			t.Fatalf("admitted group member was not reserved before close: %+v", row)
		}
	})
	out := httptest.NewRecorder()
	s.serveHTTP(pausedDownloadHeaders{ResponseWriter: out, pause: pause}, httptest.NewRequest(http.MethodGet, member, nil))

	if out.Code != http.StatusOK || !bytes.Equal(out.Body.Bytes(), data) {
		t.Fatalf("accepted group member response = %d, %d bytes", out.Code, out.Body.Len())
	}
	row := summaryForPath(t, s, fixture.path)
	if row.Completed != 1 || row.UsedRequests != 1 || len(s.store.Downloads(fixture.path)) != 1 {
		t.Fatalf("accepted group member history = %+v, downloads = %+v", row, s.store.Downloads(fixture.path))
	}
}

func TestGroupAndDirectRoutesShareSingleUseAdmission(t *testing.T) {
	data := []byte("one group download")
	s, fixture := newGroupLinkFixture(t, history.ShareLimits{MaxRequests: 1}, data)

	r := httptest.NewRequest(http.MethodGet, groupMemberPath(fixture.group, fixture.member), nil)
	groupOut := fixture.beforeAdmission(t, s, r, func() {
		directOut := request(s, http.MethodGet, fixture.direct.LinkPath, nil)
		if directOut.Code != http.StatusOK || !bytes.Equal(directOut.Body.Bytes(), data) {
			t.Fatalf("direct route response = %d %q", directOut.Code, directOut.Body)
		}
	})
	if groupOut.Code != http.StatusNotFound || bytes.Contains(groupOut.Body.Bytes(), data) {
		t.Fatalf("late group route response = %d %q", groupOut.Code, groupOut.Body)
	}
	row := summaryForPath(t, s, fixture.path)
	if row.UsedRequests != 1 || row.Completed != 1 {
		t.Fatalf("single-use counters after interleaving = %+v", row)
	}
	downloads := s.store.Downloads(fixture.path)
	if len(downloads) != 1 || len(downloads[0].Attempts) != 1 || downloads[0].Attempts[0].Status != history.Completed {
		t.Fatalf("single-use history after interleaving = %+v", downloads)
	}
}

func TestGroupAndDirectRaceForFinalRequest(t *testing.T) {
	s, fixture := newGroupLinkFixture(t, history.ShareLimits{MaxRequests: 2}, []byte("shared"))
	if got := request(s, http.MethodGet, fixture.direct.LinkPath, nil); got.Code != http.StatusOK {
		t.Fatal(got.Code)
	}
	start := make(chan struct{})
	results := make(chan int, 2)
	for _, path := range []string{fixture.direct.LinkPath, groupMemberPath(fixture.group, fixture.member)} {
		go func() {
			<-start
			results <- request(s, http.MethodGet, path, nil).Code
		}()
	}
	close(start)
	a, b := <-results, <-results
	if min(a, b) != http.StatusOK || max(a, b) != http.StatusNotFound {
		t.Fatalf("direct and group statuses = %d, %d", a, b)
	}
	if row := summaryForPath(t, s, fixture.path); row.UsedRequests != 2 || row.Completed != 2 || len(s.store.Downloads(fixture.path)) != 2 {
		t.Fatalf("inconsistent accounting for the final request: %+v", row)
	}
}

func TestGroupMemberInterruptedSingleUseRetryMatchesDirectRoute(t *testing.T) {
	data := bytes.Repeat([]byte("retry group"), 1<<12)
	s, fixture := newGroupLinkFixture(t, history.ShareLimits{MaxRequests: 1}, data)

	s.serveHTTP(interruptedWriter{httptest.NewRecorder()}, httptest.NewRequest(http.MethodGet, groupMemberPath(fixture.group, fixture.member), nil))
	row := summaryForPath(t, s, fixture.path)
	if row.UsedRequests != 0 || row.Completed != 0 {
		t.Fatalf("interrupted group request consumed single-use allowance: %+v", row)
	}
	downloads := s.store.Downloads(fixture.path)
	if len(downloads) != 1 || len(downloads[0].Attempts) != 1 || downloads[0].Attempts[0].Status != history.Interrupted {
		t.Fatalf("interrupted group history = %+v", downloads)
	}

	retry := request(s, http.MethodGet, fixture.direct.LinkPath, nil)
	if retry.Code != http.StatusOK || !bytes.Equal(retry.Body.Bytes(), data) {
		t.Fatalf("direct retry response = %d, %d bytes", retry.Code, retry.Body.Len())
	}
	if got := request(s, http.MethodGet, groupMemberPath(fixture.group, fixture.member), nil); got.Code != http.StatusNotFound {
		t.Fatalf("group member after completed retry = %d", got.Code)
	}
	if got := request(s, http.MethodGet, fixture.direct.LinkPath, nil); got.Code != http.StatusNotFound {
		t.Fatalf("direct link after completed retry = %d", got.Code)
	}
	downloads = s.store.Downloads(fixture.path)
	if len(downloads) != 2 {
		t.Fatalf("single-use retry history = %+v", downloads)
	}
	var interrupted, completed int
	for _, download := range downloads {
		if len(download.Attempts) != 1 {
			t.Fatalf("single-use retry duplicated an attempt: %+v", downloads)
		}
		switch download.Attempts[0].Status {
		case history.Interrupted:
			interrupted++
		case history.Completed:
			completed++
		}
	}
	if interrupted != 1 || completed != 1 {
		t.Fatalf("single-use retry history = %+v", downloads)
	}
}
