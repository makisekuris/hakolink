package components

import "github.com/egoist/mygo/ui"

const (
	smallButtonHeight = 32
	buttonFontSize    = 13
)

type Variant uint8

const (
	Primary Variant = iota
	TransferAdd
	Outline
	Secondary
	Success
	Destructive
	Warning
)

type Palette struct {
	Fill, Hover, Pressed, Ink, Border ui.Color
}

func ButtonColors(t *ui.Theme, variant Variant) Palette {
	switch variant {
	case Primary, TransferAdd:
		if !t.Dark {
			return Palette{
				Fill: ui.Hex("#9f6844"), Hover: ui.Hex("#895739"), Pressed: ui.Hex("#76492f"), Ink: ui.Hex("#ffffff"),
			}
		}
		if variant == Primary {
			return Palette{Fill: t.Accent, Hover: t.AccentHover, Pressed: t.AccentPressed, Ink: t.AccentText}
		}
		return Palette{
			Fill: ui.Hex("#c4875c"), Hover: ui.Hex("#d59a6e"), Pressed: ui.Hex("#dfac87"), Ink: ui.Hex("#171717"),
		}
	case Outline:
		return Palette{
			Fill: CardBackground(t), Hover: t.SurfaceHover, Pressed: t.SurfacePressed, Ink: t.Text, Border: t.Border,
		}
	case Secondary:
		return Palette{
			Fill: t.SurfaceHover, Hover: t.SurfaceHover.Mix(t.SurfacePressed, .6), Pressed: t.SurfacePressed, Ink: t.Text,
		}
	}

	var lightInk, darkInk, tint ui.Color
	switch variant {
	case Success:
		lightInk, darkInk, tint = ui.Hex("#065f46"), ui.Hex("#6ee7b7"), ui.Hex("#10b981")
	case Destructive:
		lightInk, darkInk, tint = ui.Hex("#b91c1c"), ui.Hex("#fca5a5"), ui.Hex("#ef4444")
	case Warning:
		lightInk, darkInk, tint = ui.Hex("#92400e"), ui.Hex("#fcd34d"), ui.Hex("#eab308")
	default:
		panic("unknown button variant")
	}
	ink := lightInk
	if t.Dark {
		ink = darkInk
	}
	surface := CardBackground(t)
	return Palette{
		Fill:    surface.Mix(tint, .09),
		Hover:   surface.Mix(tint, .15),
		Pressed: surface.Mix(tint, .22),
		Ink:     ink,
		Border:  surface.Mix(tint, .25),
	}
}

func ButtonBase(c *ui.Context, variant Variant, disabled bool) ui.Element {
	return StyleButton(c, ui.ButtonBase(c).Role(ui.RoleButton), variant, disabled)
}

func StyleButton(c *ui.Context, button ui.Element, variant Variant, disabled bool) ui.Element {
	t := c.Theme()
	colors := ButtonColors(t, variant)
	button.Radius(t.Radius).MinHeight(smallButtonHeight).Disabled(disabled).
		FontSize(buttonFontSize * max(1, c.Preferences().TextScale)).FontWeight(500).TextColor(colors.Ink)
	fill := colors.Fill
	if !disabled {
		button.Cursor(ui.CursorPointer)
		if button.Pressed() {
			fill = colors.Pressed
		} else if button.Hovered() {
			fill = colors.Hover
			button.Shadow(0, 1, 3, 0, ui.RGB(0, 0, 0).Alpha(.12))
		}
	}
	button.Background(fill)
	if colors.Border.A > 0 {
		button.Border(1, colors.Border)
	}
	return button
}

func Button(c *ui.Context, label string, variant Variant, disabled bool) ui.Element {
	return ButtonBase(c, variant, disabled).Padding(5, 12).Label(label).Children(func() {
		ui.Text(c, label).SingleLine()
	})
}
