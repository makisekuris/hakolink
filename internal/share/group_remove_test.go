package share

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"hakolink/internal/history"
)

func TestRemoveGroupDeletesMembersAndPreservesSources(t *testing.T) {
	s := handlerServer(t)
	firstPath, first := addFile(t, s, "first.txt", []byte("first"))
	secondPath, second := addFile(t, s, "second.txt", []byte("second"))
	otherPath, other := addFile(t, s, "other.txt", []byte("other"))
	group, err := s.store.CreateGroup("Temporary", []history.Summary{
		summaryForPath(t, s, firstPath), summaryForPath(t, s, secondPath),
	})
	if err != nil {
		t.Fatal(err)
	}
	members := []history.Summary{
		summaryForPath(t, s, firstPath), summaryForPath(t, s, secondPath),
	}
	page := GroupLinkPath(group)
	firstMember := groupMemberPath(group, members[0])
	if got := request(s, http.MethodGet, firstMember, nil); got.Code != http.StatusOK || got.Body.String() != "first" {
		t.Fatalf("member download before removal = %d %q", got.Code, got.Body)
	}
	if len(s.store.Downloads(firstPath)) != 1 {
		t.Fatal("member download was not recorded before removal")
	}

	if err := s.RemoveGroup(group, members); err != nil {
		t.Fatal(err)
	}
	if rows := s.Snapshot(); len(rows) != 1 || rows[0].ID != other.ID {
		t.Fatalf("live shares after group removal = %+v", rows)
	}
	if catalog := s.store.Catalog(); len(catalog.Groups) != 0 || len(catalog.Files) != 1 || catalog.Files[0].File.Path != otherPath {
		t.Fatalf("history after group removal = %+v", catalog)
	}
	for _, path := range []string{firstPath, secondPath} {
		if _, ok := s.store.Lookup(path); ok || len(s.store.Downloads(path)) != 0 {
			t.Fatalf("removed history remains for %q", path)
		}
	}
	for _, link := range []string{page, first.LinkPath, second.LinkPath, firstMember,
		groupMemberPath(group, members[1])} {
		if len(s.Links(link)) != 0 || request(s, http.MethodGet, link, nil).Code != http.StatusNotFound {
			t.Fatalf("removed link remains usable: %s", link)
		}
	}
	if got := request(s, http.MethodGet, other.LinkPath, nil); got.Code != http.StatusOK || got.Body.String() != "other" {
		t.Fatalf("unrelated share after group removal = %d %q", got.Code, got.Body)
	}
	for path, want := range map[string]string{firstPath: "first", secondPath: "second", otherPath: "other"} {
		data, err := os.ReadFile(path)
		if err != nil || string(data) != want {
			t.Fatalf("source %q after group removal = %q, %v", path, data, err)
		}
	}
}

func TestRemoveGroupLetsAcceptedDownloadFinishWithoutHistory(t *testing.T) {
	for _, tc := range []struct {
		name      string
		keepGroup bool
	}{{"entire group", false}, {"selected members", true}} {
		t.Run(tc.name, func(t *testing.T) {
			data := bytes.Repeat([]byte("group member"), 1<<12)
			s, f := newGroupLinkFixture(t, history.ShareLimits{}, data)
			memberPath := groupMemberPath(f.group, f.member)
			out := httptest.NewRecorder()
			var removeErr error
			onHeaders := sync.OnceFunc(func() {
				members := []history.Summary{f.member}
				if tc.keepGroup {
					removeErr = s.RemoveFiles(members)
				} else {
					removeErr = s.RemoveGroup(f.group, members)
				}
			})
			s.serveHTTP(headerObserver{ResponseRecorder: out, observe: onHeaders}, httptest.NewRequest(http.MethodGet, memberPath, nil))
			if removeErr != nil {
				t.Fatal(removeErr)
			}
			if out.Code != http.StatusOK || !bytes.Equal(out.Body.Bytes(), data) {
				t.Fatalf("accepted member response after removal = %d, %d bytes", out.Code, out.Body.Len())
			}
			if got := s.store.Catalog(); (len(got.Groups) == 1) != tc.keepGroup || len(got.Files) != 0 || len(s.store.Downloads(f.path)) != 0 || len(s.Snapshot()) != 0 {
				t.Fatalf("unexpected state after download finished: catalog=%+v live=%+v", got, s.Snapshot())
			}
			for _, route := range []string{GroupLinkPath(f.group), memberPath, f.direct.LinkPath} {
				if request(s, http.MethodGet, route, nil).Code != http.StatusNotFound {
					t.Fatalf("removed route %s remained available", route)
				}
			}
			if got, err := os.ReadFile(f.path); err != nil || !bytes.Equal(got, data) {
				t.Fatalf("source after accepted removal = %d bytes, %v", len(got), err)
			}
		})
	}
}

func TestRemoveGroupSaveFailureKeepsLinks(t *testing.T) {
	target := filepath.Join(t.TempDir(), "history.json")
	store, err := history.Open(target)
	if err != nil {
		t.Fatal(err)
	}
	s := handlerServer(t)
	s.store = store
	firstPath, first := addFile(t, s, "first.txt", []byte("first"))
	secondPath, second := addFile(t, s, "second.txt", []byte("second"))
	group, err := s.store.CreateGroup("Temporary", []history.Summary{
		summaryForPath(t, s, firstPath), summaryForPath(t, s, secondPath),
	})
	if err != nil {
		t.Fatal(err)
	}
	members := []history.Summary{summaryForPath(t, s, firstPath), summaryForPath(t, s, secondPath)}
	firstMember := groupMemberPath(group, members[0])
	if got := request(s, http.MethodGet, firstMember, nil); got.Code != http.StatusOK {
		t.Fatal(got.Code)
	}

	if err := os.Rename(target, target+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(target, 0700); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveGroup(group, members); err == nil || store.Err() == nil {
		t.Fatalf("group removal with failed save = %v, store error = %v", err, store.Err())
	}
	if rows := s.Snapshot(); len(rows) != 2 || (rows[0].ID != first.ID && rows[1].ID != first.ID) ||
		(rows[0].ID != second.ID && rows[1].ID != second.ID) {
		t.Fatalf("failed removal changed live links = %+v", rows)
	}
	if catalog := store.Catalog(); len(catalog.Groups) != 1 || len(catalog.Files) != 2 || len(store.Downloads(firstPath)) != 1 {
		t.Fatalf("failed removal changed history = %+v, downloads=%+v", catalog, store.Downloads(firstPath))
	}
	if got := request(s, http.MethodGet, GroupLinkPath(group), nil); got.Code != http.StatusOK {
		t.Fatalf("group page after failed removal = %d", got.Code)
	}
	for _, route := range []string{first.LinkPath, second.LinkPath, firstMember} {
		if request(s, http.MethodGet, route, nil).Code != http.StatusOK {
			t.Fatalf("link after failed removal = %s", route)
		}
	}

	if err := os.Remove(target); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(target+".saved", target); err != nil {
		t.Fatal(err)
	}
	if err := s.RemoveGroup(group, members); err != nil {
		t.Fatal(err)
	}
	if len(s.Snapshot()) != 0 || len(store.Catalog().Groups) != 0 {
		t.Fatalf("group removal after storage recovery = live=%+v catalog=%+v", s.Snapshot(), store.Catalog())
	}
}
