package share

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"hakolink/internal/history"
)

type SourceKind uint8

const (
	SourceUnchecked SourceKind = iota
	SourceOK
	SourceMissing
	SourceReplaced
	SourceModified
	SourceUnavailable
	SourceWaiting
)

type SourceStatus struct {
	Kind   SourceKind
	Detail string // Local explanation for an unavailable or waiting source.
}

var errNotRegular = errors.New("不是普通文件")

// CheckSource compares the file currently reachable at the saved path with the
// metadata recorded when it was shared. Older records may lack a file identity.
func CheckSource(saved history.File) SourceStatus {
	file, info, err := openRegularSource(saved.Path)
	if err != nil {
		return sourcePathError(err)
	}
	current, err := sourceMetadata(file, info)
	if err = errors.Join(err, file.Close()); err != nil {
		return SourceStatus{Kind: SourceUnavailable, Detail: err.Error()}
	}
	return compareSource(saved, current)
}

func compareSource(saved, current history.File) SourceStatus {
	if (saved.Identity != "" && saved.Identity != current.Identity) ||
		(!saved.CreatedAt.IsZero() && !saved.CreatedAt.Equal(current.CreatedAt)) {
		return SourceStatus{Kind: SourceReplaced}
	}
	if saved.Size != current.Size || (!saved.ModifiedAt.IsZero() && !saved.ModifiedAt.Equal(current.ModifiedAt)) {
		return SourceStatus{Kind: SourceModified}
	}
	return SourceStatus{Kind: SourceOK}
}

func sourcePathError(err error) SourceStatus {
	switch {
	case errors.Is(err, os.ErrNotExist), errors.Is(err, syscall.ENOTDIR):
		return SourceStatus{Kind: SourceMissing}
	case errors.Is(err, errNotRegular):
		return SourceStatus{Kind: SourceReplaced}
	default:
		return SourceStatus{Kind: SourceUnavailable, Detail: err.Error()}
	}
}

func openRegularSource(path string) (*os.File, os.FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, fmt.Errorf("%q %w", path, errNotRegular)
	}
	file, err := openSourceFile(path)
	if err != nil {
		return nil, nil, err
	}
	// The path may have changed between Stat and Open. The handle supplies both
	// the selection metadata and the identity for subsequent os.SameFile calls.
	info, err = file.Stat()
	if err == nil && !info.Mode().IsRegular() {
		err = fmt.Errorf("%q %w", path, errNotRegular)
	}
	if err != nil {
		return nil, nil, errors.Join(err, file.Close())
	}
	return file, info, nil
}

func sourceMetadata(file *os.File, info os.FileInfo) (history.File, error) {
	created, identity, err := fileCreationAndIdentity(file, info)
	return history.File{
		Path: file.Name(), Name: filepath.Base(file.Name()), Identity: identity, Size: info.Size(),
		CreatedAt: created, ModifiedAt: info.ModTime(),
	}, err
}

// CheckSources explicitly checks every source, including draining transfers.
func (s *Server) CheckSources() {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	files := make([]*sharedFile, 0, len(s.files))
	for _, f := range s.files {
		files = append(files, f)
	}
	s.inFlight.Add(1)
	s.mu.Unlock()
	s.checkFiles(files, false)
}

// scheduleChecks is called under s.mu or during server initialization.
func (s *Server) scheduleChecks(files []*sharedFile) {
	if len(files) != 0 {
		s.inFlight.Add(1)
		go s.checkFiles(files, true)
	}
}

func (s *Server) checkFiles(files []*sharedFile, pendingOnly bool) {
	defer s.inFlight.Done()
	for _, f := range files {
		// Pin only the item being checked. A slow disk must not keep
		// descriptors open on other drives. A foreground request may
		// already have verified this item while it was queued.
		s.mu.Lock()
		if f.refs == 0 || s.closed || (pendingOnly && (f.share.Revoked || f.share.Source.Kind != SourceWaiting)) ||
			(f.pendingVolume != nil && !f.pendingVolume.Mounted) {
			s.mu.Unlock()
			continue
		}
		f.refs++
		s.mu.Unlock()
		s.checkSource(f)
		s.mu.Lock()
		s.dropRef(f)
		s.mu.Unlock()
	}
}

