package receive

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

// View adapts a receive Panel to the desktop's current service and callbacks.
// Server is a function so actions queued by an old frame cannot mutate a
// server that has already been stopped or replaced.
type View struct {
	*Panel
	Server     func() *share.Server
	Directory  string
	Downloads  string
	Choosing   bool
	OnStart    func(share.ReceivedFile)
	ShowLinks  func(path, title string)
	CloseLinks func(path string)
	Toast      func(string)
}

// Snapshot reads live sessions and samples upload rates. It also schedules
// the next rate and deadline repaint while the receive tab is not selected.
func (v View) Snapshot(c *ui.Context) []share.ReceiveSession {
	p := v.Panel
	server := v.Server()
	var live []share.ReceiveSession
	if server != nil {
		live = server.ReceiveSnapshot()
	}
	now := time.Now()
	p.rates.sample(server, live, now)
	if !p.rates.next.IsZero() {
		c.After(p.rates.next.Sub(now))
	}
	if len(live) > 0 {
		nextDay := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
		c.After(nextDay.Sub(now))
	}
	return live
}

// List renders the receive session list. live must be the snapshot returned
// by Snapshot for the current frame.
func (v View) List(c *ui.Context, live []share.ReceiveSession) {
	p := v.Panel
	rows := p.rows(live)
	hint := "暂无接收会话"
	if v.Server() == nil {
		hint = "启动服务后可开启接收链接"
	}
	p.list.Key = func(i int) any { return rows[i].number }
	components.TransferList(c, &p.list, len(rows), components.TransferListOptions{
		Label:        "接收会话",
		ToolbarLabel: "接收文件操作",
		EmptyHint:    hint,
		AddLabel:     "添加接收链接",
		AddDisabled:  v.Server() == nil || v.Directory == "" || v.Choosing,
		OnAdd:        func() { p.newForm(v.Directory, v.Downloads) },
	}, func(i int) {
		row := rows[i]
		v.sessionCard(c, row.ReceiveSession, row.number, i < len(live))
	})
}

// Dialogs renders the creation and removal dialogs owned by Panel.
func (v View) Dialogs(c *ui.Context) {
	v.removalDialog(c)
	v.formDialog(c)
}

func sessionName(number int) string { return fmt.Sprintf("接收会话 %d", number) }

func (v View) sessionCard(c *ui.Context, session share.ReceiveSession, number int, live bool) {
	server := v.Server()
	name := sessionName(number)
	open := live && session.Status == share.ReceiveOpen
	state := "已关闭"
	if open {
		state = "接收中"
	} else if live && session.Status == share.ReceiveExpired {
		state = "已过期"
	}
	deadline, hint := deadlineLabel(session, live, time.Now())
	components.TransferCard(c, ActiveCount(session.Files) > 0, func() {
		components.TransferTitle(c, name).Role(ui.RoleHeading)
		components.SummaryRow(c).Wrap().GapX(12).GapY(3).Children(func() {
			components.SummaryStatus(c, deadline, hint, state, open)
			ui.Text(c, "单文件上限 "+transferfmt.ByteSize(uint64(session.MaxBytes))).SingleLine()
		})
	}, func() {
		if live && session.Status == share.ReceiveExpired {
			v.renewButton(c.Key("renew"), number, session.LinkPath)
		} else {
			components.ShareButton(c.Key("links"), name+" 的链接", open, func() {
				if server == nil || server != v.Server() {
					v.Toast("会话状态已变更，请查看当前状态")
					return
				}
				v.ShowLinks(session.LinkPath, name+" 的链接")
			})
			toggle := v.statusSwitch(c.Key("receive-status"), name, session, open, live)
			if v.focusAfterRenew == number {
				toggle.Focus()
				v.focusAfterRenew = 0
			}
		}
		components.RemoveButton(c.Key("receive-remove"), name, false).OnClick(func() {
			v.removal = removalDialog{open: true, number: number, path: session.LinkPath, server: server}
		})
	}, func() {
		for _, file := range session.Files {
			ui.Divider(c)
			v.fileRow(c, file, open)
		}
	})
}

func (v View) statusSwitch(c *ui.Context, name string, session share.ReceiveSession, open, live bool) ui.Element {
	server := v.Server()
	value := open
	hint := "关闭链接，已开始的上传可以继续"
	switch {
	case !live:
		hint = "此链接随上一轮服务停止而关闭"
	case !open:
		hint = "重新开启原链接，沿用原有效期"
	}
	return components.LinkSwitch(c.Key("receive-switch"), &value, open, !live || server == nil,
		name+" · 接收链接", hint).OnChange(func() {
		if server == nil || server != v.Server() || !server.SetReceiveOpen(session.LinkPath, value) {
			v.Toast("接收链接已过期或不可用")
		}
	})
}

func deadlineLabel(session share.ReceiveSession, live bool, now time.Time) (string, string) {
	switch {
	case !live:
		return "上次服务已停止", "此链接随上一轮服务停止而关闭"
	case !session.ExpiresAt.IsZero():
		return localMinute(session.ExpiresAt, now) + " 到期", transferfmt.LocalDateTime(session.ExpiresAt)
	case session.Status == share.ReceiveOpen:
		return "不失效", share.ReceiveNoExpiryNotice
	default:
		return "原设为不失效", "重新开启后，原链接仍不设到期时间"
	}
}
