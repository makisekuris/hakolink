package desktop

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

func (a *application) view(c *ui.Context) {
	t := desktopTheme(c.Theme())
	c.SetTheme(t)
	a.finishPublication()

	var saved []history.Summary
	if a.history != nil {
		saved = a.history.Files()
	}
	var live []share.Share
	if a.server != nil {
		live = a.server.Snapshot()
	}
	files := filesByPath(saved, live)
	if a.sources != nil {
		a.sources.frame(c, files, a.tab == 0)
	}
	var logo ui.Element
	content := ui.Column(c).Fill().Gap(30).Children(func() {
		logo = a.windowHeader(c)
		ui.Column(c).Grow(1).Padding(0, 24, 18).Children(func() {
			a.transferTabs(c, files)
		})
	})
	if intro := a.startupMark; intro != nil && !intro.done {
		intro.overlay(c, content, logo)
	}
	a.fileDrawer(c, files)
	a.removeFileDialog(c)
	a.receiveRemoveDialog(c)
	a.receiveFormDialog(c)
	a.shareFormDialog(c)
	if a.links.open && a.server != nil {
		if a.links.file.Path != "" {
			a.checkDownloadDialog(c)
		}
		if a.links.open {
			a.shareLinks(c, a.server.Links)
		}
	}
	a.settingsPanel(c)
	if a.toast != "" {
		c.Toast(a.toast)
		a.toast = ""
	}
	ui.Modal(c, &a.problem.open, func() {
		ui.Text(c, a.problem.title).FontSize(17).Bold().Role(ui.RoleHeading)
		width, height := c.Size()
		ui.Scroll(c).Width(min(430, width-88)).MaxHeight(min(220, height/2)).Children(func() {
			ui.Text(c, a.problem.detail).Selectable()
		})
		desktopButton(c, "好", buttonPrimary, false).AlignSelf(ui.End).MinWidth(68).OnClick(func() { a.problem.open = false })
	}).Label(a.problem.title)
}

// A path has at most one live link. Requests accepted by an older revoked
// link can still be draining when that path is shared again.
func filesByPath(saved []history.Summary, live []share.Share) []share.Share {
	rows := make([]share.Share, 0, len(saved)+len(live))
	byPath := make(map[string]int, len(saved)+len(live))
	for _, summary := range saved {
		byPath[summary.File.Path] = len(rows)
		rows = append(rows, share.Share{
			File: summary.File, HasRequests: summary.HasRequests, UsedRequests: summary.UsedRequests,
			Completed: summary.Completed, BytesSent: summary.BytesSent,
		})
	}
	for _, link := range live {
		i, exists := byPath[link.Path]
		if !exists {
			i = len(rows)
			byPath[link.Path] = i
			rows = append(rows, share.Share{})
		}
		row := &rows[i]
		if !link.Revoked || (!hasShareLink(*row) && (row.Path == "" || link.File == row.File || link.SharedAt.After(row.SharedAt))) {
			row.File, row.Source = link.File, link.Source
			row.UsedRequests = link.UsedRequests
			row.ID, row.LinkPath, row.Revoked = link.ID, link.LinkPath, link.Revoked
		}
		row.Active = append(row.Active, link.Active...)
		row.HasRequests = row.HasRequests || link.HasRequests
		// Saved totals already include every terminated request, including
		// requests completed under a currently published link.
		if i >= len(saved) {
			row.Completed += link.Completed
			row.BytesSent += link.BytesSent
		}
	}
	slices.SortFunc(rows, func(a, b share.Share) int {
		if cmp := strings.Compare(a.Name, b.Name); cmp != 0 {
			return cmp
		}
		return strings.Compare(a.Path, b.Path)
	})
	return rows
}

func byteSize(n uint64) string {
	return transferfmt.Bytes(float64(n))
}
