package history

import "path/filepath"

// Publication is a newly discovered file and its active download link.
type Publication struct {
	File File
	Link Link
}

// DataDirectory returns the directory containing the persisted history file.
// An in-memory store has no data directory.
func (s *Store) DataDirectory() string {
	if s.path == "" {
		return ""
	}
	return filepath.Dir(s.path)
}

// ImportGroup adds newly discovered publications and moves selected existing
// records to one group in a single persisted operation. Existing entries are
// updated in place so active single-use reservations continue to refer to the
// same history record.
func (s *Store) ImportGroup(target Group, fresh []Publication, existing []Summary) (Group, error) {
	if len(fresh) == 0 && len(existing) == 0 {
		return Group{}, ErrImportEmpty
	}
	for _, publication := range fresh {
		if !publication.Link.Enabled {
			return Group{}, ImportFileError{Kind: ErrImportLinkDisabled, Path: publication.File.Path}
		}
		if err := validateFileForLink(publication.File, publication.Link); err != nil {
			return Group{}, err
		}
		if err := validateLink(publication.Link); err != nil {
			return Group{}, err
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	group, groups, err := s.importTargetLocked(target)
	if err != nil {
		return Group{}, err
	}

	selected, err := s.selectedFilesLocked(existing, group.ID)
	if err != nil {
		return Group{}, err
	}
	for _, row := range existing {
		entry := s.files[row.File.Path]
		// selectedFilesLocked checks the source version, link identity and
		// membership. The switch is part of an import snapshot as well: a
		// concurrent revoke or exhaustion must not be silently overwritten.
		if entry == nil || entry.Link.Enabled != row.Link.Enabled {
			return Group{}, ErrGroupMemberChanged
		}
	}

	// Build the link index once. Calling validateLinkUniqueness for every new
	// publication would scan the complete catalog for each item.
	linkIDs := make(map[string]string, len(s.files)+len(fresh))
	for path, entry := range s.files {
		if entry != nil && entry.Link.ID != "" {
			linkIDs[entry.Link.ID] = path
		}
	}

	freshPaths := make(map[string]struct{}, len(fresh))
	for _, publication := range fresh {
		path := publication.File.Path
		if _, exists := s.files[path]; exists {
			return Group{}, ImportFileError{Kind: ErrFileAlreadyShared, Path: path}
		}
		if _, duplicate := freshPaths[path]; duplicate {
			return Group{}, ImportFileError{Kind: ErrDuplicateImport, Path: path}
		}
		if previous, exists := linkIDs[publication.Link.ID]; exists {
			return Group{}, LinkConflictError{LinkID: publication.Link.ID, Path: previous}
		}
		freshPaths[path] = struct{}{}
		linkIDs[publication.Link.ID] = path
	}

	freshEntries := make([]*fileHistory, 0, len(fresh))
	for _, publication := range fresh {
		entry := &fileHistory{File: publication.File, Link: publication.Link}
		s.files[publication.File.Path] = entry
		freshEntries = append(freshEntries, entry)
	}

	entries := append(selected, freshEntries...)
	if len(entries) == 0 {
		return group, nil
	}
	if err := s.saveGroupEditLocked(groups, entries, group.ID); err != nil {
		for _, publication := range fresh {
			delete(s.files, publication.File.Path)
		}
		return Group{}, err
	}
	return group, nil
}

func (s *Store) importTargetLocked(target Group) (Group, map[string]Group, error) {
	if target.ID == "" {
		return s.newGroupLocked(target.Name)
	}

	group, ok := s.groups[target.ID]
	if !ok {
		return Group{}, nil, GroupNotFoundError{ID: target.ID}
	}
	if group != target {
		return Group{}, nil, ErrGroupChanged
	}
	return group, s.groups, nil
}
