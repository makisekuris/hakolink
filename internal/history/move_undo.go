package history

import (
	"errors"
	"slices"
)

// MoveChange records one changed file after the move and its prior group.
// PreviousGroupID is empty for a previously ungrouped file.
type MoveChange struct {
	Current         Summary
	PreviousGroupID string
}

// MoveUndo is valid only in its originating store. The store keeps the
// revision alone so the UI can release a large selection when the toast ends.
type MoveUndo struct {
	store    *Store
	revision uint64
	changes  []MoveChange
}

// Changes returns a copy so a caller cannot modify the restore destinations.
func (u *MoveUndo) Changes() []MoveChange {
	return slices.Clone(u.changes)
}

// MoveFilesWithUndo validates a drag snapshot and moves all changed members
// together. A zero Group clears membership. A no-op returns (nil, nil).
func (s *Store) MoveFilesWithUndo(selection []Summary, target Group) (*MoveUndo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if target != (Group{}) {
		if err := s.checkGroupLocked(target); err != nil {
			return nil, err
		}
	}
	entries, err := s.selectedFilesLocked(selection, target.ID, true)
	if err != nil || len(entries) == 0 {
		return nil, err
	}
	changes := make([]MoveChange, len(entries))
	for i, entry := range entries {
		changes[i].PreviousGroupID = entry.Membership.GroupID
	}
	if err := s.saveGroupEditLocked(s.groups, entries, target.ID); err != nil {
		return nil, err
	}
	for i, entry := range entries {
		changes[i].Current = entry.summary()
	}
	s.lastMove = s.revision
	return &MoveUndo{store: s, revision: s.lastMove, changes: changes}, nil
}

// UndoMove checks every changed file before restoring its original group.
// A later catalog edit invalidates the token even if an ungrouped file has
// since left and returned to the ungrouped list. Downloads keep their counts.
func (s *Store) UndoMove(undo *MoveUndo) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if undo == nil || undo.store != s || undo.revision != s.lastMove {
		return errors.New("分组已发生变化，无法撤销这次移动")
	}
	entries := make([]*fileHistory, len(undo.changes))
	for i, change := range undo.changes {
		current := change.Current
		entry := s.files[current.File.Path]
		// Exhaustion may have closed a share. Keep it closed. A newly
		// enabled link would require a different access confirmation.
		if entry == nil || !sameSelection(entry, current) || (entry.Link.Enabled && !current.Link.Enabled) {
			return ErrGroupMemberChanged
		}
		if _, ok := s.groups[change.PreviousGroupID]; !ok && change.PreviousGroupID != "" {
			return errors.New("原分组已不存在，无法撤销移动")
		}
		entries[i] = entry
	}
	return s.saveMembershipsLocked(s.groups, entries, func(i int) string {
		return undo.changes[i].PreviousGroupID
	})
}
