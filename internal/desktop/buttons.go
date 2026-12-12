package desktop

import "github.com/egoist/mygo/ui"

const (
	smallButtonHeight = 32
	buttonFontSize    = 13
)

type buttonVariant uint8

const (
	buttonPrimary buttonVariant = iota
	buttonTransferAdd
	buttonOutline
	buttonSecondary
	buttonSuccess
	buttonDestructive
	buttonWarning
)

type buttonPalette struct {
	fill, hover, pressed, ink, border ui.Color
}

func buttonColors(t *ui.Theme, variant buttonVariant) buttonPalette {
	switch variant {
	case buttonPrimary:
		return buttonPalette{fill: t.Accent, hover: t.AccentHover, pressed: t.AccentPressed, ink: t.AccentText}
	case buttonTransferAdd:
		if t.Dark {
			return buttonPalette{
				fill: ui.Hex("#c4875c"), hover: ui.Hex("#d59a6e"), pressed: ui.Hex("#dfac87"), ink: ui.Hex("#171717"),
			}
		}
		return buttonPalette{
			fill: ui.Hex("#9f6844"), hover: ui.Hex("#895739"), pressed: ui.Hex("#76492f"), ink: ui.Hex("#ffffff"),
		}
	case buttonOutline:
		return buttonPalette{
			fill: cardBackground(t), hover: t.SurfaceHover, pressed: t.SurfacePressed, ink: t.Text, border: t.Border,
		}
	case buttonSecondary:
		return buttonPalette{
			fill: t.SurfaceHover, hover: t.SurfaceHover.Mix(t.SurfacePressed, .6), pressed: t.SurfacePressed, ink: t.Text,
		}
	}

	var lightInk, darkInk, tint ui.Color
	switch variant {
	case buttonSuccess:
		lightInk, darkInk, tint = ui.Hex("#065f46"), ui.Hex("#6ee7b7"), ui.Hex("#10b981")
	case buttonDestructive:
		lightInk, darkInk, tint = ui.Hex("#b91c1c"), ui.Hex("#fca5a5"), ui.Hex("#ef4444")
	case buttonWarning:
		lightInk, darkInk, tint = ui.Hex("#92400e"), ui.Hex("#fcd34d"), ui.Hex("#eab308")
	default:
		panic("unknown button variant")
	}
	ink := lightInk
	if t.Dark {
		ink = darkInk
	}
	surface := cardBackground(t)
	return buttonPalette{
		fill:    surface.Mix(tint, .09),
		hover:   surface.Mix(tint, .15),
		pressed: surface.Mix(tint, .22),
		ink:     ink,
		border:  surface.Mix(tint, .25),
	}
}

func desktopButtonBase(c *ui.Context, variant buttonVariant, disabled bool) ui.Element {
	return styleDesktopButton(c, ui.ButtonBase(c).Role(ui.RoleButton), variant, disabled)
}

func styleDesktopButton(c *ui.Context, button ui.Element, variant buttonVariant, disabled bool) ui.Element {
	t := c.Theme()
	colors := buttonColors(t, variant)
	button.Radius(t.Radius).MinHeight(smallButtonHeight).Disabled(disabled).
		FontSize(buttonFontSize * max(1, c.Preferences().TextScale)).FontWeight(500).TextColor(colors.ink)
	fill := colors.fill
	if !disabled {
		button.Cursor(ui.CursorPointer)
		if button.Pressed() {
			fill = colors.pressed
		} else if button.Hovered() {
			fill = colors.hover
			button.Shadow(0, 1, 3, 0, ui.RGB(0, 0, 0).Alpha(.12))
		}
	}
	button.Background(fill)
	if colors.border.A > 0 {
		button.Border(1, colors.border)
	}
	return button
}

func desktopButton(c *ui.Context, label string, variant buttonVariant, disabled bool) ui.Element {
	return desktopButtonBase(c, variant, disabled).Padding(5, 12).Label(label).Children(func() {
		ui.Text(c, label).SingleLine()
	})
}
