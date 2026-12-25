package history

import (
	"cmp"
	"errors"
	"math"
	"slices"
)

// Insertion pins an edge of a saved file, independent of virtual row indices.
type Insertion struct {
	Neighbor Summary
	After    bool
}

// CompareName breaks ties between equal file names using the full path.
func (f File) CompareName(other File) int {
	return cmp.Or(cmp.Compare(f.Name, other.Name), cmp.Compare(f.Path, other.Path))
}

func (s *Store) manualOrderLocked() bool {
	return s.manualOrder != nil && *s.manualOrder
}

// SetManualOrder seeds positions from the visible name order just once.
// Subsequent switches only change which order the desktop displays.
func (s *Store) SetManualOrder(enabled bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.manualOrderLocked() == enabled {
		return nil
	}
	previous := s.manualOrder
	if previous == nil {
		sections := make(map[string][]*fileHistory)
		for _, entry := range s.files {
			id := entry.Membership.GroupID
			sections[id] = append(sections[id], entry)
		}
		for _, entries := range sections {
			slices.SortFunc(entries, func(a, b *fileHistory) int { return a.File.CompareName(b.File) })
			for i, entry := range entries {
				entry.Position = uint64(i + 1)
			}
		}
	}
	s.manualOrder = &enabled
	if err := s.save(); err != nil {
		s.manualOrder = previous
		if previous == nil {
			for _, entry := range s.files {
				entry.Position = 0
			}
		}
		return err
	}
	s.lastMove = 0
	return nil
}

// Positions are local to a section. Keep assigning them while the owner
// views names so returning to manual order preserves existing rows.
func (s *Store) nextPositionLocked(section string, count int) (uint64, error) {
	if s.manualOrder == nil || count == 0 {
		return 0, nil
	}
	var last uint64
	for _, entry := range s.files {
		if entry.Membership.GroupID == section {
			last = max(last, entry.Position)
		}
	}
	if last > math.MaxUint64-uint64(count) {
		return 0, errors.New("文件排序位置已耗尽")
	}
	return last + 1, nil
}

func sortManualSummaries(rows []Summary, groups []Group) {
	rank := make(map[string]int, len(groups)+1)
	for i, group := range groups {
		rank[group.ID] = i
	}
	rank[""] = len(groups)
	slices.SortFunc(rows, func(a, b Summary) int {
		return cmp.Or(cmp.Compare(rank[a.Membership.GroupID], rank[b.Membership.GroupID]),
			cmp.Compare(a.Position, b.Position))
	})
}

// A selection may span folded groups. Ignore the order in which its
// checkboxes were clicked and move the files in desktop display order.
func (s *Store) sortEntriesForMoveLocked(entries []*fileHistory) {
	if s.manualOrder == nil {
		return
	}
	slices.SortFunc(entries, func(a, b *fileHistory) int {
		left, right := a.Membership.GroupID, b.Membership.GroupID
		if left != right {
			switch {
			case left == "":
				return 1
			case right == "":
				return -1
			default:
				return cmp.Compare(s.groups[left].Name, s.groups[right].Name)
			}
		}
		if s.manualOrderLocked() {
			return cmp.Compare(a.Position, b.Position)
		}
		return a.File.CompareName(b.File)
	})
}

// InsertFilesWithUndo reorders a block within one section. If the selection
// spans sections, only incoming files move to the chosen edge.
func (s *Store) InsertFilesWithUndo(selection []Summary, target Group, at Insertion) (*MoveUndo, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.manualOrderLocked() {
		return nil, errors.New("请先启用手动排序")
	}
	if target != (Group{}) {
		if err := s.checkGroupLocked(target); err != nil {
			return nil, err
		}
	}
	selected, err := s.validateFilesLocked(selection, true)
	if err != nil || len(selected) == 0 {
		return nil, err
	}
	neighbor := s.files[at.Neighbor.File.Path]
	if neighbor == nil || neighbor.Membership.GroupID != target.ID || !sameSelectionAtPosition(neighbor, at.Neighbor) {
		return nil, ErrGroupMemberChanged
	}
	picked := make(map[*fileHistory]bool, len(selected))
	block := selected[:0]
	for _, entry := range selected {
		if entry == neighbor {
			return nil, nil
		}
		if entry.Membership.GroupID == target.ID {
			picked[entry] = true
		} else {
			block = append(block, entry)
		}
	}
	incoming := len(block)
	first, err := s.nextPositionLocked(target.ID, incoming)
	if err != nil {
		return nil, err
	}
	s.sortEntriesForMoveLocked(block)

	var section []*fileHistory
	for _, entry := range s.files {
		if entry.Membership.GroupID == target.ID {
			section = append(section, entry)
		}
	}
	slices.SortFunc(section, func(a, b *fileHistory) int { return cmp.Compare(a.Position, b.Position) })

	// Extract local rows only for a pure reorder. During a cross-section
	// move even checked members of the destination retain their relative order.
	ordered := make([]*fileHistory, 0, len(section)+incoming)
	for _, entry := range section {
		if incoming == 0 && picked[entry] {
			block = append(block, entry)
		} else {
			ordered = append(ordered, entry)
		}
	}
	index := slices.Index(ordered, neighbor)
	if at.After {
		index++
	}
	ordered = slices.Insert(ordered, index, block...)
	// Reuse the section's slots, including any gaps left by removals.
	// Extend the tail only by the number of incoming files.
	var edits []placement
	for i, entry := range ordered {
		var position uint64
		if i < len(section) {
			if entry == section[i] {
				continue
			}
			position = section[i].Position
		} else {
			position = first + uint64(i-len(section))
		}
		edits = append(edits, placement{entry, target.ID, position})
	}
	return s.saveMoveLocked(edits)
}
