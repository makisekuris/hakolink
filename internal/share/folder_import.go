package share

import (
	"context"
	"errors"
	"net"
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

// ImportFolder processes only the confirmed selection. Source failures are
// local to the file. Cancellation and catalog errors discard the whole edit.
func (s *Server) ImportFolder(ctx context.Context, target history.Group, items []FolderItem, limits history.ShareLimits, progress func(int)) (FolderResult, error) {
	if err := limits.Validate(); err != nil {
		return FolderResult{}, err
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return FolderResult{}, net.ErrClosed
	}
	s.inFlight.Add(1)
	s.mu.Unlock()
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
		publication, err := s.prepareFolderItem(item, limits)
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

	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	if err := ctx.Err(); err != nil {
		return FolderResult{}, err
	}
	if len(fresh)+len(existing) == 0 {
		return result, nil
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return FolderResult{}, net.ErrClosed
	}
	now := time.Now()
	for i := range fresh {
		fresh[i].File.SharedAt = now
		fresh[i].Link.ID = s.newDownloadID()
	}
	s.mu.Unlock()
	group, err := s.store.ImportGroup(target, fresh, existing)
	if err != nil {
		return FolderResult{}, err
	}

	// historyMu keeps Close, removal and other publishers out until all
	// durable publications have corresponding live links.
	s.mu.Lock()
	for _, p := range fresh {
		s.addDownload(p.Link.ID, p.File, p.Link, 0, SourceStatus{Kind: SourceOK})
	}
	s.mu.Unlock()
	result.Group = group
	result.Imported = len(fresh) + len(existing)
	return result, nil
}

func (s *Server) prepareFolderItem(item FolderItem, limits history.ShareLimits) (publication history.Publication, err error) {
	if err := checkFolderFile(item.FolderFile); err != nil {
		return publication, err
	}
	file, info, err := openRegularSource(item.Path)
	if err != nil {
		return publication, err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if !item.matches(info) {
		return publication, errors.New("文件已变更，请重新扫描")
	}
	if item.Saved == nil {
		return s.preparePublication(file, info, nil, limits)
	}

	// A folder selection grants permission to move an existing entry, never
	// to replace its contents, reactivate it or reset its allowance.
	row := item.Saved
	if row.File.Path != item.Path {
		return publication, history.ErrGroupMemberChanged
	}
	meta, err := sourceMetadata(file, info)
	if err != nil {
		return publication, err
	}
	if err := checkSavedSelection(&row.File, meta); err != nil {
		return publication, err
	}
	if row.Link.ID != "" {
		digest, err := fingerprint(file, info)
		if err != nil {
			return publication, err
		}
		if !matchesSource(row.File, meta, row.Link, digest) {
			return publication, errors.New("文件版本已变更，请单独添加共享并确认")
		}
	}
	return publication, nil
}
