package history

import "errors"

// MoveChange records one changed file after the move and its prior group.
// PreviousGroupID is empty for a previously ungrouped file.
type MoveChange struct {
	Current          Summary
	PreviousGroupID  string
	previousPosition uint64
}

// MoveUndo is valid only in its originating store. The store keeps the
// revision alone so the UI can release a large selection when the toast ends.
type MoveUndo struct {
	store    *Store
	revision uint64
	changes  []MoveChange
}

// Changes returns the files that changed membership. A pure reorder has none.
func (u *MoveUndo) Changes() []MoveChange {
	var moved []MoveChange
	for _, change := range u.changes {
		if change.PreviousGroupID != change.Current.Membership.GroupID {
			moved = append(moved, change)
		}
	}
	return moved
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
	edits, err := s.appendToSectionLocked(entries, target.ID)
	if err != nil {
		return nil, err
	}
	return s.saveMoveLocked(edits)
}

func (s *Store) saveMoveLocked(edits []placement) (*MoveUndo, error) {
	if len(edits) == 0 {
		return nil, nil
	}
	changes := make([]MoveChange, len(edits))
	for i, edit := range edits {
		changes[i].PreviousGroupID = edit.entry.Membership.GroupID
		changes[i].previousPosition = edit.entry.Position
	}
	if err := s.savePlacementsLocked(s.groups, edits); err != nil {
		return nil, err
	}
	for i, edit := range edits {
		changes[i].Current = edit.entry.summary()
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
		return errors.New("文件列表已发生变化，无法撤销这次移动")
	}
	edits := make([]placement, len(undo.changes))
	for i, change := range undo.changes {
		current := change.Current
		entry := s.files[current.File.Path]
		// Exhaustion may have closed a share. Keep it closed. A newly
		// enabled link would require a different access confirmation.
		moving := current.Membership.GroupID != change.PreviousGroupID
		if entry == nil || !sameSelectionAtPosition(entry, current) || (moving && entry.Link.Enabled && !current.Link.Enabled) {
			return ErrGroupMemberChanged
		}
		if _, ok := s.groups[change.PreviousGroupID]; !ok && change.PreviousGroupID != "" {
			return errors.New("原分组已不存在，无法撤销移动")
		}
		edits[i] = placement{entry, change.PreviousGroupID, change.previousPosition}
	}
	return s.savePlacementsLocked(s.groups, edits)
}
