package desktop

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"lanshare/internal/history"
	"lanshare/internal/share"
)

const shareLinksLabel = "分享 / 复制链接…"

func linkStatusButton(c *ui.Context, label string, open bool) ui.Element {
	t := c.Theme()
	button := ui.Button(c, label).Padding(t.Space(1.5), t.Space(2)).Shrink(0).
		Role(ui.RoleToggleButton).Checked(open)
	fill := t.SurfacePressed
	if open {
		fill = t.Background.Mix(t.Success, .28)
	}
	if button.Pressed() {
		fill = fill.Mix(t.Text, .16)
	} else if button.Hovered() {
		fill = fill.Mix(t.Text, .08)
	}
	return button.Background(fill)
}

type linkDialog struct {
	open        bool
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

func (a *application) copyLink(c *ui.Context, url string) {
	c.WriteClipboardThen(url, func(err error) {
		if err != nil {
			a.report("无法复制链接", err.Error())
		} else {
			a.toast = "链接已复制"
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
			if reason := sourceReason(checked.source); reason != "" {
				a.reportSourceProblem(d.file, reason)
			} else {
				a.toast = "链接已失效"
			}
			return
		}
		d.verified = true
		if checked.url != "" {
			a.copyLink(c, checked.url)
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
	width, height := c.Size()
	ui.Modal(c.Key("share-links"), &a.links.open, func() {
		ui.Row(c).Gap(12).Children(func() {
			ui.Text(c, a.links.title).Grow(1).FontSize(19).FontWeight(650).Role(ui.RoleHeading).
				SingleLine().TruncateMiddle().Tooltip(a.links.title)
			ui.Button(c, "关闭").Label("关闭分享窗口").OnClick(func() { a.links.open = false })
		})
		ui.Scroll(c.Key(a.links.path)).Width(min(580, width-92)).MaxHeight(height - 144).Gap(8).Children(func() {
			if d.pending != nil && (!d.verified || len(links) == 0) {
				ui.Text(c, "正在检查源文件…").Role(ui.RoleStatus)
				return
			}
			for _, link := range links {
				network := link.Network.DisplayName()
				subnet := link.Network.Prefix.Masked().String()
				row := ui.ButtonBase(c.Key(link.URL)).Column().AlignItems(ui.Stretch).Gap(5).Padding(9, 12).
					Role(ui.RoleButton).Label("复制 "+link.Network.Prefix.Addr().String()+" 的链接").
					Description(network+"，"+subnet+"，"+link.URL).Tooltip("复制链接\n"+link.URL).
					Cursor(ui.CursorPointer).Radius(t.Radius).Border(1, t.Border).Background(t.Surface).Disabled(d.pending != nil)
				if row.Pressed() {
					row.Background(t.SurfacePressed)
				} else if row.Hovered() {
					row.Background(t.SurfaceHover)
				}
				row.Children(func() {
					ui.Row(c).Gap(10).Children(func() {
						ui.Text(c, network).Grow(1).FontWeight(650).SingleLine().Tooltip(network)
						ui.Text(c, subnet).Font("monospace").FontSize(12).TextColor(t.TextMuted).Shrink(0)
						ui.Text(c, "复制").FontSize(13).FontWeight(600).Shrink(0)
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
						a.copyLink(c, link.URL)
					}
				}
			}
		})
	}).Label(a.links.title)
}
