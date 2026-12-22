package history

import (
	"errors"
	"maps"
)

// RemoveFiles removes selected shares and their history, keeping every group.
func (s *Store) RemoveFiles(files []Summary) error {
	if len(files) == 0 {
		return errors.New("请选择要删除的文件")
	}
	return s.removeSelection(files, nil)
}

// RemoveGroup also deletes the group and requires its complete member list.
func (s *Store) RemoveGroup(group Group, members []Summary) error {
	return s.removeSelection(members, &group)
}

func (s *Store) removeSelection(files []Summary, group *Group) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	removed := make(map[string]*fileHistory, len(files))
	for _, row := range files {
		path := row.File.Path
		entry := s.files[path]
		if entry == nil || removed[path] != nil || !sameSelection(entry, row) {
			return ErrGroupMemberChanged
		}
		if group != nil && row.Membership.GroupID != group.ID {
			return ErrGroupMemberChanged
		}
		removed[path] = entry
	}
	if group != nil {
		if current, ok := s.groups[group.ID]; !ok || current != *group {
			return errors.New("分组已发生变化，请重新选择")
		}
		for path, entry := range s.files {
			if entry.Membership.GroupID == group.ID && removed[path] == nil {
				return ErrGroupMemberChanged
			}
		}
		delete(s.groups, group.ID)
	}
	for path := range removed {
		delete(s.files, path)
	}
	if err := s.save(); err != nil {
		if group != nil {
			s.groups[group.ID] = *group
		}
		maps.Copy(s.files, removed)
		return err
	}
	s.lastMove = 0
	maps.DeleteFunc(s.active, func(_ string, r reservation) bool {
		return removed[r.download.File.Path] != nil
	})
	return nil
}
