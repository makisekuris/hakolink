package history

import (
	"crypto/rand"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ErrGroupMemberChanged means the owner needs to select the current member again.
var ErrGroupMemberChanged = errors.New("分组归属或文件版本已变更，请重新选择")

// Membership identifies the one group that currently contains a file. EntryKey
// is intentionally separate from the file's direct download link identity.
type Membership struct {
	GroupID  string `json:"groupID"`
	EntryKey string `json:"entryKey"`
}

// Group keeps the public page key separate from the private membership ID.
// Access follows the member shares, even when membership changes.
type Group struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	LinkKey string `json:"linkKey"`
}

// Catalog is one consistent snapshot of group metadata and file summaries.
type Catalog struct {
	Groups      []Group
	Files       []Summary
	ManualOrder bool
}

func normalizeGroupName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("分组名称不能为空")
	}
	if strings.IndexByte(name, 0) >= 0 {
		return "", errors.New("分组名称不能包含 NUL 字符")
	}
	return name, nil
}

func validateMembership(m Membership, groups map[string]Group) error {
	if m == (Membership{}) {
		return nil
	}
	if err := validateOpaqueID("分组", m.GroupID); err != nil {
		return err
	}
	if _, ok := groups[m.GroupID]; !ok {
		return fmt.Errorf("文件引用了不存在的分组 %q", m.GroupID)
	}
	return validateOpaqueID("分组文件", m.EntryKey)
}

func validateGroups(groups map[string]Group) error {
	names := make(map[string]string, len(groups))
	linkKeys := make(map[string]string, len(groups))
	for id, group := range groups {
		if id != group.ID {
			return fmt.Errorf("分组键 %q 与标识 %q 不一致", id, group.ID)
		}
		if err := validateOpaqueID("分组", group.ID); err != nil {
			return err
		}
		name, err := normalizeGroupName(group.Name)
		if err != nil {
			return err
		}
		if name != group.Name {
			return fmt.Errorf("分组 %q 的名称未规范化", id)
		}
		if previous, exists := names[name]; exists {
			return fmt.Errorf("分组 %q 与 %q 使用重复名称 %q", id, previous, name)
		}
		names[name] = id
		if err := validateOpaqueID("分组链接", group.LinkKey); err != nil {
			return fmt.Errorf("分组 %q 的链接无效（%w）", id, err)
		}
		if previous, exists := linkKeys[group.LinkKey]; exists {
			return fmt.Errorf("分组 %q 与 %q 使用重复链接标识 %q", id, previous, group.LinkKey)
		}
		linkKeys[group.LinkKey] = id
	}
	return nil
}

func (s *Store) groupNameExistsLocked(name, except string) bool {
	for id, group := range s.groups {
		if id != except && group.Name == name {
			return true
		}
	}
	return false
}

func unusedID[V any](existing map[string]V) string {
	for {
		id := rand.Text()
		if _, used := existing[id]; !used {
			return id
		}
	}
}

// Catalog returns one consistent snapshot. Manual order follows the
// group headers and saved positions, with ungrouped files last.
func (s *Store) Catalog() Catalog {
	s.mu.RLock()
	manualOrder := s.manualOrderLocked()
	groups := make([]Group, 0, len(s.groups))
	for _, group := range s.groups {
		groups = append(groups, group)
	}
	files := s.filesSnapshotLocked()
	s.mu.RUnlock()
	slices.SortFunc(groups, func(a, b Group) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.ID, b.ID)
	})
	if manualOrder {
		sortManualSummaries(files, groups)
	} else {
		sortSummaries(files)
	}
	return Catalog{Groups: groups, Files: files, ManualOrder: manualOrder}
}

func sameSelection(entry *fileHistory, row Summary) bool {
	return entry.File.sameVersion(row.File) && entry.File.SharedAt.Equal(row.File.SharedAt) && entry.File.Limits == row.File.Limits &&
		entry.Link.ID == row.Link.ID && entry.Membership == row.Membership
}

