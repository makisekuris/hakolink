package share

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"hakolink/internal/history"
)

func expired(file history.File, now time.Time) bool {
	hours := file.Limits.LifetimeHours
	return hours > 0 && !now.Before(file.SharedAt.Add(time.Duration(hours)*time.Hour))
}

func restorableLinks(rows []history.Summary, now time.Time) []history.Summary {
	return slices.DeleteFunc(rows, func(row history.Summary) bool {
		limit := row.File.Limits.MaxRequests
		return !row.Link.Enabled || expired(row.File, now) || (limit > 0 && row.UsedRequests >= limit)
	})
}

func waitingSource(detail string) SourceStatus {
	return SourceStatus{Kind: SourceWaiting, Detail: detail + " 校验通过后将自动恢复共享。"}
}

// An individual rename on a mounted volume still revokes a live link.
// Losing the parent directory or the mount itself suspends it instead.
func (f *sharedFile) volumeUnavailable() bool {
	dir := filepath.Dir(f.share.Path)
	if _, err := os.Stat(dir); err != nil {
		return true
	}
	if f.link.VolumeID == "" {
		return false
	}
	volume, _, err := locateVolume(dir)
	return err != nil || volume != f.link.VolumeID
}

func (f *sharedFile) openForRestore(recovering bool, event *VolumeEvent) (*os.File, os.FileInfo, error) {
	path := f.share.Path
	if event != nil && event.Mounted && event.VolumeID != "" && event.VolumeID == f.link.VolumeID {
		// A known returning drive supplies its root directly. Do not probe
		// other mounted disks looking for the file.
		path = filepath.Join(event.Root, filepath.FromSlash(f.link.RelativePath))
	} else if recovering && f.link.VolumeID != "" && (event == nil || !event.Mounted) {
		volume, _, err := locateVolume(path)
		if err != nil || volume != f.link.VolumeID {
			// A volume ID helps find a moved mount. If it changed, the
			// original path is still a candidate for full source checks.
			resolved, resolveErr := resolveVolume(f.link.VolumeID, f.link.RelativePath)
			if resolveErr == nil {
				path = resolved
			} else if err != nil || !errors.Is(resolveErr, os.ErrNotExist) {
				return nil, nil, resolveErr
			}
		}
	}
	return openRegularSource(path)
}

func (f *sharedFile) verifySource(file *os.File, info os.FileInfo, recovering bool) (history.File, SourceStatus) {
	meta, err := sourceMetadata(file, info)
	if err != nil {
		return meta, waitingSource(err.Error())
	}
	otherVolume := false
	if f.link.VolumeID != "" && (recovering || compareSource(f.share.File, meta).Kind != SourceOK) {
		volume, relative, err := locateVolume(file.Name())
		if err != nil {
			return meta, waitingSource(err.Error())
		}
		otherVolume = volume != f.link.VolumeID
		if file.Name() != f.share.Path && (otherVolume || relative != f.link.RelativePath) {
			return meta, waitingSource("未找到原来的存储卷。")
		}
	}
	// A remount can change file IDs. An idle link on the same volume
	// must still refer to the file selected by the owner.
	if !recovering && !otherVolume && !f.share.File.MatchesIdentity(meta) {
		return meta, SourceStatus{Kind: SourceReplaced}
	}
	// A file can change while the drive is idle without a mount event.
	// Sample each freshly opened descriptor, even with unchanged metadata.
	digest, err := fingerprint(file, info)
	if err != nil {
		return meta, waitingSource(err.Error())
	}
	if !matchesSource(f.share.File, meta, f.link, digest) {
		if otherVolume {
			return meta, waitingSource("当前存储卷上的文件与原文件不符，正在等待原存储卷。")
		}
		return meta, SourceStatus{Kind: SourceModified}
	}
	meta.SharedAt, meta.Limits = f.share.SharedAt, f.share.Limits
	return meta, SourceStatus{Kind: SourceOK}
}

// The caller holds checkMu and a reference. Only install a descriptor if
// this publication is still enabled and unexpired after the filesystem I/O.
func (s *Server) openSource(f *sharedFile, recovering bool, event *VolumeEvent) (bool, SourceKind) {
	file, info, err := f.openForRestore(recovering, event)
	var meta history.File
	var status SourceStatus
	if err != nil {
		status = sourcePathError(err)
		if status.Kind == SourceMissing && (recovering || f.volumeUnavailable()) {
			status = waitingSource("暂时找不到原文件或存储卷。")
		} else if recovering && status.Kind == SourceUnavailable {
			status = waitingSource(status.Detail)
		}
	} else {
		meta, status = f.verifySource(file, info, recovering)
	}
	refresh := status.Kind == SourceOK && meta != f.share.File
	if refresh {
		s.historyMu.Lock()
		defer s.historyMu.Unlock()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// A newer mount notification supersedes the result of this read.
	if s.downloadOpen(f, time.Now()) && f.pendingVolume == nil {
		if refresh {
			if err := s.store.RefreshSource(f.share.Path, meta); err != nil {
				status = waitingSource(fmt.Sprintf("无法更新共享记录（%v）。", err))
			} else if meta.Path != f.share.Path {
				delete(s.byPath, f.share.Path)
				s.byPath[meta.Path] = f
			}
		}
		if status.Kind == SourceOK {
			f.file, file = file, nil
			f.share.File = meta
			if f.contentChanged.Err() != nil {
				f.contentChanged, f.cancelReaders = context.WithCancel(context.Background())
			}
		}
		s.applySource(f, status)
	}
	if file != nil {
		s.closeErr = errors.Join(s.closeErr, file.Close())
	}
	return s.downloadOpen(f, time.Now()), f.share.Source.Kind
}
