package desktop

import (
	"cmp"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/desktop/receive"
	"hakolink/internal/desktop/sharing"
	"hakolink/internal/share"
)

func (a *application) transferTabs(c *ui.Context, files []share.Share, shares sharing.View, receiver receive.View) {
	inbox := receiver.Snapshot(c)
	states := transferTabStates(files, inbox)
	ui.Column(c).Grow(1).Gap(10).Children(func() {
		var tabs [2]ui.Element
		ui.Row(c).Justify(ui.Center).Children(func() {
			tabs = transferTabList(c, &a.tab, states)
		})
		panel := ui.Column(c.Key(a.tab)).Grow(1).Role(ui.RoleTabPanel).Label(states[a.tab].name)
		tabs[a.tab].Controls(panel)
		panel.Children(func() {
			if a.tab == 0 {
				shares.List(c, files, a.settings.Open || a.problem.open || a.links.open)
			} else {
				receiver.List(c, inbox)
			}
		})
	})
}

func transferTabList(c *ui.Context, selected *int, states [2]transferTabState) [2]ui.Element {
	t := c.Theme()
	parts := ui.TabsBase(c.Key("transfers"), selected, len(states))
	var tabs [2]ui.Element
	parts.List.Label(locales.TabsLabel()).Grow(1).Shrink(1).MaxWidth(420).Gap(3).Padding(3).
		Radius(10).Background(t.SurfaceHover).Children(func() {
		for i, state := range states {
			description := cmp.Or(state.description, state.status)
			tab := parts.Tab(i).Column().AlignItems(ui.Start).Grow(1).Shrink(1).Basis(0).
				Padding(7, 11).Gap(2).Radius(8).Label(state.name).Description(description).Tooltip(description)
			tabs[i] = tab
			titleColor := t.TextMuted
			if i == *selected {
				titleColor = t.Text
				tab.Background(components.CardBackground(t)).Border(1, t.Border.Mix(t.TextMuted, .25))
			} else if tab.Hovered() {
				tab.Background(t.SurfacePressed)
			}
			if state.level == activityTransferring {
				activityLine(c, tab)
			}
			tab.Children(func() {
				ui.Text(c, state.name).SingleLine().FontSize(15).FontWeight(650).TextColor(titleColor)
				ink := t.TextMuted
				if state.level == activityTransferring {
					ink = t.Accent
				}
				ui.Text(c, state.status).SingleLine().FontSize(12).FontFeatures("tnum").TextColor(ink)
			})
		}
	})
	return tabs
}
