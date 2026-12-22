package components

import "github.com/egoist/mygo/ui"

const (
	transferCardRadius = 10
	summaryHeight      = 20
	// Align group header actions with the content inside a card's border.
	TransferCardInset = 15
	// Leave room for CJK fallback glyphs and the optional source icon.
	TransferTitleHeight = 26
)

func TransferTitle(c *ui.Context, name string) ui.Element {
	return ui.Text(c, name).SingleLine().FontSize(17).FixedLineHeight(TransferTitleHeight).FontWeight(650)
}

func SummaryRow(c *ui.Context) ui.Element {
	// Reserve one line with room for restriction tags. A wrapped summary
	// can grow without shifting the actions on ordinary single-line rows.
	return ui.Row(c).AlignItems(ui.Center).AlignContent(ui.Center).MinHeight(summaryHeight).Gap(6).FontSize(13).
		TextColor(c.Theme().TextMuted).FontFeatures("tnum")
}

func SummaryTag(c *ui.Context, label, hint string) {
	const border = 1
	t := c.Theme()
	// Let the line box use the full space between the borders. MyGo
	// expands a line to fit its tallest glyph even with FixedLineHeight.
	ui.Text(c, label).SingleLine().TruncateMiddle().FontSize(12).FontWeight(600).
		FixedLineHeight(summaryHeight-2*border).PaddingX(6).
		TextColor(t.Text).Background(t.SurfacePressed).Border(border, t.Border).Radius(5).
		Tooltip(hint).Shrink(1).MinWidth(0)
}

func SummaryStatus(c *ui.Context, summary, hint, status string, active bool) {
	t := c.Theme()
	ink := t.TextMuted
	if active {
		ink = ButtonColors(t, Success).Ink
	}
	ui.Row(c).AlignItems(ui.Baseline).Gap(8).Shrink(0).IgnoreInput(hint == "").Children(func() {
		text := ui.Text(c, summary).SingleLine().FontFeatures("tnum")
		if hint != "" {
			text.Tooltip(hint)
		}
		ui.Text(c, status).Role(ui.RoleStatus).SingleLine().FontWeight(600).TextColor(ink)
	})
}

func TransferActions(c *ui.Context) ui.Element {
	return ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0)
}

func TransferCard(c *ui.Context, showGlow bool, summary, actions, details func()) ui.Element {
	const borderWidth = 1
	t := c.Theme()
	border := t.Border
	card := ui.Column(c).Gap(7).Padding(10, TransferCardInset-borderWidth).Radius(transferCardRadius).Background(CardBackground(t))
	if showGlow {
		transferActivityGlow(card, t)
	}
	if card.Hovered() {
		border = border.Mix(t.Text, .14)
		card.Shadow(0, 1, 3, 0, ui.RGB(0, 0, 0).Alpha(.08))
	}
	card.Border(borderWidth, border).Children(func() {
		// Let the card handle its unused space. Buttons and hints still take input.
		ui.Row(c).PassThrough().AlignItems(ui.Center).Gap(12).Children(func() {
			// Center the visible text optically while keeping the controls centered.
			ui.Column(c).PassThrough().Grow(1).MinWidth(0).Gap(2).Bottom(1).Children(summary)
			TransferActions(c).PassThrough().Children(actions)
		})
		if details != nil {
			details()
		}
	})
	return card
}
