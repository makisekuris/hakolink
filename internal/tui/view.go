package tui

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

func (m *model) layoutHeader() {
	r := rows{width: m.width}
	r.add("HakoLink  ·  接收文件", accent)
	r.add("接收目录  "+m.directory, nil)
	if m.space.Total > 0 {
		r.add("目标磁盘  可用 "+transferfmt.Bytes(float64(m.space.Available))+
			" / 总容量 "+transferfmt.Bytes(float64(m.space.Total)), nil)
	}
	if m.networkIssue != nil {
		r.add("网络提示  "+m.networkIssue.Error(), nil)
	}
	r.add("", nil)

	if m.form != nil {
		m.layoutForm(&r)
		r.add("", nil)
		m.header = r.lines
		m.clampOffset()
		return
	}
	if len(m.sessions) > 1 && m.prompt == nil {
		r.add(fmt.Sprintf("会话 %d / %d   ←/→ 切换会话", len(m.sessions)-m.session, len(m.sessions)), heading)
	}
	switch {
	case m.prompt != nil:
		m.layoutSessionPrompt(&r)
	case m.state.Status == share.ReceiveOpen:
		if m.state.ExpiresAt.IsZero() {
			r.add("接收链接  ·  不自动失效", heading)
			r.add(share.ReceiveNoExpiryNotice, warning)
		} else {
			seconds := max(0, int64(math.Ceil(time.Until(m.state.ExpiresAt).Seconds())))
			r.add(fmt.Sprintf("接收链接  ·  %s 到期（剩余 %02d:%02d）",
				m.state.ExpiresAt.Local().Format(time.DateTime), seconds/60, seconds%60), heading)
		}
		m.addFileLimit(&r, m.state.MaxBytes)
		m.addLinks(&r)
		r.add("c 关闭当前链接   d 移除会话   n 新建链接", nil)
	case m.state.Status == share.ReceiveExpired:
		r.add("接收链接已到期", heading)
		r.add("r 续期   d 移除会话   n 新建链接", nil)
	case m.state.Status == share.ReceiveRevoked:
		deadline := "原链接不自动失效"
		if !m.state.ExpiresAt.IsZero() {
			deadline = m.state.ExpiresAt.Local().Format(time.DateTime) + " 到期"
		}
		r.add("接收链接已关闭  ·  "+deadline, heading)
		r.add("o 重新开启原链接   d 移除会话   n 新建链接", nil)
	default:
		r.add("暂无接收会话。按 n 新建链接。", heading)
	}
	if m.prompt == nil && m.state.Status != share.ReceiveOpen && slices.ContainsFunc(m.state.Files, func(file share.ReceivedFile) bool {
		return file.Status == share.ReceiveActive
	}) {
		r.add("已开始的上传会继续。", nil)
	}
	if m.notice != "" {
		r.add(m.notice, nil)
	}
	r.add("", nil)
	m.header = r.lines
	m.clampOffset()
}

func (m *model) addFileLimit(r *rows, limit int64) {
	text := "单文件上限  " + transferfmt.Bytes(float64(limit))
	var style ansi.Style
	if m.space.Available > 0 {
		text += fmt.Sprintf("（占可用空间 %.1f%%）", float64(limit)/float64(m.space.Available)*100)
	}
	switch m.space.Severity(limit) {
	case share.ReceiveSpaceWarning:
		text, style = text+"  超过可用空间的 80%", warning
	case share.ReceiveSpaceCritical:
		text, style = text+"  超过可用空间的 90%", failed
	}
	r.add(text, style)
}

func (m *model) layoutFiles() {
	if m.state.Status == "" && len(m.state.Files) == 0 {
		m.files = nil
		return
	}
	r := rows{width: m.width}
	r.add(fmt.Sprintf("本会话接收记录（%d）", len(m.state.Files)), heading)
	if len(m.state.Files) == 0 {
		empty := "暂无接收记录"
		if m.state.Status == share.ReceiveOpen {
			empty = "等待对方上传文件"
		}
		r.add(empty, nil)
	}
	for i, file := range m.state.Files {
		if i > 0 {
			r.add("", nil)
		}
		var status string
		var style ansi.Style
		var speed float64
		rateLabel := "平均"
		switch file.Status {
		case share.ReceiveActive:
			status, style = "接收中", accent
			speed, rateLabel = m.active[file.ID].bytesPerSecond, "实时"
		case share.ReceiveSaved:
			status, style = "已保存", saved
		case share.ReceiveFailed:
			status, style = "接收失败", failed
		}
		if file.Status != share.ReceiveActive {
			speed = transferRate(file.Bytes, file.FinishedAt.Sub(file.StartedAt))
		}
		r.add(status+"  "+file.Name, style)
		rate := "—"
		if speed >= 0 {
			rate = transferfmt.Bytes(speed) + "/s"
		}
		r.add("  "+progress(file)+"   "+rateLabel+" "+rate, nil)
		r.add("  来源 "+file.IP+"   "+file.StartedAt.Local().Format("01-02 15:04:05 开始"), nil)
		switch file.Status {
		case share.ReceiveSaved:
			r.add("  已存入 "+filepath.Join(file.Directory, file.SavedName), nil)
		case share.ReceiveFailed:
			r.add("  错误 "+file.Error, nil)
		}
	}
	m.files = r.lines
}

func progress(file share.ReceivedFile) string {
	if file.Total < 0 {
		return "已接收 " + transferfmt.Bytes(float64(file.Bytes)) + "（总大小未知）"
	}
	return progressBar(uint64(file.Bytes), uint64(file.Total), file.Status == share.ReceiveActive)
}

func (m *model) View() tea.View {
	var footer string
	if m.form != nil {
		footer = "输入替换当前值   Tab/Shift+Tab 切换字段   Enter 开启   Esc 取消   ↑↓ 滚动"
		if ansi.StringWidth(footer) > m.width {
			footer = "Tab 切换  ↵ 开启  Esc 取消"
		}
	} else if m.prompt != nil {
		footer = "←/→ 选择有效期   Enter 续期   Esc 取消   ↑↓ 滚动"
		if m.prompt.remove {
			footer = "Enter 确认移除   Esc 取消   ↑↓ 滚动"
		}
		if ansi.StringWidth(footer) > m.width {
			footer = "↵ 确认  Esc 取消"
			if !m.prompt.remove {
				footer += "  ←/→ 选择"
			}
		}
	}
	return m.screen.view("接收文件", footer)
}