// checkSource returns the link and source state after the check. The caller
// pins f. Blocking I/O only holds this generation's checkMu, so an old check
// cannot undo a newer observation or affect a new link.
func (s *Server) checkSource(f *sharedFile) (bool, SourceKind) {
	f.checkMu.Lock()
	defer f.checkMu.Unlock()
	s.mu.Lock()
	open := s.downloadOpen(f, time.Now())
	if f.file == nil {
		kind := f.share.Source.Kind
		event := f.pendingVolume
		f.pendingVolume = nil
		s.mu.Unlock()
		if !open {
			return false, kind
		}
		return s.openSource(f, kind == SourceWaiting, event)
	}
	if f.share.Source.Kind == SourceWaiting {
		// Accepted requests have to release the previous descriptor first.
		s.mu.Unlock()
		return open, SourceWaiting
	}
	s.mu.Unlock()
	held, status := f.inspectContent()
	if open && status.Kind == SourceUnavailable {
		// A stale descriptor can stay unreadable even after a remount.
		status = waitingSource(status.Detail)
	}
	if open && status.Kind == SourceOK {
		path, current, err := openRegularSource(f.file.Name())
		switch {
		case err != nil:
			status = sourcePathError(err)
			if status.Kind == SourceUnavailable && sourceDeletePending(f.file, err) {
				status = SourceStatus{Kind: SourceMissing}
			}
			if status.Kind == SourceMissing && f.volumeUnavailable() {
				status = waitingSource("原文件所在的存储位置不可用。")
			}
		default:
			switch {
			case !os.SameFile(held, current):
				status = SourceStatus{Kind: SourceReplaced}
				if f.volumeUnavailable() {
					status = waitingSource("原文件所在的存储位置不可用。")
				}
			case current.Size() != f.share.Size:
				status = SourceStatus{Kind: SourceModified}
			case !current.ModTime().Equal(f.share.ModifiedAt):
				status = timestampChanged
			}
			if err := path.Close(); err != nil && status.Kind == SourceOK {
				status = SourceStatus{Kind: SourceUnavailable, Detail: err.Error()}
			}
		}
	}
	s.mu.Lock()
	if f.share.Source.Kind == SourceWaiting {
		// A reader detected a write during the path check.
		status = f.share.Source
	}
	s.applySource(f, status)
	// With no other reader, recheck a timestamp change in this request.
	// Otherwise let accepted readers finish or abort before replacing the handle.
	if status.Kind == SourceWaiting && f.pendingVolume == nil && f.refs == 2 && s.downloadOpen(f, time.Now()) {
		s.closeErr = errors.Join(s.closeErr, f.file.Close())
		f.file = nil
		s.mu.Unlock()
		return s.openSource(f, true, nil)
	}
	defer s.mu.Unlock()
	return s.downloadOpen(f, time.Now()), f.share.Source.Kind
}

// An accepted transfer follows the open descriptor even if the path changes.
func (s *Server) checkDownloadContent(f *sharedFile) bool {
	_, status := f.inspectContent()
	if status.Kind == SourceOK {
		return true
	}
	s.mu.Lock()
	if f.contentChanged.Err() == nil {
		s.applySource(f, status)
	}
	s.mu.Unlock()
	return false
}

var timestampChanged = SourceStatus{Kind: SourceWaiting, Detail: "修改时间已变化，正在重新校验文件。"}

func (f *sharedFile) inspectContent() (os.FileInfo, SourceStatus) {
	if f.contentChanged.Err() != nil {
		return nil, SourceStatus{Kind: SourceModified}
	}
	held, err := f.file.Stat()
	if err != nil {
		return nil, SourceStatus{Kind: SourceUnavailable, Detail: err.Error()}
	}
	if held.Size() != f.share.Size {
		return held, SourceStatus{Kind: SourceModified}
	}
	if !held.ModTime().Equal(f.share.ModifiedAt) {
		return held, timestampChanged
	}
	return held, SourceStatus{Kind: SourceOK}
}

// applySource runs under s.mu. A confirmed content change interrupts readers
// even if the path had already been removed, replaced, or explicitly revoked.
func (s *Server) applySource(f *sharedFile, status SourceStatus) {
	if status.Kind == SourceWaiting && f.file != nil {
		f.cancelReaders()
	}
	if f.share.Revoked && status.Kind != SourceModified {
		return
	}
	f.share.Source = status
	switch status.Kind {
	case SourceModified:
		f.cancelReaders()
		s.retire(f)
	case SourceMissing, SourceReplaced:
		s.retire(f)
	}
}