func sameSelectionAtPosition(entry *fileHistory, row Summary) bool {
	return sameSelection(entry, row) && entry.Position == row.Position
}

// CheckGroupMember avoids opening a stale source. The write methods repeat
// the same check under the write lock after any source I/O.
func (s *Store) CheckGroupMember(expected Summary) error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.validateGroupMemberLocked(expected)
}

func (s *Store) validateGroupMemberLocked(expected Summary) error {
	entry := s.files[expected.File.Path]
	if entry == nil || expected.Membership.GroupID == "" || expected.Membership.EntryKey == "" ||
		!sameSelection(entry, expected) {
		return ErrGroupMemberChanged
	}
	return nil
}

// checkGroupLocked validates an existing destination as shown to the owner.
func (s *Store) checkGroupLocked(target Group) error {
	current, ok := s.groups[target.ID]
	if !ok {
		return fmt.Errorf("找不到分组 %q", target.ID)
	}
	if current != target {
		return errors.New("分组已发生变化，请重新选择")
	}
	return nil
}

// Drags and imports use the saved switch to decide what access to confirm.
// For those edits, a change to that switch invalidates the selection.
func (s *Store) selectedFilesLocked(selection []Summary, target string, checkSwitch bool) ([]*fileHistory, error) {
	entries, err := s.validateFilesLocked(selection, checkSwitch)
	if err != nil {
		return nil, err
	}
	entries = slices.DeleteFunc(entries, func(entry *fileHistory) bool {
		return entry.Membership.GroupID == target
	})
	s.sortEntriesForMoveLocked(entries)
	return entries, nil
}

func (s *Store) validateFilesLocked(selection []Summary, checkSwitch bool) ([]*fileHistory, error) {
	selected := make([]*fileHistory, 0, len(selection))
	seen := make(map[string]struct{}, len(selection))
	for _, row := range selection {
		if row.File.Path == "" {
			return nil, errors.New("选中的文件缺少路径")
		}
		if _, ok := seen[row.File.Path]; ok {
			return nil, fmt.Errorf("文件 %q 被重复选择", row.File.Path)
		}
		seen[row.File.Path] = struct{}{}
		entry := s.files[row.File.Path]
		if entry == nil || !sameSelection(entry, row) {
			return nil, fmt.Errorf("文件 %q 已发生变化，请重新选择", row.File.Path)
		}
		if s.manualOrderLocked() && entry.Position != row.Position {
			return nil, ErrGroupMemberChanged
		}
		if checkSwitch && row.Link.Enabled != entry.Link.Enabled {
			return nil, ErrGroupMemberChanged
		}
		selected = append(selected, entry)
	}
	return selected, nil
}

// A placement changes the group, the position, or both in one save.
type placement struct {
	entry    *fileHistory
	groupID  string
	position uint64
}

func (s *Store) appendToSectionLocked(entries []*fileHistory, target string) ([]placement, error) {
	first, err := s.nextPositionLocked(target, len(entries))
	if err != nil {
		return nil, err
	}
	edits := make([]placement, len(entries))
	for i, entry := range entries {
		edits[i] = placement{entry: entry, groupID: target}
		if first != 0 {
			edits[i].position = first + uint64(i)
		}
	}
	return edits, nil
}

func (s *Store) saveGroupEditLocked(groups map[string]Group, entries []*fileHistory, target string) error {
	edits, err := s.appendToSectionLocked(entries, target)
	if err != nil {
		return err
	}
	return s.savePlacementsLocked(groups, edits)
}

