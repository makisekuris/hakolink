package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

func receiveLocalMinute(deadline, now time.Time) string {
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

func receiveDeadline(session share.ReceiveSession, live bool, now time.Time) (string, string) {
	switch {
	case !live:
		return "上次服务已停止", "此链接随上一轮服务停止而关闭"
	case !session.ExpiresAt.IsZero():
		return receiveLocalMinute(session.ExpiresAt, now) + " 到期", localDateTime(session.ExpiresAt)
	case session.Status == share.ReceiveOpen:
		return "不失效", share.ReceiveNoExpiryNotice
	default:
		return "原设为不失效", "重新开启后，原链接仍不设到期时间"
	}
}

func (a *application) receiveRenewButton(c *ui.Context, number int, path string) {
	server := a.server
	name := receiveSessionName(number)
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
				until = receiveLocalMinute(now.Add(choice.lifetime), now)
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
				if server != a.server || !server.RenewReceive(path, choice.lifetime) {
					a.toast = "会话状态已变更，请查看当前状态"
					continue
				}
				a.receive.focusAfterRenew = number
				if choice.lifetime == 0 {
					a.toast = name + " 已续期，原链接不会自动失效"
				} else {
					a.toast = name + " 已续期，" + until + " 到期"
				}
			}
		}
	}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd}).
		Label("续期，" + name).Tooltip("为原接收链接选择有效期")
	styleDesktopButton(c, button, buttonOutline, server == nil).Radius(transferButtonRadius)
}
