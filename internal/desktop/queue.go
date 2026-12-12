package desktop

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

func (a *application) fileQueue(c *ui.Context, files []share.Share) {
	t := c.Theme()
	running := a.server != nil
	zone := ui.Column(c).Grow(1).Gap(8)
	if running && !a.picking && !a.settingsOpen && !a.problem.open && !a.drawer.open && !a.links.open && !a.removal.open {
		if paths := zone.DroppedFiles(); len(paths) > 0 {
			a.sharePaths(paths)
		}
		if zone.FileDragOver() {
			zone.Radius(10).Background(t.SurfaceHover)
		}
	}
	zone.Children(func() {
		hint := "启动服务后可添加文件"
		if running {
			hint = "将文件拖到这里"
		}
		a.list.Key = func(i int) any { return files[i].Path }
		transferList(c, &a.list, len(files), transferListOptions{
			label: "共享文件列表", toolbarLabel: "共享文件操作", emptyHint: hint,
			addLabel: "添加共享", addTooltip: "也可以将文件拖到共享列表",
			addDisabled: !running || a.picking, onAdd: a.chooseFiles,
		}, func(i int) {
			a.file(c, files[i])
		})
	})
}

func (a *application) file(c *ui.Context, file share.Share) {
	t := c.Theme()
	link := a.fileLinkControl(file)
	transferCard(c, link.available || len(file.Active) > 0, func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if reason := sourceReason(file.Source); reason != "" {
				a.sourceProblemButton(c, file, reason)
			}
			title := ui.ButtonBase(c.Key("details")).Grow(1).Basis(0).MinWidth(0).
				Justify(ui.Start).Radius(t.Radius).Role(ui.RoleButton).
				Label("查看 " + file.Name + " 的详情").Tooltip(file.Path).Cursor(ui.CursorPointer)
			title.Children(func() {
				name := ui.Text(c, file.Name).SingleLine().TruncateMiddle().Shrink(1).FontSize(17).FontWeight(650)
				if title.Hovered() {
					name.Underline()
				}
			}).OnClick(func() { a.drawer = drawerState{path: file.Path, open: true} })
		})
		ui.Row(c).AlignItems(ui.Baseline).Gap(6).FontSize(13).TextColor(t.TextMuted).
			FontFeatures("tnum").Children(func() {
			transferSummaryStatus(c, byteSize(uint64(file.Size)), "", link.status, link.available)
			fileRequestStatus(c, file)
			fileRestrictionTags(c, file)
		})
	}, func() {
		transferShareButton(c.Key("share-links"), file.Name, link.available, func() {
			a.links = linkDialog{open: true, path: file.LinkPath, title: file.Name, file: file.File}
		})
		transferLinkSwitch(c.Key("share-toggle"), &link.open, link.available, link.disabled, "共享 "+file.Name, link.hint).OnChange(func() {
			if !link.open {
				a.server.Revoke(file.ID)
				return
			}
			server := a.server
			a.publishShare(c.Services().Invalidate, func() (share.Share, error) {
				return server.ShareSaved(file.File)
			})
		})
		transferIconButton(c.Key("remove"), trashIcon, "从列表删除 "+file.Name, "从列表删除",
			buttonDestructive, a.picking).Description(file.Path).OnClick(func() {
			a.removal = removeDialog{open: true, name: file.Name, path: file.Path}
		})
	}, nil)
}

type fileLinkControl struct {
	open, available, disabled bool
	status, hint              string
}

func (a *application) fileLinkControl(file share.Share) fileLinkControl {
	open := hasShareLink(file)
	sharing := published(file)
	ready := file.Source.Kind == share.SourceOK || (a.sources == nil && file.Source.Kind == share.SourceUnchecked)
	label, hint := "未共享", "开启共享并生成下载链接"
	if sharing {
		label, hint = "共享中", "关闭共享，已开始的下载可以继续"
	} else if open {
		label, hint = "已暂停", "暂时无法下载，点击可关闭共享"
	} else if reason := sourceReason(file.Source); reason != "" {
		hint = reason
	} else if !ready {
		label, hint = "检查中", "正在检查源文件"
	} else if a.server == nil {
		hint = "启动服务后可开启共享"
	}
	return fileLinkControl{
		open: open, available: sharing, disabled: a.server == nil || (!open && (!ready || a.picking)),
		status: label, hint: hint,
	}
}
