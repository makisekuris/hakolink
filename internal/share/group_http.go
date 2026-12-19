package share

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"hakolink/internal/history"
	"hakolink/web"
)

// Pin the assignment from the URL and use the pinned publication's verified
// metadata. A source check can refresh the timestamp or remounted path.
type groupDownload struct {
	key        string
	membership history.Membership
}

func (g *groupDownload) member(f *sharedFile) history.Summary {
	return history.Summary{File: f.share.File, Link: f.link, Membership: g.membership}
}

func (s *Server) serveGroup(w http.ResponseWriter, r *http.Request, suffix string) {
	key, rest, nested := strings.Cut(suffix, "/")
	if nested {
		kind, entry, ok := strings.Cut(rest, "/")
		if !ok || key == "" || entry == "" || strings.Contains(entry, "/") {
			serveLinkNotFound(w, r, web.DownloadLink)
			return
		}
		switch kind {
		case "batch":
			s.serveGroupBatch(w, r, key, entry)
		case "files":
			s.serveGroupFile(w, r, key, entry)
		default:
			serveLinkNotFound(w, r, web.DownloadLink)
		}
		return
	}

	name, files, open := s.groupPage(key)
	if !open {
		serveLinkNotFound(w, r, web.DownloadLink)
		return
	}
	setPrivateLinkHeaders(w.Header())
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}
	slices.SortFunc(files, func(a, b web.GroupFile) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.Path, b.Path)
	})
	web.ServeGroupPage(w, r, name, files)
}

// Waiting sources keep their switch on. An expired or superseded publication
// no longer grants access, even if its saved record still says enabled.
func (s *Server) liveGroupLocked(key string, now time.Time) (history.Group, []history.Summary) {
	group, rows, _ := s.store.OpenGroupFiles(key)
	rows = slices.DeleteFunc(rows, func(row history.Summary) bool {
		return !s.downloadOpen(s.currentMemberLocked(row), now)
	})
	return group, rows
}

// A page visit uses metadata only. It never opens a source or reserves a send.
func (s *Server) groupPage(key string) (string, []web.GroupFile, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return "", nil, false
	}
	group, rows := s.liveGroupLocked(key, time.Now())
	if len(rows) == 0 {
		return "", nil, false
	}
	prefix := GroupLinkPath(group) + "/files/"
	files := make([]web.GroupFile, 0, len(rows))
	for _, row := range rows {
		f := s.byKey[row.Link.ID]
		if f.share.Published() {
			files = append(files, web.GroupFile{
				Name: f.share.Name, Size: f.share.Size, Path: prefix + row.Membership.EntryKey,
			})
		}
	}
	return group.Name, files, true
}

// Reopening the same file can reuse its URL for a new generation.
func (s *Server) currentMemberLocked(row history.Summary) *sharedFile {
	f := s.byKey[row.Link.ID]
	if f == nil || f.share.Path != row.File.Path || !f.share.SharedAt.Equal(row.File.SharedAt) {
		return nil
	}
	return f
}

func (s *Server) acquireGroupDownload(key, entry string) (*sharedFile, *groupDownload) {
	s.mu.Lock()
	defer s.mu.Unlock()
	member, ok := s.store.OpenGroupMember(key, entry)
	if !ok {
		return nil, nil
	}
	f := s.acquireDownloadLocked(s.currentMemberLocked(member))
	return f, &groupDownload{key: key, membership: member.Membership}
}

// Responses without a body still disclose metadata. Only body responses use
// BeginGroupDownload, which checks access and reserves the allowance together.
func (s *Server) groupDownloadOpen(f *sharedFile, access *groupDownload) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.closed && s.downloadOpen(f, time.Now()) && s.byKey[f.link.ID] == f &&
		s.store.CheckGroupDownload(access.key, access.member(f)) == nil
}
