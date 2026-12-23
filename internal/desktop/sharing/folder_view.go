package sharing

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/history"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

type folderCounts struct {
	fresh, ungrouped, other, duplicate int
	chosen, newChosen, moves           int
	existing                           map[string]bool
	bytes                              uint64
}

// Recompute only on selection changes. Rendering a long list should only
// visit the rows in the viewport.
func (d *folderImport) recount() {
	n := folderCounts{existing: make(map[string]bool)}
	for _, row := range d.rows {
		item := row.item
		switch {
		case item.Saved == nil:
			n.fresh++
		case item.Saved.Membership.GroupID == "":
			n.ungrouped++
		case item.Saved.Membership.GroupID == d.target.ID:
			n.duplicate++
		default:
			n.other++
		}
		if !row.inGroup() {
			// A deselection survives hiding and showing its parent directory.
			if row.picked {
				delete(d.excluded, item.Path)
			} else {
				d.excluded[item.Path] = true
			}
		}
		if row.picked {
			n.chosen++
			n.bytes += uint64(item.Info.Size())
			if item.Saved == nil {
				n.newChosen++
			} else {
				n.existing[item.Path] = true
			}
			if row.inGroup() {
				n.moves++
			}
		}
	}
	d.counts = n
}

func (v View) folderDialog(c *ui.Context, files []share.Share) {
	d := v.folder
	if d == nil {
		return
	}
	title := locales.FolderImport()
	if d.receipt != nil {
		title = locales.FolderImportResult()
	} else if d.details {
		title = locales.FolderFileList()
	}
	ui.Modal(c.Key("folder-import"), &d.open, func() {
		components.DialogTitle(c, title)
		ui.Row(c).Gap(7).AlignItems(ui.Center).Shrink(0).Children(func() {
			components.FolderOpenIcon(c)
			ui.Text(c, filepath.Base(d.root)).SingleLine().TruncateMiddle().FontWeight(600).
				Grow(1).MinWidth(0).Tooltip(d.root)
			if d.receipt == nil && d.scan == nil {
				ui.Text(c, locales.FolderFileCount(len(d.rows))).TextColor(c.Theme().TextMuted).FontSize(13).
					SingleLine().Shrink(0)
			}
		})
		switch {
		case d.receipt != nil:
			v.folderReceipt(c, d)
		case d.commit != nil:
			d.showProgress(c)
		case d.details:
			v.folderChecklist(c, d)
		default:
			v.folderConfig(c, d, files)
		}
	}).Width(components.FormDialogWidth).Label(title)
	if v.folder == d && !d.open {
		switch {
		case d.commit != nil:
			d.open = true
			d.stopImport()
		case d.details:
			d.open, d.details = true, false
		default:
			v.closeFolder()
		}
	}
}

