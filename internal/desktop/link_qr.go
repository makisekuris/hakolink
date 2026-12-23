package desktop

import (
	"github.com/egoist/mygo/ui"

	"hakolink/assets"
	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/share"
)

var qrIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<rect x="3" y="3" width="6" height="6" rx="1"/>
	<rect x="15" y="3" width="6" height="6" rx="1"/>
	<rect x="3" y="15" width="6" height="6" rx="1"/>
	<path d="M15 15h2v2h-2zM21 15v2M15 21h2M21 21h.01"/>
</svg>`))

var qrLogo = ui.MustParseSVG([]byte(assets.IconSVG))

type qrPreview struct {
	dismissed bool
	bitmap    *ui.Bitmap
	err       error
}

func (d *linkDialog) qrButton(c *ui.Context, link share.Link) {
	addr := link.Network.Prefix.Addr()
	pinned := d.pinnedQR == link.URL
	variant := components.Outline
	hint := locales.QrPin()
	if pinned {
		variant = components.Primary
		hint = locales.QrDismiss()
	}
	button := components.ButtonBase(c, variant, false).Size(32, 32).Radius(components.TransferButtonRadius).
		Label(locales.QrAddress(addr.String())).Description(hint).Children(func() {
		ui.Icon(c, qrIcon).Size(18, 18).AccessHidden(true)
	})
	// The row is keyed by the complete URL. Its preview and bitmap disappear
	// with the row, while the dialog owns the single pinned address.
	preview := ui.Local(button, "preview", func() qrPreview { return qrPreview{} })
	hovered := button.Hovered()
	if !hovered {
		preview.dismissed = false
	}
	button.OnClick(func() {
		if pinned {
			d.pinnedQR = ""
			// A click leaves the pointer on the button. Wait for a fresh hover.
			preview.dismissed = hovered
		} else {
			d.pinnedQR = link.URL
		}
	})
	previewing := d.pinnedQR == "" && hovered && !preview.dismissed
	show := (pinned || previewing) && button.InView()
	button.Expanded(show)
	if show {
		preview.draw(c, button, link, d.title)
	}
}

func (preview *qrPreview) draw(c *ui.Context, button ui.Element, link share.Link, title string) {
	if preview.bitmap == nil && preview.err == nil {
		preview.bitmap, preview.err = linkQRBitmap(link.URL)
	}
	// Start level with the button in the upper half. Center on lower rows
	// so the panel stays below the dialog controls when it runs out of room.
	at, self := ui.AnchorTopLeft, ui.AnchorTopRight
	_, height := c.Size()
	if bounds := button.Bounds(); bounds.Y+bounds.H/2 >= height/2 {
		at, self = ui.AnchorLeft, ui.AnchorRight
	}
	t := c.Theme()
	background := t.Background
	if t.Dark {
		background = ui.Hex("#000000")
	}
	ui.Overlay(c, func() {
		ui.Column(c.Key(link.URL)).AttachTo(button, at, self).
			Margin(0, 10, 0, 0).AttachEdgeMargin(12).AlignItems(ui.Center).
			Background(background).Border(1, t.Border).Radius(12).
			Shadow(0, 5, 18, 0, ui.RGBA(0, 0, 0, 0.2)).Padding(10, 10, 12).Gap(4).
			TextColor(t.Text).Children(func() {
			if preview.err != nil {
				ui.Text(c, locales.QrFailure(preview.err.Error())).MaxWidth(192).Padding(12)
				return
			}
			width, _ := ui.ImageSize(preview.bitmap)
			ui.Box(c).Radius(6).Clip().Children(func() {
				ui.Image(c, preview.bitmap).Role(ui.RoleImage).
					Label(locales.QrCode()).Description(link.URL)
				ui.Image(c, qrLogo).Attach(ui.AnchorCenter, ui.AnchorCenter).
					Size(qrLogoOverlaySize, qrLogoOverlaySize).Radius(5).
					Background(ui.Hex("#ffffff")).AccessHidden(true)
			})
			ui.Text(c, title).SingleLine().TruncateMiddle().MaxWidth(width).
				FontSize(14).FontWeight(600).Margin(4, 0, 0).Tooltip(title)
			caption := locales.QrSameNetwork()
			if link.Network.Prefix.Addr().IsLoopback() {
				caption = locales.QrLocal()
			}
			ui.Text(c, caption).MaxWidth(width).FontSize(12).TextColor(t.TextMuted)
		})
	})
}
