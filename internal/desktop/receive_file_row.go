package desktop

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

var (
	receiveChevronRight = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m9 18 6-6-6-6"/></svg>`))
	receiveChevronDown  = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>`))
	receiveFolderOpen   = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 7.5A1.5 1.5 0 0 1 4.5 6h5l2 2h8A1.5 1.5 0 0 1 21 9.5v1.2M3 7.5v10A1.5 1.5 0 0 0 4.5 19h14a1.5 1.5 0 0 0 1.43-1.05L22 11H6a1.5 1.5 0 0 0-1.43 1.05L3 17.5"/></svg>`))
)

func (a *application) receiveFileRow(c *ui.Context, file share.ReceivedFile, accepting bool) {
	t := c.Theme()
	root := ui.Column(c.Key(file.ID)).Gap(4)
	expanded := ui.Local(root, "expanded", func() bool { return false })
	root.Children(func() {
		ui.Row(c).Wrap().AlignItems(ui.Center).GapX(8).GapY(3).Children(func() {
			trigger := ui.ButtonBase(c).Role(ui.RoleDisclosure).Label(file.Name).
				Description("文件详情").Expanded(*expanded).Tooltip(file.Name).
				Grow(1).Basis(0).MinWidth(98).Padding(0).Cursor(ui.CursorPointer)
			trigger.Row().AlignItems(ui.Center).Gap(7).Children(func() {
				icon := receiveChevronRight
				if *expanded {
					icon = receiveChevronDown
				}
				ui.Icon(c, icon).Size(15, 15).Shrink(0).TextColor(t.TextMuted).AccessHidden(true)
				ui.Text(c, file.Name).Grow(1).MinWidth(0).FontSize(13).FontWeight(600).SingleLine()
				if file.Status == share.ReceiveActive && !accepting {
					ui.Text(c, "仍在接收").FontSize(12).TextColor(t.TextMuted).Shrink(0).SingleLine()
				}
			})
			trigger.OnClick(func() { *expanded = !*expanded })
			switch file.Status {
			case share.ReceiveActive:
				a.receiveFileMeter(c, file)
			case share.ReceiveSaved:
				ui.Text(c, "已保存").Role(ui.RoleStatus).FontSize(12).TextColor(t.TextMuted)
			case share.ReceiveFailed:
				ui.Text(c, "接收失败").Role(ui.RoleStatus).FontSize(12).TextColor(t.Danger)
			}
		})
		if *expanded {
			ui.Row(c).Wrap().AlignItems(ui.Baseline).GapX(12).GapY(3).MarginStart(22).
				FontSize(12).TextColor(t.TextMuted).FontFeatures("tnum").Children(func() {
				ui.Text(c, "发送方 "+file.IP).Selectable()
				ui.Text(c, "开始于 "+localDateTime(file.StartedAt))
				switch file.Status {
				case share.ReceiveSaved:
					receivedFilePathLink(c, filepath.Join(file.Directory, file.SavedName))
				case share.ReceiveFailed:
					ui.Text(c, file.Error).TextColor(t.Danger).Selectable()
				}
			})
		}
	})
}

func (a *application) receiveFileMeter(c *ui.Context, file share.ReceivedFile) {
	t := c.Theme()
	fraction := -1.0
	amount := byteSize(uint64(file.Bytes))
	percentage := ""
	detail := "已接收 " + amount
	if file.Total >= 0 {
		var percent int
		fraction, percent = transferfmt.Progress(uint64(file.Bytes), uint64(file.Total))
		amount += " / " + byteSize(uint64(file.Total))
		percentage = fmt.Sprintf("%d%%", percent)
		detail = amount + "  " + percentage
	}
	ui.Row(c).Wrap().AlignItems(ui.Center).GapX(7).GapY(2).FontSize(12).
		TextColor(t.TextMuted).FontFeatures("tnum").Children(func() {
		bar := ui.Progress(c, fraction).Width(64).Height(4).Label(file.Name + " 的接收进度").Description(detail)
		if fraction < 0 && c.Preferences().ReduceMotion {
			// MyGo's indeterminate bar otherwise moves under Reduce Motion.
			bar.Draw(func(p *ui.Painter, r ui.Rect) {
				r.X += r.W * .35
				r.W *= .3
				p.Fill(r, t.TextMuted, r.H/2)
			})
		}
		if percentage != "" {
			ui.Text(c, percentage).FontWeight(600).TextColor(t.Text).SingleLine()
		}
		ui.Text(c, amount).SingleLine()
		if rate, ok := a.receive.rates.value(file.ID); ok {
			ui.Row(c).AlignItems(ui.Baseline).Gap(3).Tooltip("接收速度（最近 3 秒）").Children(func() {
				ui.Text(c, "↓").AccessHidden(true)
				ui.Text(c, transferfmt.Bytes(rate)+"/s").TextColor(t.Text).SingleLine()
			})
		}
	})
}

func receivedFilePathLink(c *ui.Context, path string) {
	button := ui.ButtonBase(c.Key("reveal-path")).Role(ui.RoleLink).
		MinWidth(0).AlignSelf(ui.Start).Label("打开文件位置").
		Description(path).Tooltip("打开文件位置").Cursor(ui.CursorPointer)
	button.Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(5).Children(func() {
			text := ui.Text(c, path).FontSize(12).TextColor(c.Theme().TextMuted).
				Underline().SingleLine().MinWidth(0).Tooltip(path)
			if button.Hovered() {
				text.TextColor(c.Theme().Accent)
			}
			ui.Icon(c, receiveFolderOpen).Size(14, 14).Shrink(0).
				TextColor(c.Theme().TextMuted).AccessHidden(true)
		})
	})
	button.OnClick(func() { mygo.Shell.ShowItemInFolder(path) })
}
