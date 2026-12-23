package sharing

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

// The window owns these results. Each saved version gets a separate slot.
// A worker finishing after a removal or republication can only update its old slot.
type archiveSources struct {
	update func(func())
	files  map[history.File]*archiveSourceSlot
}

type archiveSourceSlot struct {
	status   share.SourceStatus
	checking bool
}

var sourceProblemMark = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2.2" stroke-linecap="round"><circle cx="12" cy="12" r="9.5"/>
	<path d="M12 7v6"/><circle cx="12" cy="16.5" r="1.2" fill="currentColor" stroke="none"/></svg>`))

// WatchSources initializes the archived-source slots and starts the first
// check. The callback must schedule work on the UI thread.
func (p *Panel) WatchSources(update func(func()), saved []history.Summary, live []share.Share) {
	p.sources = &archiveSources{
		update: update,
		files:  make(map[history.File]*archiveSourceSlot),
	}
	p.sources.merge(FilesByPath(saved, live))
	p.sources.refresh()
}

func (s *archiveSources) merge(rows []share.Share) {
	if s.files == nil {
		s.files = make(map[history.File]*archiveSourceSlot)
	}
	archived := make(map[history.File]*archiveSourceSlot)
	for i := range rows {
		row := &rows[i]
		if hasShareLink(*row) {
			continue
		}
		slot := s.files[row.File]
		if slot == nil {
			slot = new(archiveSourceSlot)
			// A revoked link may still have readers. Preserve the last source
			// observation instead of starting a new check as a side effect of
			// rendering the row.
			if row.Source.Kind != share.SourceUnchecked {
				slot.status = row.Source
			}
		}
		archived[row.File] = slot
		row.Source = slot.status
	}
	s.files = archived
}

func (s *archiveSources) refresh() {
	var files map[history.File]*archiveSourceSlot
	for file, slot := range s.files {
		if !slot.checking {
			if files == nil {
				files = make(map[history.File]*archiveSourceSlot)
			}
			slot.checking = true
			files[file] = slot
		}
	}
	s.refreshFiles(files)
}

func (s *archiveSources) refreshFiles(files map[history.File]*archiveSourceSlot) {
	if len(files) == 0 {
		return
	}
	go func() {
		results := make(map[history.File]share.SourceStatus, len(files))
		for file := range files {
			results[file] = share.CheckSource(file)
		}
		s.update(func() {
			for file, slot := range files {
				if current := s.files[file]; current != slot {
					continue
				}
				slot.status = results[file]
				slot.checking = false
			}
		})
	}()
}

// VolumeChanged updates only archived rows affected by a storage event. The
// event arrives on the UI thread; mount checks run independently so a slow
// volume cannot delay checks for other rows.
func (p *Panel) VolumeChanged(event share.VolumeEvent) {
	s := p.sources
	if s == nil {
		return
	}
	var mounted map[history.File]*archiveSourceSlot
	for file := range s.files {
		if !event.Affects(file.Path, "") {
			continue
		}
		if !event.Mounted {
			// Replacing the slot fences a result from a check that started
			// before the unmount notification.
			s.files[file] = &archiveSourceSlot{status: share.SourceStatus{Kind: share.SourceMissing}}
			continue
		}
		fresh := &archiveSourceSlot{status: share.SourceStatus{Kind: share.SourceUnchecked}, checking: true}
		s.files[file] = fresh
		if mounted == nil {
			mounted = make(map[history.File]*archiveSourceSlot)
		}
		mounted[file] = fresh
	}
	s.refreshFiles(mounted)
}

func (s *archiveSources) checking(file history.File) bool {
	slot := s.files[file]
	return slot != nil && slot.checking
}

// SourceReason turns a source status into the explanation shown by the desktop.
func SourceReason(status share.SourceStatus) string {
	switch status.Kind {
	case share.SourceWaiting:
		if status.Err != nil {
			return locales.SourceResume(locales.Error(status.Err))
		}
		return locales.ShareWaitingSource()
	case share.SourceMissing:
		return locales.ShareSourceMissing()
	case share.SourceReplaced:
		return locales.ShareSourceReplaced()
	case share.SourceModified:
		return locales.ShareSourceChanged()
	case share.SourceUnavailable:
		if status.Err != nil {
			return locales.ShareSourceUnavailable() + "\n" + locales.Error(status.Err)
		}
		return locales.ShareSourceUnavailable()
	default:
		return ""
	}
}

// SourceProblem returns the title and detail used by the desktop's source
// problem dialog for a saved file.
func SourceProblem(file history.File, reason string) (title, detail string) {
	return locales.ShareSourceProblem(), reason + "\n\n" + file.Path
}
