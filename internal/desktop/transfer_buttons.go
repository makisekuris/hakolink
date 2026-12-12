package desktop

import "github.com/egoist/mygo/ui"

const transferButtonRadius = 6

var shareIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="m8.7 10.5 6.6-3.8m-6.6 6.8 6.6 3.8"/>
	<circle cx="6" cy="12" r="3"/><circle cx="18" cy="5" r="3"/><circle cx="18" cy="19" r="3"/>
</svg>`))

var trashIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="M3 6h18M9 6V3h6v3M5 6l1 14h12l1-14M10 10v6m4-6v6"/>
</svg>`))

func linkStatusButton(c *ui.Context, label string, active, checked, disabled bool) ui.Element {
	variant := buttonSecondary
	if active {
		variant = buttonSuccess
	}
	// Keep the width constant across states, while allowing the OS text scale.
	scale := max(1, c.Preferences().TextScale)
	return desktopButtonBase(c, variant, disabled).Width(72 * scale).Radius(transferButtonRadius).
		FontSize((buttonFontSize + 2) * scale).Bold().
		Role(ui.RoleToggleButton).Checked(checked).DimDisabled(false).Children(func() {
		ui.Text(c, label).SingleLine()
	})
}

func transferLinkSwitch(c *ui.Context, value *bool, active, disabled bool, label, hint string) ui.Element {
	t := c.Theme()
	track := t.Border.Mix(t.Text, .45)
	if active {
		track = ui.Hex("#15803d")
	}
	sw := ui.Switch(c, value).Label(label).Description(hint).Tooltip(hint).Disabled(disabled).Background(track)
	if !disabled {
		sw.Cursor(ui.CursorPointer)
	}
	return sw
}

func transferIconButton(c *ui.Context, icon *ui.SVG, label, hint string, variant buttonVariant, disabled bool) ui.Element {
	return desktopButtonBase(c, variant, disabled).Size(smallButtonHeight, smallButtonHeight).Radius(transferButtonRadius).
		Label(label).Tooltip(hint).Children(func() {
		ui.Icon(c, icon).Size(16, 16).AccessHidden(true)
	})
}

func transferShareButton(c *ui.Context, name string, available bool, onClick func()) {
	if !available {
		// Keep the other actions in place as a link opens or closes.
		ui.Box(c).Width(smallButtonHeight).Shrink(0).AccessHidden(true)
		return
	}
	transferIconButton(c, shareIcon, "分享 / 复制 "+name+" 的链接", "分享 / 复制链接", buttonOutline, false).
		OnClick(onClick)
}
