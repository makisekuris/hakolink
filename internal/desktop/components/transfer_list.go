package components

import "github.com/egoist/mygo/ui"

// ListInset reserves space outside the cards for the activity glow. The toolbar
// uses the same inset, so its first action starts at the card border.
const ListInset = 6

type TransferListOptions struct {
	Label, ToolbarLabel, EmptyHint string
	AddLabel, AddTooltip           string
	AddDisabled                    bool
	OnAdd                          func()
}

func TransferList(c *ui.Context, state *ui.ListState, count int, options TransferListOptions, row func(int)) {
	add := func() {
		button := Button(c, options.AddLabel, TransferAdd, options.AddDisabled).OnClick(options.OnAdd)
		if options.AddTooltip != "" {
			button.Tooltip(options.AddTooltip)
		}
	}
	if count == 0 {
		ui.Column(c).Grow(1).Center().Gap(10).Children(func() {
			ui.Text(c, options.EmptyHint).TextColor(c.Theme().TextMuted)
			add()
		})
		return
	}
	const gap = 8
	ui.Toolbar(c, add).Label(options.ToolbarLabel).Orientation(ui.Horizontal).
		Padding(0, ListInset).Margin(0, 0, gap).Shrink(0)
	ui.List(c.Key("transfer-list"), state, count, row).Grow(1).Gap(gap).Padding(ListInset).Label(options.Label)
}
