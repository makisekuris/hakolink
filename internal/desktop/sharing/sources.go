package sharing

import (
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

// The window owns these results. Each saved version gets a separate slot.
// A worker finishing after a removal or republication can only update its old slot.
type archiveSources struct {
	update          func(func())
	files           map[history.File]*share.SourceStatus
	running, queued bool
	visible         bool
	next            time.Time
}

const archiveCheckInterval = 30 * time.Second

var sourceProblemMark = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2.2" stroke-linecap="round"><circle cx="12" cy="12" r="9.5"/>
	<path d="M12 7v6"/><circle cx="12" cy="16.5" r="1.2" fill="currentColor" stroke="none"/></svg>`))

// WatchSources initializes the archived-source slots and starts the first
// check. The callback must schedule work on the UI thread.
func (p *Panel) WatchSources(update func(func()), saved []history.Summary, live []share.Share) {
	p.sources = &archiveSources{update: update, visible: true, next: time.Now().Add(archiveCheckInterval)}
	p.sources.merge(FilesByPath(saved, live))
	p.sources.refresh()
}

// RefreshSources starts a source check immediately, or queues one behind the
// currently running check.
func (p *Panel) RefreshSources() {
	if p.sources != nil {
		p.sources.refresh()
	}
}

func (s *archiveSources) merge(rows []share.Share) bool {
	archived := make(map[history.File]*share.SourceStatus)
	added := false
	for i := range rows {
		row := &rows[i]
		if hasShareLink(*row) {
			continue
		}
		status := s.files[row.File]
		if status == nil {
			status = new(share.SourceStatus)
			// A revoked link may still have readers. Show a problem already
			// observed by the server while the fresh path check is running.
			if row.Revoked && row.Source.Kind != share.SourceOK {
				*status = row.Source
			}
			added = true
		}
		archived[row.File] = status
		row.Source = *status
	}
	s.files = archived
	return added
}

func (s *archiveSources) frame(c *ui.Context, rows []share.Share, shareTab bool) {
	added := s.merge(rows)
	now := c.Now()
	visible := shareTab && !c.WindowHidden()
	if added || (visible && (!s.visible || !now.Before(s.next))) {
		s.refresh()
		s.next = now.Add(archiveCheckInterval)
	}
	s.visible = visible
	if visible && len(s.files) > 0 {
		c.After(s.next.Sub(now))
	}
}

func (s *archiveSources) refresh() {
	if len(s.files) == 0 {
		return
	}
	if s.running {
		s.queued = true
		return
	}
	s.running = true
	files := s.files
	go func() {
		results := make(map[*share.SourceStatus]share.SourceStatus, len(files))
		for file, slot := range files {
			results[slot] = share.CheckSource(file)
		}
		s.update(func() {
			for slot, result := range results {
				*slot = result
			}
			s.running = false
			if s.queued {
				s.queued = false
				s.refresh()
			}
		})
	}()
}

// WatchSharedSources keeps active and draining links' source snapshots fresh.
func WatchSharedSources(server *share.Server, done <-chan struct{}) {
	timer := time.NewTicker(2 * time.Second)
	defer timer.Stop()
	for {
		select {
		case <-done:
			return
		case <-timer.C:
			server.CheckSources()
		}
	}
}

// SourceReason turns a source status into the explanation shown by the desktop.
func SourceReason(status share.SourceStatus) string {
	switch status.Kind {
	case share.SourceWaiting:
		if status.Detail != "" {
			return status.Detail
		}
		return "正在等待源文件恢复。"
	case share.SourceMissing:
		return "原路径下找不到文件，文件可能已移动或删除。"
	case share.SourceReplaced:
		return "原路径指向的文件已被替换。"
	case share.SourceModified:
		return "文件已修改，与上次共享的版本不同。"
	case share.SourceUnavailable:
		if status.Detail != "" {
			return "暂时无法读取源文件。\n" + status.Detail
		}
		return "暂时无法读取源文件。"
	default:
		return ""
	}
}

// SourceProblem returns the title and detail used by the desktop's source
// problem dialog for a saved file.
func SourceProblem(file history.File, reason string) (title, detail string) {
	return "源文件问题", reason + "\n\n" + file.Path
}
