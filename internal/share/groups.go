package share

import (
	"net"
	"time"

	"hakolink/internal/history"
)

// GroupLinkPath is independent of the group's name, files and their direct keys.
func GroupLinkPath(group history.Group) string {
	if !group.Link.Enabled {
		return ""
	}
	return groupPrefix + group.Link.Key
}

// SetGroupLink changes access to the group page and its member URLs together.
// The file switches, counters and transfer records belong to the files.
func (s *Server) SetGroupLink(groupID string, enabled bool) (history.Group, error) {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return history.Group{}, net.ErrClosed
	}
	return s.store.SetGroupLink(groupID, enabled, s.port, s.preferredPort)
}

// GroupSharingResult keeps the original member for a targeted retry.
type GroupSharingResult struct {
	Member  history.Summary
	Changed bool
	Err     error
}

// SetGroupSharing applies the requested state to the supplied member snapshot.
// The slice is a click-time snapshot. It is deliberately never expanded by
// rereading the group, which keeps a later membership edit from changing the
// scope of an in-flight operation.
func (s *Server) SetGroupSharing(groupID string, enabled bool, members []history.Summary) []GroupSharingResult {
	results := make([]GroupSharingResult, len(members))
	for i, member := range members {
		results[i].Member = member
		if groupID == "" || member.Membership.GroupID != groupID {
			results[i].Err = history.ErrGroupMemberChanged
			continue
		}
		results[i].Changed, results[i].Err = s.setGroupMember(member, enabled)
	}
	return results
}

func (s *Server) setGroupMember(member history.Summary, enabled bool) (bool, error) {
	s.historyMu.Lock()
	s.mu.Lock()
	change, err := s.prepareGroupMemberLocked(member, enabled)
	if change && enabled {
		s.inFlight.Add(1)
	}
	s.mu.Unlock()
	s.historyMu.Unlock()
	if !change || !enabled {
		return change, err
	}
	defer s.inFlight.Done()

	// Only a closed member needs source I/O. Use the same verification and
	// publication path as ShareSaved, then validate membership at commit.
	file := member.File
	_, retry, err := s.publish(file.Path, &file, file.Limits, nil, &member)
	if retry {
		// Another publication won the race. Never act on the newer generation.
		return false, history.ErrGroupMemberChanged
	}
	return err == nil, err
}

// With historyMu and mu held, finish a close or decide whether to open.
// A pending restore still has a live switch and must not be probed on all-on.
func (s *Server) prepareGroupMemberLocked(member history.Summary, enabled bool) (bool, error) {
	if s.closed {
		return false, net.ErrClosed
	}
	if err := s.store.CheckGroupMember(member); err != nil {
		return false, err
	}
	f := s.byPath[member.File.Path]
	if f != nil && (f.link.ID != member.Link.ID || !f.share.SharedAt.Equal(member.File.SharedAt)) {
		return false, history.ErrGroupMemberChanged
	}
	if s.downloadOpen(f, time.Now()) == enabled {
		return false, nil
	}
	if !enabled {
		if err := s.store.RevokeGroupShare(member); err != nil {
			return false, err
		}
		s.revoke(f)
	}
	return true, nil
}
