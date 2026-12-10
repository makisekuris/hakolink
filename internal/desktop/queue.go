package desktop

import (
	"fmt"

	"github.com/egoist/mygo/plugins/sfsymbols"
	"github.com/egoist/mygo/ui"

	"lanshare/internal/history"
	"lanshare/internal/share"
)

func (a *application) fileQueue(c *ui.Context, files []share.Share) {
	t := c.Theme()
	running := a.server != nil
	zone := ui.Column(c).Grow(1).Padding(7).Gap(8).Radius(12).Border(1, t.Border)
	if len(files) == 0 {
		zone.BorderStyle(ui.BorderDashed)
	}
	if running && !a.picking && !a.settingsOpen && !a.problem.open && !a.drawer.open && !a.links.open && !a.removal.open {
		if paths := zone.DroppedFiles(); len(paths) > 0 {
			a.sharePaths(paths)
		}
		if zone.FileDragOver() {
			zone.BorderColor(t.Accent).Background(t.SurfaceHover)
		}
	}
	zone.Children(func() {
		transferPanelContent(c, len(files), "共享文件操作", func() {
			hint := "启动服务后可添加文件"
			if running {
				hint = "将文件拖到这里"
			}
			if sfsymbols.Available() {
				sfsymbols.Symbol(c, "square.and.arrow.down").Size(26).Color(t.TextMuted).AccessHidden(true)
			}
			ui.Text(c, hint).FontSize(16).TextColor(t.TextMuted)
		}, func() {
			ui.Button(c, "选择文件…").Disabled(!running || a.picking).
				Tooltip("也可以将文件拖到共享列表").OnClick(a.chooseFiles)
		}, func() {
			a.list.Key = func(i int) any { return files[i].Path }
			ui.List(c, &a.list, len(files), func(i int) {
				a.file(c, files[i])
			}).Grow(1).Gap(8).Label("共享文件列表")
		})
	})
}

func (a *application) file(c *ui.Context, file share.Share) {
	t := c.Theme()
	sharing := published(file)
	transferring := len(file.Active) > 0
	background, border, titleColor := t.SurfaceHover, t.Border, t.TextMuted
	if t.Dark {
		background = t.Background
	}
	if sharing || transferring {
		background, border, titleColor = cardBackground(t), t.Border.Mix(t.Accent, .22), t.Text
	}
	card := ui.Column(c).Padding(12, 16).Gap(8).Radius(10).Background(background).Border(1, border)
	if transferring {
		card.BorderColor(t.Border.Mix(t.Accent, .45))
		activityLine(c, card)
	}
	card.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			if reason := sourceReason(file.Source); reason != "" {
				a.sourceProblemButton(c, file, reason)
			}
			ui.Text(c, file.Name).Grow(1).SingleLine().TruncateMiddle().FontSize(17).FontWeight(650).TextColor(titleColor).Tooltip(file.Path)
			if sharing {
				ui.Button(c.Key("share-links"), shareLinksLabel).Label("分享 / 复制 " + file.Name + " 的链接").OnClick(func() {
					a.links = linkDialog{open: true, path: file.LinkPath, title: "下载链接 · " + file.Name, file: file.File}
				})
			}
			a.shareToggle(c, file, sharing)
		})
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Row(c).Grow(1).Basis(0).Wrap().GapX(12).GapY(4).
				FontSize(14).TextColor(t.TextMuted).FontFeatures("tnum").
				Tooltip(fmt.Sprintf("文件大小 %d 字节，已结束的请求累计发送 %d 字节。分段下载按请求计数。", file.Size, file.BytesSent)).
				Children(func() {
					ui.Text(c, byteSize(uint64(file.Size)))
					ui.Textf(c, "已完成 %d 次请求", file.Completed)
					ui.Textf(c, "历史发送 %s", byteSize(file.BytesSent))
				})
			ui.Button(c.Key("details"), "详情").Shrink(0).Label("查看 " + file.Name + " 的详情").OnClick(func() {
				a.drawer = drawerState{path: file.Path, open: true}
			})
			remove := ui.Button(c.Key("remove"), "从列表删除").Shrink(0).Disabled(a.picking)
			remove.Label("从列表删除 " + file.Name).Description(file.Path).OnClick(func() {
				a.removal = removeDialog{open: true, name: file.Name, path: file.Path}
			})
		})
		var downloads []history.Download
		if a.history != nil {
			downloads = a.history.Downloads(file.Path)
		}
		fileRequests(c, file, downloads)
	})
}

func (a *application) shareToggle(c *ui.Context, file share.Share, sharing bool) {
	open := hasShareLink(file)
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
	toggle := linkStatusButton(c.Key("share-toggle"), label, sharing).
		Label("共享 " + file.Name).Description(hint).Tooltip(hint).Checked(open).
		Disabled(a.server == nil || (!open && (!ready || a.picking)))
	toggle.OnClick(func() {
		if open {
			a.server.Revoke(file.ID)
		} else {
			a.shareSaved(file.File)
		}
	})
}
