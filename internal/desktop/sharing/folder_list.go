package sharing

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/transferfmt"
)

func (r folderRow) inGroup() bool {
	return r.item.Saved != nil && r.item.Saved.Membership.GroupID != ""
}

func (v View) folderChecklist(c *ui.Context, d *folderImport) {
	t := c.Theme()
	n := d.counts
	state := checkState(n.chosen-n.moves, n.fresh+n.ungrouped)
	ui.CheckboxState(c.Key("all"), &state, locales.FolderSelectNewAndUngrouped()).Disabled(n.fresh+n.ungrouped == 0).
		OnChange(func() {
			for i, row := range d.rows {
				if !row.inGroup() {
					d.rows[i].picked = state == ui.CheckOn
				}
			}
			d.recount()
		})
	groups := make(map[string]string, len(v.groups))
	for _, group := range v.groups {
		groups[group.ID] = group.Name
	}
	count := len(d.issues) + len(d.rows)
	ui.List(c.Key("checklist"), &d.list, count, func(i int) {
		if i < len(d.issues) {
			d.failedRow(c, i)
			return
		}
		row := &d.rows[i-len(d.issues)]
		text := locales.FolderNewFile()
		disabled := false
		switch saved := row.item.Saved; {
		case row.inGroup() && saved.Membership.GroupID == d.target.ID:
			text, disabled = locales.FolderAlreadyInGroup(), true
		case row.inGroup():
			text = locales.FolderFromGroup(groups[saved.Membership.GroupID])
		case saved != nil:
			text = locales.FolderUngrouped()
		}
		check := ui.Checkbox(c, &row.picked, "").Label(locales.FolderImportFile(row.relative)).Disabled(disabled).
			Description(text).Padding(8).Radius(6).Tooltip(row.item.Path).OnChange(d.recount)
		if check.Hovered() || row.picked {
			check.Background(t.SurfaceHover)
		}
		check.Children(func() {
			ui.Text(c, row.relative).SingleLine().TruncateMiddle().Grow(1).Basis(0).MinWidth(0)
			ui.Text(c, transferfmt.ByteSize(uint64(row.item.Info.Size()))).FontSize(12).
				TextColor(t.TextMuted).SingleLine()
			ui.Text(c, text).FontSize(12).TextColor(t.TextMuted).SingleLine().
				TruncateMiddle().Tooltip(text).MaxWidth(125)
		})
	}).Label(locales.FolderImportList()).Height(258).Shrink(1).Padding(4).Border(1, t.Border).Radius(8)
	components.DialogActions(c, func() {
		folderSelectionCount(c, n)
		components.Button(c, locales.FolderBackToSettings(), components.Primary, false).OnClick(func() { d.details = false })
	})
}

func (d *folderImport) failedRow(c *ui.Context, i int) {
	f := d.issues[i]
	ui.Column(c).Gap(3).Padding(7, 8).Children(func() {
		ui.Text(c, d.relative(f.Path)).SingleLine().TruncateMiddle().FontWeight(550).Tooltip(f.Path)
		reason := locales.Error(f.Err)
		ui.Text(c, reason).FontSize(12).TextColor(c.Theme().Danger).MaxLines(2).TruncateMiddle().Tooltip(reason)
	})
}

func (v View) folderReceipt(c *ui.Context, d *folderImport) {
	ui.Text(c, locales.FolderImportReceipt(d.receipt.Imported, len(d.issues))).Role(ui.RoleStatus).MaxLines(2).TruncateMiddle()
	ui.List(c.Key("failures"), &d.list, len(d.issues), func(i int) {
		d.failedRow(c, i)
	}).Label(locales.FolderSkippedList()).Height(215).Shrink(1).Border(1, c.Theme().Border).Radius(8)
	components.DialogActions(c, func() {
		components.Button(c, locales.FolderDone(), components.Primary, false).OnClick(v.nextFolder)
	})
}
