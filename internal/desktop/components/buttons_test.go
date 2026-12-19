package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestPrimaryButtonColors(t *testing.T) {
	light := Theme(ui.LightTheme())
	if got, want := ButtonColors(light, Primary), ButtonColors(light, TransferAdd); got != want {
		t.Errorf("light primary buttons should match the add buttons: got %+v, want %+v", got, want)
	}

	dark := Theme(ui.DarkTheme())
	want := Palette{Fill: dark.Accent, Hover: dark.AccentHover, Pressed: dark.AccentPressed, Ink: dark.AccentText}
	if got := ButtonColors(dark, Primary); got != want {
		t.Errorf("dark primary buttons should keep the neutral palette: got %+v, want %+v", got, want)
	}
}
