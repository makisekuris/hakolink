package components

import "github.com/egoist/mygo/ui"

// ListInset reserves space outside the cards for the activity glow. The toolbar
// uses the same inset, so its first action starts at the card border.
const ListInset = 6

// TransferCardGap is also the space for a manual ordering insertion line.
const TransferCardGap = 8

type TransferListOptions struct {
	Label, ToolbarLabel, EmptyHint string
	AddLabel, AddTooltip           string
	AddDisabled                    bool
	OnAdd                          func()
	// Actions can put additional controls alongside the standard add button.
	Actions func(add func() ui.Element)
	// Joined rows supply their own spacing inside and between sections.
	Joined bool
}

func TransferList(c *ui.Context, state *ui.ListState, count int, options TransferListOptions, row func(int)) {
	add := func() ui.Element {
		button := Button(c, options.AddLabel, TransferAdd, options.AddDisabled).OnClick(options.OnAdd)
		if options.AddTooltip != "" {
			button.Tooltip(options.AddTooltip)
		}
		return button
	}
	actions := func() { add() }
	if options.Actions != nil {
		actions = func() { options.Actions(add) }
	}
	if count == 0 {
		ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
			ui.Text(c, options.EmptyHint).TextColor(c.Theme().TextMuted)
			actions()
		})
		return
	}
	ui.Toolbar(c, actions).Label(options.ToolbarLabel).Orientation(ui.Horizontal).
		Gap(8).Padding(0, ListInset).Margin(0, 0, 8).Shrink(0)
	var gap float32 = TransferCardGap
	if options.Joined {
		gap = 0
	}
	ui.List(c.Key("transfer-list"), state, count, row).Grow(1).Gap(gap).Padding(ListInset).Label(options.Label)
}
