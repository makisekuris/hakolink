package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

func (a *application) receiveSessions(c *ui.Context, live []share.ReceiveSession) {
	rows := a.receive.rows(live)
	hint := "暂无接收会话"
	if a.server == nil {
		hint = "启动服务后可开启接收链接"
	}
	if len(live) > 0 {
		now := time.Now()
		nextDay := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
		c.After(nextDay.Sub(now))
	}
	a.receive.list.Key = func(i int) any { return rows[i].number }
	transferList(c, &a.receive.list, len(rows), transferListOptions{
		label: "接收会话", toolbarLabel: "接收文件操作", emptyHint: hint,
		addLabel: "添加接收链接", addDisabled: a.server == nil || a.receive.directory == "" || a.receive.choosing,
		onAdd: a.newReceiveForm,
	}, func(i int) {
		row := rows[i]
		a.receiveSessionCard(c, row.ReceiveSession, row.number, i < len(live))
	})
}

func receiveSessionName(number int) string { return fmt.Sprintf("接收会话 %d", number) }

func (a *application) showReceiveLinks(path string, number int) {
	a.links = linkDialog{open: true, path: path, title: receiveSessionName(number) + " 的链接"}
}

func (a *application) receiveSessionCard(c *ui.Context, session share.ReceiveSession, number int, live bool) {
	t := c.Theme()
	name := receiveSessionName(number)
	open := live && session.Status == share.ReceiveOpen
	state := "已关闭"
	if open {
		state = "接收中"
	} else if live && session.Status == share.ReceiveExpired {
		state = "已过期"
	}
	deadline, hint := receiveDeadline(session, live, time.Now())
	transferCard(c, activeReceiveCount(session.Files) > 0, func() {
		ui.Text(c, name).Role(ui.RoleHeading).SingleLine().FontSize(17).FontWeight(650)
		ui.Row(c).Wrap().AlignItems(ui.Baseline).GapX(12).GapY(3).FontSize(13).TextColor(t.TextMuted).Children(func() {
			transferSummaryStatus(c, deadline, hint, state, open)
			ui.Text(c, "单文件上限 "+byteSize(uint64(session.MaxBytes))).SingleLine()
		})
	}, func() {
		if live && session.Status == share.ReceiveExpired {
			a.receiveRenewButton(c.Key("renew"), number, session.LinkPath)
		} else {
			transferShareButton(c.Key("links"), name, open, func() {
				a.showReceiveLinks(session.LinkPath, number)
			})
			toggle := a.receiveStatusSwitch(c.Key("receive-status"), name, session, open, live)
			if a.receive.focusAfterRenew == number {
				toggle.Focus()
				a.receive.focusAfterRenew = 0
			}
		}
		transferIconButton(c.Key("receive-remove"), trashIcon, "从列表删除 "+name, "从列表删除", buttonDestructive, false).
			OnClick(func() {
				a.receiveRemoval = receiveRemoveDialog{open: true, number: number, path: session.LinkPath}
			})
	}, func() {
		for _, file := range session.Files {
			ui.Divider(c)
			a.receiveFileRow(c, file, open)
		}
	})
}

func (a *application) receiveStatusSwitch(c *ui.Context, name string, session share.ReceiveSession, open, live bool) ui.Element {
	server := a.server
	value := open
	hint := "关闭链接，已开始的上传可以继续"
	switch {
	case !live:
		hint = "此链接随上一轮服务停止而关闭"
	case !open:
		hint = "重新开启原链接，沿用原有效期"
	}
	return transferLinkSwitch(c.Key("receive-switch"), &value, open, !live || server == nil, name+" · 接收链接", hint).OnChange(func() {
		if server != a.server || !server.SetReceiveOpen(session.LinkPath, value) {
			a.toast = "接收链接已过期或不可用"
		}
	})
}
