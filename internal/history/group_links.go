package history

import (
	"errors"
	"fmt"
	"maps"
	"time"
)

// GroupLink keeps the page key across closures and the listener settings
// needed to restore an open page when no files are shared.
type GroupLink struct {
	Key           string    `json:"key"`
	Enabled       bool      `json:"enabled"`
	Port          uint16    `json:"port"`
	PreferredPort uint16    `json:"preferredPort"`
	OpenedAt      time.Time `json:"openedAt"`
}

func validateGroupLink(link GroupLink) error {
	if link == (GroupLink{}) {
		return nil
	}
	if err := validateOpaqueID("分组链接", link.Key); err != nil {
		return err
	}
	if link.Port == 0 {
		return errors.New("分组链接端口无效")
	}
	if link.OpenedAt.IsZero() {
		return errors.New("分组链接缺少开启时间")
	}
	return nil
}

// SetGroupLink allocates a key on first use and only changes the group record.
func (s *Store) SetGroupLink(id string, enabled bool, port, preferredPort uint16) (Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	group, ok := s.groups[id]
	if !ok {
		return Group{}, fmt.Errorf("找不到分组 %q", id)
	}
	previous := group.Link
	if enabled {
		if group.Link.Key == "" {
			keys := make(map[string]struct{}, len(s.groups))
			for _, g := range s.groups {
				keys[g.Link.Key] = struct{}{}
			}
			group.Link.Key = unusedID(keys)
		}
		if !group.Link.Enabled {
			group.Link.OpenedAt = time.Now()
		}
		group.Link.Port = port
		group.Link.PreferredPort = preferredPort
	}
	group.Link.Enabled = enabled
	if group.Link == previous {
		return group, nil
	}
	if err := validateGroupLink(group.Link); err != nil {
		return Group{}, err
	}
	groups := maps.Clone(s.groups)
	groups[id] = group
	if err := s.saveGroupEditLocked(groups, nil, ""); err != nil {
		return Group{}, err
	}
	return group, nil
}

func (s *Store) openGroupLocked(key string) (Group, bool) {
	if key == "" {
		return Group{}, false
	}
	for _, group := range s.groups {
		if group.Link.Enabled && group.Link.Key == key {
			return group, true
		}
	}
	return Group{}, false
}

// OpenGroup resolves an enabled group page without touching member files.
func (s *Store) OpenGroup(key string) (Group, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.openGroupLocked(key)
}

func isOpenGroupMember(entry *fileHistory, groupID string) bool {
	return entry != nil && entry.Membership.GroupID == groupID &&
		entry.Membership.EntryKey != "" && entry.Link.ID != "" && entry.Link.Enabled
}

// OpenGroupFiles includes enabled members with an in-progress single-use
// request. The download handler reports the conflict if another request arrives.
func (s *Store) OpenGroupFiles(key string) (Group, []Summary, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	group, ok := s.openGroupLocked(key)
	if !ok {
		return Group{}, nil, false
	}
	rows := make([]Summary, 0)
	for _, entry := range s.files {
		if isOpenGroupMember(entry, group.ID) {
			rows = append(rows, entry.summary())
		}
	}
	return group, rows, true
}

// OpenGroupMember resolves the saved assignment. The sharing service
// checks whether its source is available.
func (s *Store) OpenGroupMember(key, entryKey string) (Summary, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	group, ok := s.openGroupLocked(key)
	if !ok || entryKey == "" {
		return Summary{}, false
	}
	for _, entry := range s.files {
		if isOpenGroupMember(entry, group.ID) && entry.Membership.EntryKey == entryKey {
			return entry.summary(), true
		}
	}
	return Summary{}, false
}

func (s *Store) checkGroupDownloadLocked(key string, member Summary) error {
	group := s.groups[member.Membership.GroupID]
	if !group.Link.Enabled || group.Link.Key != key || !member.Link.Enabled ||
		!isOpenGroupMember(s.files[member.File.Path], group.ID) {
		return ErrGroupMemberChanged
	}
	return s.validateGroupMemberLocked(member)
}

// CheckGroupDownload repeats the group and member checks immediately before a
// response is admitted. A caller must reacquire the current member after this
// error rather than attempting to repair a stale snapshot.
func (s *Store) CheckGroupDownload(key string, member Summary) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.checkGroupDownloadLocked(key, member)
}

// BeginGroupDownload validates the group URL and reserves the file under the
// same store lock used by Begin. This prevents a toggle, move or republish
// between the authorization check and the allowance update.
func (s *Store) BeginGroupDownload(key string, member Summary, start Attempt) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.checkGroupDownloadLocked(key, member); err != nil {
		return "", err
	}
	return s.beginLocked(member.File, start)
}