func (v View) folderConfig(c *ui.Context, d *folderImport, files []share.Share) {
	t := c.Theme()
	n := d.counts
	var limits history.ShareLimits
	valid := true
	components.DialogBody(c.Key("folder-settings")).Children(func() {
		ui.Text(c, locales.FolderDescription()).MaxLines(2).TruncateMiddle().
			FontSize(13).TextColor(t.TextMuted)
		ui.Row(c).Wrap().GapX(20).GapY(6).Children(func() {
			ui.Checkbox(c, &d.options.Recursive, locales.FolderIncludeSubfolders()).OnChange(d.rescan)
			ui.Checkbox(c, &d.options.IncludeHidden, locales.FolderIncludeHidden()).OnChange(d.rescan)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.FolderTargetGroup()).FontWeight(600).Shrink(0)
			v.folderTarget(c, d)
			if d.target.ID == "" {
				ui.TextInput(c.Key("new-name"), &d.name).Height(34).Label(locales.GroupName()).Placeholder(locales.GroupName()).
					Grow(1).Basis(0).MinWidth(0).OnChange(func() { d.issue = nil })
			}
		})
		if d.scan != nil {
			ui.Text(c, locales.FolderScanning()).Role(ui.RoleStatus).FontSize(13).TextColor(t.TextMuted)
			return
		}
		if n.newChosen > 0 {
			limits, valid = shareLimitFields(c, &d.lifetimeHours, &d.maxRequests, locales.FolderNewFileLimits(), false)
		}
		ui.Column(c).Gap(3).Children(func() {
			if len(d.rows) == 0 {
				ui.Text(c, locales.FolderNoFiles()).FontSize(13).TextColor(t.TextMuted)
			} else {
				text := locales.FolderSummary(n.fresh, n.ungrouped, n.other)
				if n.duplicate > 0 {
					text += locales.FolderExistingSummary(n.duplicate)
				}
				ui.Text(c, text).FontSize(13).TextColor(t.TextMuted).SingleLine().TruncateMiddle().Tooltip(text)
			}
			if len(d.issues) > 0 {
				ui.Text(c, locales.FolderSkippedSummary(len(d.issues))).FontSize(13).TextColor(t.Danger).
					SingleLine().TruncateMiddle()
			}
		})
		if n.ungrouped+n.other > 0 {
			ui.Text(c, locales.FolderExistingNotice()).MaxLines(2).TruncateMiddle().
				FontSize(13).TextColor(t.TextMuted)
		}
		if d.issue != nil {
			issue := locales.Error(d.issue)
			if errors.Is(d.issue, context.Canceled) {
				issue = locales.FolderImportCanceled()
			}
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, issue).Role(ui.RoleAlert).FontSize(13).TextColor(t.Danger).MaxLines(3).
					TruncateMiddle().Tooltip(issue).Grow(1).MinWidth(0)
				components.Button(c, locales.FolderRescan(), components.Outline, false).OnClick(d.rescan)
			})
		}
	})
	if d.target.ID != "" && n.chosen > 0 && d.scan == nil {
		visible := n.newChosen
		for _, file := range files {
			if n.existing[file.Path] && file.Published() {
				visible++
			}
		}
		groupVisibilityNotice(c, visible)
	}
	components.DialogActions(c, func() {
		if d.scan == nil {
			components.Button(c, locales.FolderViewList(), components.Outline, len(d.rows)+len(d.issues) == 0).OnClick(func() {
				d.details = true
			})
			folderSelectionCount(c, n)
		}
		components.Button(c, locales.CommonCancel(), components.Outline, false).OnClick(v.closeFolder)
		disabled := d.scan != nil || !valid || n.chosen == 0 || (d.target.ID == "" && strings.TrimSpace(d.name) == "")
		components.Button(c, locales.FolderConfirmImport(), components.Primary, disabled).OnClick(func() {
			d.submit(v.Server(), limits)
		})
	})
}

func folderSelectionCount(c *ui.Context, n folderCounts) {
	text := locales.FolderSelectionCount(n.chosen, transferfmt.ByteSize(n.bytes))
	ui.Text(c, text).FontSize(13).TextColor(c.Theme().TextMuted).SingleLine().TruncateMiddle().
		Tooltip(text).Grow(1).AlignSelf(ui.Center).FontFeatures("tnum").MinWidth(0)
}

func (v View) folderTarget(c *ui.Context, d *folderImport) {
	label := locales.GroupNew()
	if d.target.ID != "" {
		label = d.target.Name
	}
	button := components.ButtonBase(c.Key("target"), components.Outline, len(v.groups) == 0).
		Label(locales.FolderTargetGroup()).Tooltip(label).Padding(5, 10).Gap(10).Height(34)
	if d.target.ID != "" {
		button.Grow(1).Basis(0).MinWidth(0).Justify(ui.SpaceBetween)
	}
	button.Children(func() {
		ui.Text(c, label).SingleLine().TruncateMiddle().Shrink(1)
		ui.Icon(c, groupChevron).Size(14, 14).Rotate(90).AccessHidden(true)
	}).PopoverMenuButton(func(m *ui.Menu) {
		if m.Item(locales.GroupNew()).Radio(d.target.ID == "").Chosen() {
			d.changeTarget(history.Group{})
		}
		m.Separator()
		for _, group := range v.groups {
			if m.Item(group.Name).ID(group.ID).Radio(d.target.ID == group.ID).Chosen() {
				d.changeTarget(group)
			}
		}
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomStart, Self: ui.AnchorTopStart})
}

func (d *folderImport) stopImport() {
	d.stopping = true
	d.cancel()
}

func (d *folderImport) showProgress(c *ui.Context) {
	n := d.counts
	done := d.progress.Load()
	ui.Text(c, locales.FolderVerifying(int(done), n.chosen)).Role(ui.RoleStatus).SingleLine().TruncateMiddle()
	ui.Progress(c, float64(done)/float64(n.chosen)).Label(locales.FolderImportProgress()).Height(5)
	components.DialogActions(c, func() {
		components.Button(c, locales.FolderCancelImport(), components.Outline, d.stopping).OnClick(d.stopImport)
	})
}
