package share

import (
	"errors"
	"log"
	"slices"
	"time"

	"hakolink/internal/history"
)

// Only a response that will send a file body needs admission. HEAD, page
// views and conditional responses leave the allowance and history untouched.
type downloadAdmission uint8

const (
	noDownload downloadAdmission = iota
	downloadAccepted
	downloadClosed
	downloadBusy
	downloadUnavailable
)

// A response can still send bytes after removal without a history reservation.
func (t *Transfer) tracked() bool { return t.DownloadID != "" }

func (t *Transfer) attempt(userAgent string) history.Attempt {
	return history.Attempt{
		IP: t.IP, UserAgent: userAgent, StartedAt: t.StartedAt,
		Offset: t.Offset, BytesSent: t.BytesSent, TotalBytes: t.TotalBytes,
	}
}

// beginDownload reserves the allowance and history together across all listeners.
func (s *Server) beginDownload(f *sharedFile, t *Transfer, userAgent string, group *groupDownload) downloadAdmission {
	s.historyMu.Lock()
	defer s.historyMu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return downloadClosed
	}
	limits := f.share.Limits
	if (group != nil || limits != (history.ShareLimits{})) && !s.downloadOpen(f, time.Now()) {
		return downloadClosed
	}
	// A drive can disconnect between source verification and the first
	// response header. Do not reserve a download for a stale handle.
	if f.contentChanged.Err() != nil {
		return downloadUnavailable
	}
	if limits.SingleUse() && len(f.active) > 0 {
		return downloadBusy
	}
	// An unlimited download accepted before removal can finish without
	// recreating the history that the owner just deleted.
	if !f.removed {
		var id string
		var err error
		if group != nil {
			id, err = s.store.BeginGroupDownload(group.key, group.member(f), t.attempt(userAgent))
			if errors.Is(err, history.ErrGroupMemberChanged) {
				return downloadClosed
			}
		} else {
			id, err = s.store.Begin(f.share.File, t.attempt(userAgent))
		}
		if err != nil {
			log.Printf("保存下载次数失败（%v）", err)
			return downloadUnavailable
		}
		t.DownloadID = id
		t.eventID = s.watch.start(TransferEvent{Name: f.share.Name, IP: t.IP, Total: int64(t.TotalBytes)})
		f.active = append(f.active, t)
	}
	if limits.MaxRequests > 1 {
		f.share.UsedRequests++
		if f.share.UsedRequests == limits.MaxRequests {
			s.revoke(f)
		}
	}
	return downloadAccepted
}

func (s *Server) recordSent(f *sharedFile, t *Transfer, n int) {
	s.mu.Lock()
	f.share.BytesSent += uint64(n)
	t.BytesSent += uint64(n)
	if t.eventID != 0 {
		s.watch.active[t.eventID].Bytes = t.BytesSent
	}
	s.mu.Unlock()
}

func (s *Server) finishDownload(f *sharedFile, t *Transfer, userAgent string, complete bool) {
	s.mu.Lock()
	attempt := t.attempt(userAgent)
	attempt.EndedAt = time.Now()
	switch {
	case f.pendingVolume != nil:
		attempt.Status = history.Interrupted
	case f.contentChanged.Err() != nil:
		attempt.Status = history.SourceModified
	case complete:
		attempt.Status = history.Completed
	case s.closed:
		attempt.Status = history.Stopped
	default:
		attempt.Status = history.Interrupted
	}
	f.share.HasRequests = true
	if f.share.Limits.SingleUse() && attempt.Status == history.Completed {
		f.share.UsedRequests++
		s.revoke(f)
	}
	s.mu.Unlock()

	// Keep the live reader visible until its history entry is available.
	// Other downloads can update their progress while the store saves it.
	s.historyMu.Lock()
	if !f.removed {
		if err := s.store.Finish(t.DownloadID, f.share.File, attempt); err != nil {
			log.Printf("保存下载记录失败（%v）", err)
		}
	}
	s.historyMu.Unlock()

	s.mu.Lock()
	if t.eventID != 0 {
		var failure string
		if attempt.Status != history.Completed {
			failure = string(attempt.Status)
		}
		s.watch.finish(t.eventID, "", failure)
	}
	index := slices.Index(f.active, t)
	f.active = slices.Delete(f.active, index, index+1)
	if attempt.Status == history.Completed {
		f.share.Completed++
	}
	s.mu.Unlock()
}
