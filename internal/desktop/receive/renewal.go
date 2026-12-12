package receive

import (
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/share"
)

func localMinute(deadline, now time.Time) string {
	local := deadline.In(now.Location())
	switch local.Format(time.DateOnly) {
	case now.Format(time.DateOnly):
		return "今天 " + local.Format("15:04")
	case now.AddDate(0, 0, 1).Format(time.DateOnly):
		return "明天 " + local.Format("15:04")
	default:
		return local.Format("2006-01-02 15:04")
	}
}

func (v View) renewButton(c *ui.Context, number int, path string) {
	server := v.Server()
	name := sessionName(number)
	button := ui.PopoverMenuButton(c, "续期", func(m *ui.Menu) {
		now := time.Now()
		for _, choice := range []struct {
			label    string
			lifetime time.Duration
		}{
			{"10 分钟", share.ReceiveLinkLifetime}, {"30 分钟", 30 * time.Minute},
			{"1 小时", time.Hour}, {"1 天", 24 * time.Hour}, {"不失效", 0},
		} {
			item := m.Item(choice.label)
			var until string
			if choice.lifetime > 0 {
				until = localMinute(now.Add(choice.lifetime), now)
				item.Trailing(until)
			} else {
				const hint = "需手动关闭"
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
					v.Toast("会话状态已变更，请查看当前状态")
					continue
				}
				v.focusAfterRenew = number
				if choice.lifetime == 0 {
					v.Toast(name + " 已续期，原链接不会自动失效")
				} else {
					v.Toast(name + " 已续期，" + until + " 到期")
				}
			}
		}
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd}).
		Label("续期，" + name).Tooltip("为原接收链接选择有效期")
	components.StyleButton(c, button, components.Outline, server == nil).Radius(components.TransferButtonRadius)
}
