package sharing

import (
	"fmt"
	"path/filepath"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/mobile"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

type drawerState struct {
	path string
	open bool
	tab  int
	list ui.ListState
}

// MyGo Tabs uses three theme spacing units on either side of each label.
const drawerTextSpacing = 3

func drawerCard(c *ui.Context, verticalPadding float32) ui.Element {
	t := c.Theme()
	const border = 1
	return ui.Column(c).Padding(verticalPadding, t.Space(drawerTextSpacing)-border).
		Radius(10).Background(t.Surface).Border(border, t.Border)
}

func (v View) fileDrawer(c *ui.Context, files []share.Share) {
	p := v.Panel
	width, _ := c.Size()
	mobile.Drawer(c, &p.drawer.open, mobile.DrawerOptions{End: true, Width: min(500, width*.86)}, func() {
		i := slices.IndexFunc(files, func(f share.Share) bool { return f.Path == p.drawer.path })
		if i < 0 {
			p.drawer.open = false
			return
		}
		file := files[i]
		body := ui.Column(c.Key(file.Path)).Fill().Padding(20).Gap(14)
		// MyGo 0.11.1 sets the slide target after laying out its draggable
		// panel. Request the frame that applies that target on an idle window.
		bounds := body.Bounds()
		if bounds.W > 0 && ((p.drawer.open && bounds.X >= width-.5) || (!p.drawer.open && bounds.X < width-.5)) {
			c.AnimationFrame()
		}
		body.Children(func() {
			v.drawerHeader(c, file)
			ui.Tabs(c, &p.drawer.tab, "连接记录", "详细信息").Label("文件详情标签页")
			if p.drawer.tab == 0 {
				var downloads []history.Download
				if v.History != nil {
					downloads = v.History.Downloads(file.Path)
				}
				p.connections(c, file, downloads)
			} else {
				v.fileInformation(c, file)
			}
		})
	})
}

func (v View) drawerHeader(c *ui.Context, file share.Share) {
	t := c.Theme()
	ui.Column(c).MarginStart(t.Space(drawerTextSpacing)).Gap(2).Shrink(0).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
			ui.Column(c).Role(ui.RoleHeading).Label(file.Name).MinWidth(0).Shrink(1).Children(func() {
				title := ui.ButtonBase(c).Label("复制文件名 " + file.Name).Tooltip("复制文件名\n" + file.Name).
					Justify(ui.Start).Cursor(ui.CursorPointer)
				title.Children(func() {
					name := ui.Text(c, file.Name).SingleLine().TruncateMiddle().Shrink(1).MinWidth(0).
						FontSize(20).FontWeight(650)
					if title.Hovered() {
						name.Underline()
					}
				}).OnClick(func() { v.CopyText(c, "文件名", file.Name) })
			})
			components.CloseButton(c, "关闭文件详情").AutoFocus().OnClick(func() { v.drawer.open = false })
		})
		dir := filepath.Dir(file.Path)
		folder := ui.ButtonBase(c).AlignSelf(ui.Start).Gap(5).Label("打开文件路径").Description(dir).
			Tooltip(dir).Cursor(ui.CursorPointer)
		folder.Children(func() {
			text := ui.Text(c, "打开文件路径").FontSize(13).TextColor(t.TextMuted).Underline()
			if folder.Hovered() {
				text.TextColor(t.Accent)
			}
			components.FolderOpenIcon(c)
		}).OnClick(func() {
			if err := v.OpenFolder(dir); err != nil {
				v.Report("无法打开文件夹", err.Error())
			}
		})
	})
}

func sharingState(file share.Share) string {
	switch {
	case file.Revoked:
		return "已撤销"
	case file.ID == "":
		return "未共享"
	case file.Source.Kind == share.SourceWaiting:
		return "等待恢复"
	case !file.Published():
		return "已暂停"
	default:
		return "共享中"
	}
}

func (v View) fileInformation(c *ui.Context, file share.Share) {
	t := c.Theme()
	created := "系统未提供创建时间"
	if !file.CreatedAt.IsZero() {
		created = transferfmt.LocalDateTime(file.CreatedAt)
	}
	fields := [...]struct {
		label, value string
		copyable     bool
	}{
		{"文件名", file.Name, true},
		{"路径", file.Path, true},
		{"文件大小", fmt.Sprintf("%s（%d 字节）", transferfmt.ByteSize(uint64(file.Size)), file.Size), false},
		{"创建时间", created, false},
		{"修改时间", transferfmt.LocalDateTime(file.ModifiedAt), false},
		{"最近共享时间", transferfmt.LocalDateTime(file.SharedAt), false},
		{"共享状态", sharingState(file), false},
	}
	ui.Scroll(c.Key("metadata")).Grow(1).Label("文件属性").Children(func() {
		drawerCard(c, 15).Gap(13).Children(func() {
			for _, field := range fields {
				ui.Column(c).Gap(3).Children(func() {
					ui.Text(c, field.label).FontSize(12).TextColor(t.TextMuted)
					if !field.copyable {
						ui.Text(c, field.value).Selectable()
						return
					}
					action := "复制" + field.label
					button := ui.ButtonBase(c).Column().AlignSelf(ui.Start).AlignItems(ui.Stretch).MaxWidthPercent(100).
						Label(action).Description(field.value).Tooltip(action).Cursor(ui.CursorPointer)
					button.Children(func() {
						text := ui.Text(c, field.value)
						if button.Hovered() {
							text.Underline()
						}
					}).OnClick(func() { v.CopyText(c, field.label, field.value) })
				})
			}
		})
	})
}
