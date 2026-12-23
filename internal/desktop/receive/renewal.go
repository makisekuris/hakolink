package receive

import (
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/share"
)

func localMinute(deadline, now time.Time) string {
	local := deadline.In(now.Location())
	switch local.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		return locales.ReceiveToday(locales.Minute(local))
	case now.AddDate(0, 0, 1).Format(time.DateOnly):
		return locales.ReceiveTomorrow(locales.Minute(local))
	default:
		return locales.DateMinute(local)
	}
}

func (v View) renewButton(c *ui.Context, number int, path string) {
	server := v.Server()
	name := sessionName(number)
	button := ui.PopoverMenuButton(c, locales.ReceiveRenew(), func(m *ui.Menu) {
		now := time.Now()
		for _, choice := range []struct {
			label    string
			lifetime time.Duration
		}{
			{locales.ReceiveTenMinutes(), share.ReceiveLinkLifetime}, {locales.ReceiveThirtyMinutes(), 30 * time.Minute},
			{locales.ReceiveOneHour(), time.Hour}, {locales.ReceiveOneDay(), 24 * time.Hour}, {locales.CommonNever(), 0},
		} {
			item := m.Item(choice.label)
			var until string
			if choice.lifetime > 0 {
				until = localMinute(now.Add(choice.lifetime), now)
				item.Trailing(until)
			} else {
				hint := locales.ReceiveManualClose()
				item.Subtitle(hint).Content(func(x ui.MenuItemContent) {
					c := x.Context
					ui.Row(c).AlignItems(ui.Baseline).Justify(ui.SpaceBetween).Gap(12).Children(func() {
						ui.Text(c, choice.label).TextColor(x.Text).SingleLine()
						ui.Text(c, hint).Bold().TextColor(c.Theme().Danger.Mix(x.Text, .35)).SingleLine()
					})
				})
			}
			if item.Chosen() {
				if server == nil || server != v.Server() || !server.RenewReceive(path, choice.lifetime) {
					v.Toast(locales.ReceiveServiceChanged())
					continue
				}
				v.focusAfterRenew = number
				if choice.lifetime == 0 {
					v.Toast(locales.ReceiveRenewedNever(name))
				} else {
					v.Toast(locales.ReceiveRenewedUntil(name, until))
				}
			}
		}
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd}).
		Label(locales.ReceiveRenewLabel(name)).Tooltip(locales.ReceiveRenewHint())
	components.StyleButton(c, button, components.Outline, server == nil).Radius(components.TransferButtonRadius)
}
