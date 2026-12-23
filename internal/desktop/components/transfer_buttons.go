package components

import (
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/locales"
)

const TransferButtonRadius = 6

var shareIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="m8.7 10.5 6.6-3.8m-6.6 6.8 6.6 3.8"/>
	<circle cx="6" cy="12" r="3"/><circle cx="18" cy="5" r="3"/><circle cx="18" cy="19" r="3"/>
</svg>`))

var trashIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="M3 6h18M9 6V3h6v3M5 6l1 14h12l1-14M10 10v6m4-6v6"/>
</svg>`))

var listChecksIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="m2 7 2.5 2.5L9 5M13 7h9M2 17l2.5 2.5L9 15M13 17h9"/>
</svg>`))

var closeIcon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="M6 6l12 12M18 6 6 18"/>
</svg>`))

var folderOpen = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor"
	stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
	<path d="M3 7.5A1.5 1.5 0 0 1 4.5 6h5l2 2h8A1.5 1.5 0 0 1 21 9.5v1.2M3 7.5v10A1.5 1.5 0 0 0 4.5 19h14a1.5 1.5 0 0 0 1.43-1.05L22 11H6a1.5 1.5 0 0 0-1.43 1.05L3 17.5"/>
</svg>`))

func FolderOpenIcon(c *ui.Context) {
	ui.Icon(c, folderOpen).Size(14, 14).Shrink(0).TextColor(c.Theme().TextMuted).AccessHidden(true)
}

func LinkSwitch(c *ui.Context, value *bool, active, disabled bool, label, hint string) ui.Element {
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

func transferIconButton(c *ui.Context, icon *ui.SVG, label, hint string, variant Variant, disabled bool) ui.Element {
	return ButtonBase(c, variant, disabled).Size(smallButtonHeight, smallButtonHeight).Radius(TransferButtonRadius).
		Label(label).Tooltip(hint).Children(func() {
		ui.Icon(c, icon).Size(16, 16).AccessHidden(true)
	})
}

func ShareButton(c *ui.Context, linkName string, available bool, onClick func()) {
	if !available {
		// Keep the other actions in place as a link opens or closes.
		ui.Box(c).Width(smallButtonHeight).Shrink(0).AccessHidden(true)
		return
	}
	transferIconButton(c, shareIcon, locales.TransferShare(linkName), locales.TransferShareHint(), Outline, false).
		OnClick(onClick)
}

func RemoveButton(c *ui.Context, name string, disabled bool) ui.Element {
	return transferIconButton(c, trashIcon, locales.TransferRemove(name), locales.TransferRemoveHint(), Destructive, disabled)
}

func SelectionButton(c *ui.Context, selecting, disabled bool) ui.Element {
	if selecting {
		return transferIconButton(c, closeIcon, locales.CommonCancel(), locales.TransferCancelSelection(), Outline, disabled)
	}
	return transferIconButton(c, listChecksIcon, locales.CommonSelect(), locales.TransferSelectFiles(), Outline, disabled)
}

func CloseButton(c *ui.Context, label string) ui.Element {
	return transferIconButton(c, closeIcon, label, locales.CommonClose(), Outline, false)
}
