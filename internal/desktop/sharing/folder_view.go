package sharing

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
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
	title := "从文件夹导入"
	if d.receipt != nil {
		title = "导入结果"
	} else if d.details {
		title = "文件清单"
	}
	ui.Modal(c.Key("folder-import"), &d.open, func() {
		components.DialogTitle(c, title)
		ui.Row(c).Gap(7).AlignItems(ui.Center).Shrink(0).Children(func() {
			components.FolderOpenIcon(c)
			ui.Text(c, filepath.Base(d.root)).SingleLine().TruncateMiddle().FontWeight(600).
				Grow(1).MinWidth(0).Tooltip(d.root)
			if d.receipt == nil && d.scan == nil {
				ui.Textf(c, "%d 个文件", len(d.rows)).TextColor(c.Theme().TextMuted).FontSize(13)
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
	}).Width(500).Label(title)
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
		ui.Text(c, "只导入本次选中的文件，子文件夹中的文件会平铺到同一分组。").
			FontSize(13).TextColor(t.TextMuted)
		ui.Row(c).Gap(20).Children(func() {
			ui.Checkbox(c, &d.options.Recursive, "包含子文件夹").OnChange(d.rescan)
			ui.Checkbox(c, &d.options.IncludeHidden, "包含隐藏文件").OnChange(d.rescan)
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "目标分组").FontWeight(600)
			v.folderTarget(c, d)
			if d.target.ID == "" {
				ui.TextInput(c.Key("new-name"), &d.name).Height(34).Label("分组名称").Placeholder("分组名称").
					Grow(1).Basis(0).MinWidth(0).OnChange(func() { d.issue = "" })
			}
		})
		if d.scan != nil {
			ui.Text(c, "正在扫描文件夹…").Role(ui.RoleStatus).FontSize(13).TextColor(t.TextMuted)
			return
		}
		if n.newChosen > 0 {
			limits, valid = shareLimitFields(c, &d.lifetimeHours, &d.maxRequests, "仅对每个新文件生效。", false)
		}
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(3).Grow(1).MinWidth(0).Children(func() {
				if len(d.rows) == 0 {
					ui.Text(c, "没有可导入的文件").FontSize(13).TextColor(t.TextMuted)
				} else {
					text := fmt.Sprintf("新文件 %d · 未分组 %d · 其他分组 %d", n.fresh, n.ungrouped, n.other)
					if n.duplicate > 0 {
						text += fmt.Sprintf(" · 本组已有 %d", n.duplicate)
					}
					ui.Text(c, text).FontSize(13).TextColor(t.TextMuted)
				}
				if len(d.issues) > 0 {
					ui.Textf(c, "已跳过 %d 个文件或目录，原因见清单", len(d.issues)).FontSize(13).TextColor(t.Danger)
				}
			})
			components.Button(c, "查看清单", components.Outline, len(d.rows)+len(d.issues) == 0).OnClick(func() {
				d.details = true
			})
		})
		if n.ungrouped+n.other > 0 {
			ui.Text(c, "已有文件保留共享状态和限制。其他分组的文件需手动勾选才会移入。").
				FontSize(13).TextColor(t.TextMuted)
		}
		if d.issue != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, d.issue).Role(ui.RoleAlert).FontSize(13).TextColor(t.Danger).MaxLines(3).
					TruncateMiddle().Tooltip(d.issue).Grow(1).MinWidth(0)
				components.Button(c, "重新扫描", components.Outline, false).OnClick(d.rescan)
			})
		}
	})
	if d.target.Link.Enabled && n.chosen > 0 && d.scan == nil {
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
			folderSelectionCount(c, n)
		}
		components.Button(c, "取消", components.Outline, false).OnClick(v.closeFolder)
		disabled := d.scan != nil || !valid || n.chosen == 0 || (d.target.ID == "" && strings.TrimSpace(d.name) == "")
		components.Button(c, "确认导入", components.Primary, disabled).OnClick(func() {
			d.submit(v.Server(), limits)
		})
	})
}

func folderSelectionCount(c *ui.Context, n folderCounts) {
	ui.Textf(c, "已选 %d 个 · %s", n.chosen, transferfmt.ByteSize(n.bytes)).FontSize(13).TextColor(c.Theme().TextMuted).
		Grow(1).AlignSelf(ui.Center).FontFeatures("tnum")
}

func (v View) folderTarget(c *ui.Context, d *folderImport) {
	label := "新建分组"
	if d.target.ID != "" {
		label = d.target.Name
	}
	button := components.ButtonBase(c.Key("target"), components.Outline, len(v.groups) == 0).
		Label("目标分组").Tooltip(label).Padding(5, 10).Gap(10).Height(34)
	if d.target.ID != "" {
		button.Grow(1).Basis(0).MinWidth(0).Justify(ui.SpaceBetween)
	}
	button.Children(func() {
		ui.Text(c, label).SingleLine().TruncateMiddle().Shrink(1)
		ui.Icon(c, groupChevron).Size(14, 14).Rotate(90).AccessHidden(true)
	}).PopoverMenuButton(func(m *ui.Menu) {
		if m.Item("新建分组").Radio(d.target.ID == "").Chosen() {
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
	ui.Textf(c, "正在校验文件 %d / %d", done, n.chosen).Role(ui.RoleStatus)
	ui.Progress(c, float64(done)/float64(n.chosen)).Label("导入进度").Height(5)
	components.DialogActions(c, func() {
		components.Button(c, "取消导入", components.Outline, d.stopping).OnClick(d.stopImport)
	})
}
