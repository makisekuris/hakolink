package desktop

import "github.com/egoist/mygo/ui"

const (
	transferCardRadius = 10
	transferListInset  = 6 // Space for the halo outside the card border.
)

type transferListOptions struct {
	label, toolbarLabel, emptyHint string
	addLabel, addTooltip           string
	addDisabled                    bool
	onAdd                          func()
}

func transferList(c *ui.Context, state *ui.ListState, count int, options transferListOptions, row func(int)) {
	add := func() {
		button := desktopButton(c, options.addLabel, buttonTransferAdd, options.addDisabled).OnClick(options.onAdd)
		if options.addTooltip != "" {
			button.Tooltip(options.addTooltip)
		}
	}
	if count == 0 {
		ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
			ui.Text(c, options.emptyHint).TextColor(c.Theme().TextMuted)
			add()
		})
		return
	}
	ui.Toolbar(c, add).Label(options.toolbarLabel).Orientation(ui.Horizontal).Padding(0, transferListInset).Shrink(0)
	ui.List(c.Key("transfer-list"), state, count, row).Grow(1).Gap(8).Padding(transferListInset).Label(options.label)
}

func transferSummaryStatus(c *ui.Context, summary, hint, status string, active bool) {
	t := c.Theme()
	ink := t.TextMuted
	if active {
		ink = buttonColors(t, buttonSuccess).ink
	}
	ui.Row(c).AlignItems(ui.Baseline).Gap(8).Shrink(0).Children(func() {
		text := ui.Text(c, summary).SingleLine().FontFeatures("tnum")
		if hint != "" {
			text.Tooltip(hint)
		}
		ui.Text(c, status).Role(ui.RoleStatus).SingleLine().FontWeight(600).TextColor(ink)
	})
}

func transferCard(c *ui.Context, showGlow bool, summary, actions, details func()) {
	t := c.Theme()
	border := t.Border
	card := ui.Column(c).Gap(7).Padding(11, 14).Radius(transferCardRadius).Background(cardBackground(t))
	if showGlow {
		transferActivityGlow(card, t)
	}
	if card.Hovered() {
		border = border.Mix(t.Text, .14)
		card.Shadow(0, 1, 3, 0, ui.RGB(0, 0, 0).Alpha(.08))
	}
	card.Border(1, border).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(12).Children(func() {
			// The title line leaves more space above its glyphs than the
			// subtitle line leaves below. Balance that visible whitespace.
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Padding(0, 0, 2).Children(summary)
			ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(actions)
		})
		if details != nil {
			details()
		}
	})
}
