package desktop

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/networkview"
	"hakolink/internal/share"
)

type linkDialog struct {
	open        bool
	showOther   bool
	path, title string
	pinnedQR    string
}

func (a *application) copyText(c *ui.Context, label, value string) {
	c.WriteClipboardThen(value, func(err error) {
		if err != nil {
			a.report(locales.ClipboardFailed(label), err.Error())
		} else {
			a.toast = locales.ClipboardCopied(label)
		}
	})
}

func (a *application) shareLinks(c *ui.Context, resolve func(string) []share.Link) {
	d := &a.links
	links := resolve(d.path)
	if len(links) == 0 {
		d.open = false
		a.toast = locales.LinkExpired()
		return
	}
	primary, other := networkview.GroupLinks(links, a.settings.Visibility)
	ui.Modal(c.Key("share-links"), &d.open, func() {
		ui.Row(c).AlignItems(ui.Center).Shrink(0).Gap(12).Children(func() {
			components.DialogTitle(c, d.title).Grow(1).Shrink(1).MinWidth(0).
				SingleLine().TruncateMiddle().Tooltip(d.title)
			if len(other) > 0 {
				label := locales.LinkOther(len(other))
				if d.showOther {
					label = locales.LinkHideOther()
				}
				components.Button(c.Key("other-addresses"), label, components.Outline, false).
					Role(ui.RoleDisclosure).Expanded(d.showOther).Shrink(0).
					OnClick(func() { d.showOther = !d.showOther })
			}
			components.Button(c, locales.CommonClose(), components.Outline, false).Label(locales.LinkClose()).Shrink(0).OnClick(func() { d.open = false })
		})
		components.DialogBody(c.Key(d.path)).Children(func() {
			if d.showOther {
				primary = append(primary, other...)
			}
			if d.pinnedQR != "" && !slices.ContainsFunc(primary, func(l share.Link) bool { return l.URL == d.pinnedQR }) {
				d.pinnedQR = ""
			}
			for _, link := range primary {
				d.linkRow(c, link, func() {
					// Re-resolve on activation so an expired or revoked link is
					// never copied from a dialog that was left open.
					if !slices.Contains(resolve(d.path), link) {
						d.open = false
						a.toast = locales.LinkExpired()
						return
					}
					a.copyText(c, locales.LinkName(), link.URL)
				})
			}
		})
	}).Width(620).Label(d.title)
}

var copyLinkIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<rect x="9" y="9" width="13" height="13" rx="2"/>
	<path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
</svg>`))

func (d *linkDialog) linkRow(c *ui.Context, link share.Link, copyLink func()) {
	t := c.Theme()
	network := locales.NetworkName(link.Network)
	subnet := link.Network.Prefix.Masked().String()
	ui.Column(c.Key(link.URL)).Role(ui.RoleGroup).Label(network).FillWidth().Shrink(0).
		Background(components.CardBackground(t)).Border(1, t.Border).Radius(t.Radius).
		Padding(8, 12).Gap(3).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, network).Grow(1).Shrink(1).MinWidth(0).FontWeight(650).SingleLine().Tooltip(network)
			ui.Text(c, subnet).Font("monospace").FontSize(12).TextColor(t.TextMuted).Shrink(0)
			d.qrButton(c, link)
			components.Button(c, locales.CommonCopy(), components.Outline, false).
				Label(locales.LinkCopyAddress(link.Network.Prefix.Addr().String())).
				Description(locales.LinkDescription(network, subnet, link.URL)).OnClick(copyLink)
		})

		url := ui.ButtonBase(c).Role(ui.RoleButton).Label(link.URL).Description(locales.LinkCopy()).
			AlignSelf(ui.Start).MaxWidthPercent(100).Justify(ui.Start).Gap(6).
			MinHeight(24).Radius(4).Cursor(ui.CursorPointer).Tooltip(locales.LinkCopy())
		if url.Pressed() {
			url.Background(t.SurfacePressed)
		} else if url.Hovered() {
			url.Background(t.SurfaceHover)
		}
		url.Children(func() {
			ui.Icon(c, copyLinkIcon).Size(15, 15).Shrink(0).AccessHidden(true)
			text := ui.Text(c, link.URL).Font("monospace").FontSize(13).MinWidth(0).Shrink(1)
			if url.Hovered() {
				text.Underline()
			}
		}).OnClick(copyLink)
	})
}
