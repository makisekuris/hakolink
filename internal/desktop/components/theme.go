// Package components provides the shared layout and controls for desktop views.
package components

import "github.com/egoist/mygo/ui"

const (
	LightBackground = "#ffffff"
	DarkBackground  = "#0a0a0a"
)

func Theme(base *ui.Theme) *ui.Theme {
	if base.Dark {
		t := base.WithAccent(ui.Hex("#e5e5e5"))
		t.Background, t.Surface = ui.Hex(DarkBackground), ui.Hex("#171717")
		t.SurfaceHover, t.SurfacePressed = ui.Hex("#262626"), ui.Hex("#404040")
		t.Text, t.TextMuted, t.Border = ui.Hex("#fafafa"), ui.Hex("#a3a3a3"), ui.Hex("#333333")
		t.AccentText, t.Focus = ui.Hex("#171717"), ui.Hex("#a3a3a3")
		t.Warning = ui.Hex("#f4c542")
		t.Radius = 8
		return t
	}
	t := base.WithAccent(ui.Hex("#171717"))
	t.Background, t.Surface = ui.Hex(LightBackground), ui.Hex("#fafafa")
	t.SurfaceHover, t.SurfacePressed = ui.Hex("#f5f5f5"), ui.Hex("#e5e5e5")
	t.Text, t.TextMuted, t.Border = ui.Hex("#0a0a0a"), ui.Hex("#666666"), ui.Hex("#e5e5e5")
	t.Warning = ui.Hex("#8a6500")
	t.AccentHover, t.AccentPressed = ui.Hex("#303030"), ui.Hex("#404040")
	t.Focus, t.Radius = ui.Hex("#737373"), 8
	return t
}

func CardBackground(t *ui.Theme) ui.Color {
	if t.Dark {
		return t.Surface
	}
	return t.Background
}
