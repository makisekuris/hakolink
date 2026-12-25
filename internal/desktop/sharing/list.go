package sharing

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

// List renders the shared-file queue. blockDrops is owned by the parent view:
// external modals such as Settings and link dialogs prevent file drops, while
// this panel also blocks drops behind its own drawer, removal dialog, or form.
func (v View) List(c *ui.Context, files []share.Share, blockDrops bool) {
	p := v.Panel
	running := v.Server() != nil
	zone := ui.Column(c).Grow(1)
	allowDrops := !blockDrops && !p.busy() && !p.drawer.open && !p.removal.open
	allowPaths := running && allowDrops && p.selected == nil
	pathHint := ui.Local(zone, "file-drop-hint", func() string { return "" })
	if !allowPaths {
		*pathHint = ""
	}
	zone.Children(func() {
		hint := "启动服务后可添加文件"
		if running {
			hint = "将文件或文件夹拖到这里"
		}
		rows := v.listRows(files)
		if len(rows) == 0 && *pathHint != "" {
			hint = *pathHint
		}
		p.list.Key = func(i int) any { return rows[i].key() }
		v.drag = fileDrags(zone, allowDrops && (len(v.groups) > 0 || v.manualOrder && len(v.saved) > 1))
		components.TransferList(c, &p.list, len(rows), components.TransferListOptions{
			Label: "共享文件列表", ToolbarLabel: "共享文件操作", EmptyHint: hint,
			AddLabel: "添加共享", AddTooltip: "选择文件，也可拖入文件或文件夹",
			AddDisabled: !running || p.busy(), OnAdd: v.chooseFiles,
			Joined: len(v.groups) > 0,
			Actions: func(add func() ui.Element) {
				if *pathHint != "" && len(rows) > 0 {
					dragHint(c, *pathHint)
					return
				}
				if v.drag != nil && v.drag.hover.source != "" {
					v.dragToolbar(c, files)
					return
				}
				v.groupActions(c, add, len(rows) == 0)
			},
		}, func(i int) {
			v.listRow(c, rows[i], i == 0)
		})
		if v.drag != nil {
			v.finishDragFrame(c, zone, files)
		}
		if allowPaths {
			v.externalDrop(c, zone, pathHint)
		}
	})
}

type fileLinkControl struct {
	open, available, disabled bool
	status, hint              string
}

func (v View) file(c *ui.Context, row listRow) {
	file := *row.members[row.index]
	p := v.Panel
	link := p.fileLinkControl(file, v.Server() != nil)
	saved := v.saved[file.Path]
	card := components.TransferCard(c, link.available || len(file.Active) > 0, func() {
		ui.Row(c).PassThrough().AlignItems(ui.Center).Gap(8).Children(func() {
			if reason := SourceReason(file.Source); reason != "" {
				v.sourceProblemButton(c, file, reason)
			}
			title := ui.ButtonBase(c.Key("details")).Shrink(1).MinWidth(0).
				Justify(ui.Start).Radius(c.Theme().Radius).Role(ui.RoleButton).
				Label("查看 " + file.Name + " 的详情").Tooltip(file.Path).Cursor(ui.CursorPointer)
			title.Children(func() {
				name := components.TransferTitle(c, file.Name).TruncateMiddle().Shrink(1)
				if title.Hovered() {
					name.Underline()
				}
			})
			if p.selected != nil {
				title.Label("切换选择 " + file.Name).Disabled(saved == nil).OnClick(func() {
					p.selected.toggle(saved)
				})
			} else {
				title.OnClick(func() { p.drawer = drawerState{path: file.Path, open: true} })
			}
		})
		components.SummaryRow(c).PassThrough().Children(func() {
			components.SummaryStatus(c, transferfmt.ByteSize(uint64(file.Size)), "", link.status, link.available)
			fileRequestStatus(c, file)
			fileRestrictionTags(c, file)
		})
	}, func() {
		if p.selected != nil {
			_, checked := p.selected[file.Path]
			ui.Checkbox(c.Key("pick"), &checked, "").Label("选择 " + file.Name).Description(file.Path).
				Padding(8).Disabled(saved == nil).OnChange(func() { p.selected.toggle(saved) })
			return
		}
		components.ShareButton(c.Key("share-links"), file.Name+" 的链接", link.available, func() {
			v.ShowLinks(file.LinkPath, file.Name)
		})
		switchElement := components.LinkSwitch(c.Key("share-toggle"), &link.open, link.available, link.disabled,
			"共享 "+file.Name, link.hint)
		switchElement.OnChange(func() {
			server := v.Server()
			if server == nil {
				return
			}
			if !link.open {
				if err := server.Revoke(file.ID); err != nil {
					v.Report("无法关闭共享", err.Error())
				}
				return
			}
			v.publishShare(c.Services().Invalidate, func() error {
				_, err := server.ShareSaved(file.File)
				return err
			})
		})
		if saved != nil {
			v.fileMenu(c, saved, row)
		}
		components.RemoveButton(c.Key("remove"), file.Name, p.busy()).Description(file.Path).
			OnClick(func() {
				p.removal = removeDialog{open: true, name: file.Name, path: file.Path}
			})
	}, nil)
	if v.drag != nil && saved != nil {
		if v.manualOrder && v.drag.active {
			if row.group.ID == "" && len(v.groups) > 0 {
				v.drag.loose = append(v.drag.loose, card)
			}
			v.cardInsertion(card, row)
		}
		v.dragSurface(c, card, *saved)
	}
}

func (p *Panel) fileLinkControl(file share.Share, running bool) fileLinkControl {
	open := hasShareLink(file)
	sharing := file.Published()
	checking := p.sources != nil && p.sources.checking(file.File)
	label, hint := "未共享", "重新共享后，持有原链接的人可以再次下载"
	if sharing {
		label, hint = "共享中", "关闭共享，已开始的下载可以继续"
	} else if open {
		if file.Source.Kind == share.SourceWaiting {
			label, hint = "等待恢复", SourceReason(file.Source)
		} else {
			label, hint = "已暂停", "暂时无法下载，点击可关闭共享"
		}
	} else if checking {
		label, hint = "检查中", "正在检查源文件"
	} else if reason := SourceReason(file.Source); reason != "" {
		hint = reason
	} else if !running {
		hint = "启动服务后可共享文件"
	}
	return fileLinkControl{
		open: open, available: sharing, disabled: !running || p.batch.result != nil || (!open && (checking || p.busy())),
		status: label, hint: hint,
	}
}

func (v View) sourceProblemButton(c *ui.Context, file share.Share, reason string) {
	t := c.Theme()
	const size = components.TransferTitleHeight
	button := components.ButtonBase(c.Key("source-issue"), components.Outline, false).Size(size, size).MinHeight(size).Shrink(0).Center().Radius(size / 2).
		Label("查看 " + file.Name + " 的源文件问题").Description(reason).Tooltip(reason)
	if button.Hovered() {
		button.Background(t.SurfacePressed)
	}
	button.Children(func() { ui.Icon(c, sourceProblemMark).Size(20, 20).TextColor(t.Danger).AccessHidden(true) })
	button.OnClick(func() {
		title, detail := SourceProblem(file.File, reason)
		v.Report(title, detail)
	})
}
