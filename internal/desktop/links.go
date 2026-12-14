package desktop

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/sharing"
	"hakolink/internal/history"
	"hakolink/internal/networkview"
	"hakolink/internal/share"
)

type linkDialog struct {
	open        bool
	showOther   bool
	path, title string
	file        history.File // Empty for receive links.
	verified    bool
	pending     <-chan linkCheck
}

type linkCheck struct {
	valid  bool
	url    string
	source share.SourceStatus
}

// The result belongs to this dialog. Closing it or opening another one
// drops its channel, so an old check cannot write to the clipboard.
func (d *linkDialog) checkDownload(server *share.Server, choice share.Link, invalidate func()) {
	result := make(chan linkCheck, 1)
	d.pending = result
	path, file := d.path, d.file
	go func() {
		links := server.CheckedLinks(path)
		valid := len(links) > 0 && (choice.URL == "" || slices.Contains(links, choice))
		check := linkCheck{valid: valid, url: choice.URL}
		if !valid {
			check.source = share.CheckSource(file)
		}
		result <- check
		invalidate()
	}()
}

func (a *application) copyText(c *ui.Context, label, value string) {
	c.WriteClipboardThen(value, func(err error) {
		if err != nil {
			a.report("无法复制"+label, err.Error())
		} else {
			a.toast = label + "已复制"
		}
	})
}

func (a *application) checkDownloadDialog(c *ui.Context) {
	d := &a.links
	if d.pending == nil && (!d.verified || len(a.server.Links(d.path)) == 0) {
		d.checkDownload(a.server, share.Link{}, c.Services().Invalidate)
	}
	select {
	case checked := <-d.pending:
		d.pending = nil
		if !checked.valid || len(a.server.Links(d.path)) == 0 {
			d.open = false
			if reason := sharing.SourceReason(checked.source); reason != "" {
				a.report(sharing.SourceProblem(d.file, reason))
			} else {
				a.toast = "链接已失效"
			}
			return
		}
		d.verified = true
		if checked.url != "" {
			a.copyText(c, "链接", checked.url)
		}
	default:
	}
}

func (a *application) shareLinks(c *ui.Context, resolve func(string) []share.Link) {
	d := &a.links
	links := resolve(d.path)
	if len(links) == 0 && d.pending == nil {
		d.open = false
		a.toast = "链接已失效"
		return
	}
	t := c.Theme()
	primary, other := networkview.GroupLinks(links, a.settings.Visibility)
	ui.Modal(c.Key("share-links"), &d.open, func() {
		ui.Row(c).AlignItems(ui.Center).Shrink(0).Gap(12).Children(func() {
			components.DialogTitle(c, d.title).Grow(1).Shrink(1).MinWidth(0).
				SingleLine().TruncateMiddle().Tooltip(d.title)
			if len(other) > 0 {
				label := fmt.Sprintf("其他地址（%d）", len(other))
				if d.showOther {
					label = "收起其他地址"
				}
				components.Button(c.Key("other-addresses"), label, components.Outline, d.pending != nil).
					Role(ui.RoleDisclosure).Expanded(d.showOther).Shrink(0).
					OnClick(func() { d.showOther = !d.showOther })
			}
			components.Button(c, "关闭", components.Outline, false).Label("关闭分享窗口").Shrink(0).OnClick(func() { d.open = false })
		})
		components.DialogBody(c.Key(d.path)).Children(func() {
			if d.pending != nil && (!d.verified || len(links) == 0) {
				ui.Text(c, "正在检查源文件…").Role(ui.RoleStatus)
				return
			}
			if d.showOther {
				primary = append(primary, other...)
			}
			for _, link := range primary {
				network := link.Network.DisplayName()
				subnet := link.Network.Prefix.Masked().String()
				row := components.ButtonBase(c.Key(link.URL), components.Outline, d.pending != nil).
					FillWidth().Column().AlignItems(ui.Stretch).Gap(5).Padding(9, 12).
					Label("复制 " + link.Network.Prefix.Addr().String() + " 的链接").
					Description(network + "，" + subnet + "，" + link.URL).Tooltip("复制链接\n" + link.URL)
				row.Children(func() {
					ui.Row(c).Gap(10).Children(func() {
						ui.Text(c, network).Grow(1).FontWeight(650).SingleLine().Tooltip(network)
						ui.Text(c, subnet).Font("monospace").FontSize(12).TextColor(t.TextMuted).Shrink(0)
						ui.Text(c, "复制").Shrink(0)
					})
					ui.Text(c, link.URL).Font("monospace").FontSize(13)
				})
				if row.Clicked() {
					if d.verified {
						d.checkDownload(a.server, link, c.Services().Invalidate)
					} else if !slices.Contains(resolve(d.path), link) {
						d.open = false
						a.toast = "链接已失效"
					} else {
						a.copyText(c, "链接", link.URL)
					}
				}
			}
		})
	}).Width(620).Label(d.title)
}
