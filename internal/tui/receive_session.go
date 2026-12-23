package tui

import (
	"time"

	"hakolink/internal/share"
)

var renewalOptions = [...]struct {
	label    string
	lifetime time.Duration
}{
	{"10 分钟", share.ReceiveLinkLifetime},
	{"30 分钟", 30 * time.Minute},
	{"1 小时", time.Hour},
	{"1 天", 24 * time.Hour},
	{"不自动失效（never）", 0},
}

type sessionPrompt struct {
	path   string
	remove bool
	choice int
}

func (m *model) sessionAction(key string) {
	path := m.state.LinkPath
	if path == "" {
		return
	}
	switch key {
	case "c", "o":
		if key == "c" && m.state.Status == share.ReceiveOpen || key == "o" && m.state.Status == share.ReceiveRevoked {
			m.finishSessionAction(m.server.SetReceiveOpen(path, key == "o"))
		}
	case "r", "d":
		m.refresh()
		if m.state.LinkPath != path || key == "r" && m.state.Status != share.ReceiveExpired {
			return
		}
		m.prompt = &sessionPrompt{path: path, remove: key == "d"}
		m.notice, m.offset = "", 0
		m.layoutHeader()
		m.revealSelection()
	}
}

func (m *model) updateSessionPrompt(key string) {
	p := m.prompt
	switch key {
	case "esc":
		m.prompt, m.offset = nil, 0
		m.refresh()
	case "enter":
		m.refresh()
		if m.prompt != p {
			return
		}
		if p.remove {
			m.server.RemoveReceive(p.path)
			m.finishSessionAction(true)
		} else {
			m.finishSessionAction(m.server.RenewReceive(p.path, renewalOptions[p.choice].lifetime))
		}
	case "left", "right", "tab", "shift+tab":
		if p.remove {
			return
		}
		step := 1
		if key == "left" || key == "shift+tab" {
			step = -1
		}
		p.choice = (p.choice + step + len(renewalOptions)) % len(renewalOptions)
		m.layoutHeader()
		m.revealSelection()
	default:
		m.scroll(key)
	}
}

func (m *model) finishSessionAction(ok bool) {
	m.prompt, m.offset = nil, 0
	m.refresh()
	if !ok {
		m.notice = "接收链接状态已变更，操作未完成。"
		m.layoutHeader()
	}
}

func (m *model) layoutSessionPrompt(r *rows) {
	p := m.prompt
	if p.remove {
		m.selectedLine = len(r.lines)
		r.add("确定移除会话 "+p.path+" 及其接收记录？", warning)
		r.add("链接将永久关闭。已开始的上传会继续，已保存的文件会保留。", nil)
		return
	}
	r.add("为原链接 "+p.path+" 选择新的有效期", heading)
	for i, option := range renewalOptions {
		if i == p.choice {
			m.selectedLine = len(r.lines)
			r.add("› "+option.label, accent)
		} else {
			r.add("  "+option.label, nil)
		}
	}
	if renewalOptions[p.choice].lifetime == 0 {
		r.add(share.ReceiveNoExpiryNotice, warning)
	}
}
