package share

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"time"

	"hakolink/internal/history"
)

// FolderItem pins both the file the owner saw and its catalog assignment.
// A nil Saved means the path must still be new at commit.
type FolderItem struct {
	FolderFile
	Saved *history.Summary
}

type FolderResult struct {
	Group    history.Group
	Imported int
	Issues   []FolderIssue
}

func (s *Server) beginImport(limits history.ShareLimits) error {
	if err := limits.Validate(); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return net.ErrClosed
	}
	s.inFlight.Add(1)
	return nil
}

// ImportGroupFile verifies one explicitly chosen file. A nil saved snapshot
// requires a new path. Existing files keep their current publication.
func (s *Server) ImportGroupFile(target history.Group, path string, saved *history.Summary, limits history.ShareLimits) error {
	if target.ID == "" {
		return errors.New("请选择现有分组")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if err := s.beginImport(limits); err != nil {
		return err
	}
	defer s.inFlight.Done()

	publication, err := s.prepareImportFile(path, saved, limits, nil)
	if err != nil {
		return err
	}
	var fresh []history.Publication
	var existing []history.Summary
	if saved == nil {
		fresh = []history.Publication{publication}
	} else {
		existing = []history.Summary{*saved}
	}
	_, err = s.commitGroupImport(context.Background(), target, fresh, existing)
	return err
}

// ImportFolder processes only the confirmed selection. Source failures are
// local to the file. Cancellation and catalog errors discard the whole edit.
func (s *Server) ImportFolder(ctx context.Context, target history.Group, items []FolderItem, limits history.ShareLimits, progress func(int)) (FolderResult, error) {
	if err := s.beginImport(limits); err != nil {
		return FolderResult{}, err
	}
	defer s.inFlight.Done()

	var result FolderResult
	var fresh []history.Publication
	var existing []history.Summary
	for i, item := range items {
		if err := ctx.Err(); err != nil {
			return FolderResult{}, err
		}
		s.mu.Lock()
		closed := s.closed
		s.mu.Unlock()
		if closed {
			return FolderResult{}, net.ErrClosed
		}
		if target.ID != "" && item.Saved != nil && item.Saved.Membership.GroupID == target.ID {
			continue
		}
		publication, err := s.prepareImportFile(item.Path, item.Saved, limits, &item.FolderFile)
		switch {
		case err != nil:
			result.Issues = append(result.Issues, FolderIssue{Path: item.Path, Err: err})
		case item.Saved != nil:
			existing = append(existing, *item.Saved)
		default:
			fresh = append(fresh, publication)
		}
		if progress != nil {
			progress(i + 1)
		}
	}
	if err := ctx.Err(); err != nil {
		return FolderResult{}, err
	}
	if len(fresh)+len(existing) == 0 {
		return result, nil
	}
	group, err := s.commitGroupImport(ctx, target, fresh, existing)
	if err != nil {
		return FolderResult{}, err
	}
	result.Group = group
	result.Imported = len(fresh) + len(existing)
	return result, nil
}

// commitGroupImport serializes one history edit with live publication state.
// Close takes historyMu first, so it cannot interleave between the save
// and installation of the new live links.
func (s *Server) commitGroupImport(ctx context.Context, target history.Group, fresh []history.Publication, existing []history.Summary) (history.Group, error) {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	if err := ctx.Err(); err != nil {
		return history.Group{}, err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return history.Group{}, net.ErrClosed
	}
	now := time.Now()
	for i := range fresh {
		fresh[i].File.SharedAt = now
		fresh[i].Link.ID = s.newDownloadID()
	}
	s.mu.Unlock()
	group, err := s.store.ImportGroup(target, fresh, existing)
	if err != nil {
		return history.Group{}, err
	}
	s.mu.Lock()
	for _, publication := range fresh {
		s.addDownload(publication.Link.ID, publication.File, publication.Link, 0, SourceStatus{Kind: SourceOK})
	}
	s.mu.Unlock()
	return group, nil
}

// Folder scans pin a specific directory entry. A loose-file picker supplies
// only a path. Both forms verify any saved version before moving it.
func (s *Server) prepareImportFile(path string, saved *history.Summary, limits history.ShareLimits, scan *FolderFile) (publication history.Publication, err error) {
	if scan != nil {
		if err := checkFolderFile(*scan); err != nil {
			return publication, err
		}
	}
	file, info, err := openRegularSource(path)
	if err != nil {
		return publication, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if scan != nil && !scan.matches(info) {
		return publication, errors.New("文件已变更，请重新扫描")
	}
	if saved == nil {
		return s.preparePublication(file, info, nil, limits)
	}
	return publication, verifyExistingImport(file, info, path, saved)
}

func verifyExistingImport(file *os.File, info os.FileInfo, path string, row *history.Summary) error {
	if row.File.Path != path {
		return history.ErrGroupMemberChanged
	}
	meta, err := sourceMetadata(file, info)
	if err != nil {
		return err
	}
	if err := checkSavedSelection(&row.File, meta); err != nil {
		return err
	}
	if row.Link.ID != "" {
		digest, err := fingerprint(file, info)
		if err != nil {
			return err
		}
		if !matchesSource(row.File, meta, row.Link, digest) {
			return errors.New("文件版本已变更，请单独添加共享并确认")
		}
	}
	return nil
}
