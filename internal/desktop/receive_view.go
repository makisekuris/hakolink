package desktop

import (
	"fmt"
	"path/filepath"

	"github.com/egoist/mygo/ui"

	"lanshare/internal/share"
	"lanshare/internal/transferfmt"
)

func (a *application) receiveSessions(c *ui.Context, live []share.ReceiveSession) {
	rows := a.receive.rows(live)
	hint := "暂无接收会话"
	if a.server == nil {
		hint = "启动服务后可开启接收链接"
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
	progress := activeReceiveProgress(session.Files)
	open := session.Status == share.ReceiveOpen
	linkState, deadlinePrefix := string(session.Status), "有效至 "
	switch session.Status {
	case share.ReceiveOpen:
		linkState = "接收中"
	case share.ReceiveRevoked:
		linkState, deadlinePrefix = "已关闭", "原定到期 "
	case share.ReceiveExpired:
		linkState, deadlinePrefix = "已过期", "到期时间 "
	}
	deadline := "不失效"
	if !session.ExpiresAt.IsZero() {
		deadline = deadlinePrefix + localDateTime(session.ExpiresAt)
	} else if session.Status == share.ReceiveRevoked {
		deadline = "原设为不失效"
	}
	transferCard(c, progress.active > 0, func() {
		ui.Text(c, name).Role(ui.RoleHeading).SingleLine().FontSize(17).FontWeight(650)
		ui.Row(c).Wrap().GapX(12).GapY(3).FontSize(13).TextColor(t.TextMuted).Children(func() {
			ui.Text(c, deadline).FontFeatures("tnum")
			ui.Text(c, "单文件上限 "+byteSize(uint64(session.MaxBytes)))
		})
	}, func() {
		transferShareButton(c.Key("links"), name, open, func() {
			a.showReceiveLinks(session.LinkPath, number)
		})
		a.receiveStatusSwitch(c.Key("receive-status"), name, session, linkState, open, live)
		transferIconButton(c.Key("receive-remove"), trashIcon, "从列表删除 "+name, "从列表删除", buttonDestructive, false).
			OnClick(func() {
				a.receiveRemoval = receiveRemoveDialog{open: true, number: number, path: session.LinkPath}
			})
	}, func() {
		if progress.active > 0 {
			counts := fmt.Sprintf("接收中 (%d/%d)", progress.active, len(session.Files))
			var status string
			if progress.unknownTotal {
				status = fmt.Sprintf("%s  已收 %s  总量未知", counts, byteSize(progress.bytes))
			} else {
				_, percent := transferfmt.Progress(progress.bytes, progress.total)
				status = fmt.Sprintf("%s  %d%%  %s / %s", counts, percent, byteSize(progress.bytes), byteSize(progress.total))
			}
			ui.Text(c, status).Role(ui.RoleStatus).FontSize(14).FontWeight(600).FontFeatures("tnum")
		}
		for _, file := range session.Files {
			ui.Divider(c)
			receivedFile(c, file)
		}
	})
}

func (a *application) receiveStatusSwitch(c *ui.Context, name string, session share.ReceiveSession, state string, open, live bool) {
	t := c.Theme()
	server := a.server
	value := open
	disabled := !live || server == nil || session.Status == share.ReceiveExpired
	track := t.Border.Mix(t.Text, .45)
	if open && !disabled {
		track = ui.Hex("#15803d")
	}
	hint := "关闭链接，已开始的上传可以继续"
	switch {
	case session.Status == share.ReceiveExpired:
		hint = "链接已过期，无法重新开启"
	case !live:
		hint = "此链接随上一轮服务停止而关闭"
	case !open:
		hint = "重新开启原链接，沿用原有效期"
	}
	ui.Row(c).AlignItems(ui.Center).Gap(6).Shrink(0).Children(func() {
		ui.Switch(c.Key("receive-switch"), &value).
			Label(name + " · 接收链接").Description(hint).
			Tooltip(hint).Disabled(disabled).Background(track).OnChange(func() {
			if !server.SetReceiveOpen(session.LinkPath, value) {
				a.toast = "接收链接已过期或不可用"
			}
		})
		ui.Text(c, state).Role(ui.RoleStatus).FontSize(13).FontWeight(600).SingleLine()
	})
}

func receivedFile(c *ui.Context, file share.ReceivedFile) {
	t := c.Theme()
	status, color := string(file.Status), t.TextMuted
	switch file.Status {
	case share.ReceiveActive:
		status, color = "接收中", t.Accent
	case share.ReceiveSaved:
		status = "已保存"
	case share.ReceiveFailed:
		status, color = "接收失败", t.Danger
	}
	ui.Column(c.Key(file.ID)).Gap(5).Children(func() {
		ui.Row(c).Gap(8).Children(func() {
			ui.Text(c, file.Name).FontSize(16).FontWeight(650).Grow(1).SingleLine().Tooltip(file.Name)
			ui.Text(c, status).Role(ui.RoleStatus).TextColor(color).FontSize(13).FontWeight(600).Shrink(0)
		})
		progress := float64(-1)
		detail := "已接收 " + byteSize(uint64(file.Bytes))
		if file.Total >= 0 {
			fraction, percent := transferfmt.Progress(uint64(file.Bytes), uint64(file.Total))
			progress = fraction
			detail = fmt.Sprintf("%s / %s (%d%%)", byteSize(uint64(file.Bytes)), byteSize(uint64(file.Total)), percent)
		}
		ui.Row(c).Wrap().GapX(14).GapY(3).FontSize(13).TextColor(t.TextMuted).FontFeatures("tnum").Children(func() {
			ui.Text(c, file.IP).Font("monospace").Selectable().Tooltip("发送方 IP")
			ui.Text(c, localDateTime(file.StartedAt)).Tooltip("开始接收时间")
			ui.Text(c, detail)
		})
		switch file.Status {
		case share.ReceiveActive:
			bar := ui.Progress(c, progress).Label(file.Name + " 的接收进度").Description(detail)
			if progress < 0 && c.Preferences().ReduceMotion {
				// MyGo 0.11's indeterminate bar keeps moving under Reduce Motion.
				bar.Draw(func(p *ui.Painter, r ui.Rect) {
					r.X += r.W * .35
					r.W *= .3
					p.Fill(r, t.Accent, r.H/2)
				})
			}
		case share.ReceiveSaved:
			path := filepath.Join(file.Directory, file.SavedName)
			ui.Text(c, path).FontSize(13).SingleLine().Selectable().Tooltip(path)
		case share.ReceiveFailed:
			ui.Text(c, file.Error).FontSize(13).TextColor(t.Danger).Selectable()
		}
	})
}