// Update entries in place so single-use reservations stay valid. Only
// actual membership changes replace a member URL, including during undo.
func (s *Store) savePlacementsLocked(groups map[string]Group, edits []placement) error {
	var keys map[string]struct{}
	type previousSlot struct {
		membership Membership
		position   uint64
	}
	previous := make([]previousSlot, len(edits))
	for i, edit := range edits {
		entry := edit.entry
		previous[i] = previousSlot{entry.Membership, entry.Position}
		entry.Position = edit.position
		if entry.Membership.GroupID == edit.groupID {
			continue
		}
		if edit.groupID == "" {
			entry.Membership = Membership{}
			continue
		}
		if keys == nil {
			keys = make(map[string]struct{}, len(s.files))
			for _, file := range s.files {
				if key := file.Membership.EntryKey; key != "" {
					keys[key] = struct{}{}
				}
			}
		}
		key := unusedID(keys)
		keys[key] = struct{}{}
		entry.Membership = Membership{GroupID: edit.groupID, EntryKey: key}
	}
	oldGroups := s.groups
	s.groups = groups
	if err := s.save(); err != nil {
		s.groups = oldGroups
		for i, edit := range edits {
			edit.entry.Membership = previous[i].membership
			edit.entry.Position = previous[i].position
		}
		return err
	}
	s.lastMove = 0
	return nil
}

func (s *Store) newGroupLocked(name string) (Group, map[string]Group, error) {
	name, err := normalizeGroupName(name)
	if err != nil {
		return Group{}, nil, err
	}
	if s.groupNameExistsLocked(name, "") {
		return Group{}, nil, fmt.Errorf("分组名称 %q 已存在", name)
	}
	keys := make(map[string]struct{}, len(s.groups))
	for _, group := range s.groups {
		keys[group.LinkKey] = struct{}{}
	}
	group := Group{ID: unusedID(s.groups), Name: name, LinkKey: unusedID(keys)}
	groups := maps.Clone(s.groups)
	groups[group.ID] = group
	return group, groups, nil
}

// CreateGroup creates a group and moves the selected files into it in one
// persisted operation. An empty selection creates an empty group.
func (s *Store) CreateGroup(name string, selection []Summary) (Group, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	group, groups, err := s.newGroupLocked(name)
	if err != nil {
		return Group{}, err
	}
	selected, err := s.selectedFilesLocked(selection, group.ID, false)
	if err != nil {
		return Group{}, err
	}
	if err := s.saveGroupEditLocked(groups, selected, group.ID); err != nil {
		return Group{}, err
	}
	return group, nil
}

// MoveFiles moves selected files to target. An empty target removes their
// memberships while retaining every group, including empty groups.
func (s *Store) MoveFiles(selection []Summary, target string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if target != "" {
		if _, ok := s.groups[target]; !ok {
			return fmt.Errorf("找不到分组 %q", target)
		}
	}
	selected, err := s.selectedFilesLocked(selection, target, false)
	if err != nil || len(selected) == 0 {
		return err
	}
	return s.saveGroupEditLocked(s.groups, selected, target)
}

// RenameGroup changes the display name while keeping membership stable.
func (s *Store) RenameGroup(id, name string) error {
	name, err := normalizeGroupName(name)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	group, ok := s.groups[id]
	if !ok {
		return fmt.Errorf("找不到分组 %q", id)
	}
	if s.groupNameExistsLocked(name, id) {
		return fmt.Errorf("分组名称 %q 已存在", name)
	}
	if group.Name == name {
		return nil
	}
	groups := maps.Clone(s.groups)
	group.Name = name
	groups[id] = group
	return s.saveGroupEditLocked(groups, nil, "")
}

// DissolveGroup removes the group and returns its files to the ungrouped list.
func (s *Store) DissolveGroup(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.groups[id]; !ok {
		return fmt.Errorf("找不到分组 %q", id)
	}
	groups := maps.Clone(s.groups)
	delete(groups, id)
	var members []*fileHistory
	for _, entry := range s.files {
		if entry.Membership.GroupID == id {
			members = append(members, entry)
		}
	}
	s.sortEntriesForMoveLocked(members)
	return s.saveGroupEditLocked(groups, members, "")
}
