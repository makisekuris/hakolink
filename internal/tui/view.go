package tui

import (
	"fmt"
	"math"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

var (
	heading = ansi.NewStyle().Bold()
	accent  = ansi.NewStyle().Bold().ForegroundColor(ansi.Cyan)
	saved   = ansi.NewStyle().ForegroundColor(ansi.Green)
	warning = ansi.NewStyle().ForegroundColor(ansi.Yellow)
	failed  = ansi.NewStyle().ForegroundColor(ansi.Red)
)

type rows struct {
	width int
	lines []string
}

// Sanitize values before adding any styles. Filenames, paths, interface labels
// and errors can contain terminal escapes, line breaks or direction overrides.
func (r *rows) add(text string, style ansi.Style) {
	text = strings.Map(func(c rune) rune {
		if unicode.IsControl(c) || unicode.Is(unicode.Bidi_Control, c) || c == '\u2028' || c == '\u2029' {
			return utf8.RuneError
		}
		return c
	}, text)
	for line := range strings.SplitSeq(ansi.Hardwrap(text, r.width, true), "\n") {
		if r.width == 1 {
			line = ansi.Truncate(line, 1, "…")
		}
		r.lines = append(r.lines, style.Styled(line))
	}
}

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
	if len(m.sessions) > 1 {
		r.add(fmt.Sprintf("会话 %d / %d   ←/→ 切换会话", len(m.sessions)-m.session, len(m.sessions)), heading)
	}
	switch {
	case m.state.Status == share.ReceiveOpen:
		links := m.visibleLinks()
		otherCount := m.otherLinkCount()
		if m.state.ExpiresAt.IsZero() {
			r.add("接收链接  ·  不自动失效", heading)
			r.add(share.ReceiveNoExpiryNotice, warning)
		} else {
			seconds := max(0, int64(math.Ceil(time.Until(m.state.ExpiresAt).Seconds())))
			r.add(fmt.Sprintf("接收链接  ·  %s 到期（剩余 %02d:%02d）",
				m.state.ExpiresAt.Local().Format(time.DateTime), seconds/60, seconds%60), heading)
		}
		m.addFileLimit(&r, m.state.MaxBytes)
		for i, link := range links {
			marker := "  "
			var style ansi.Style
			if i == m.selected {
				marker, style, m.selectedLine = "› ", accent, len(r.lines)
			}
			address := link.Network
			label := address.DisplayName()
			if !address.Prefix.Addr().IsLoopback() {
				label += "  " + address.Prefix.Masked().String()
			}
			r.add(marker+label, style)
			// A URL on its own line is selectable without its network label.
			r.add(link.URL, nil)
		}
		actions := "y 复制所选链接   c 关闭当前链接   n 新建链接"
		if len(links) > 1 {
			actions = "Tab 切换网络   " + actions
		}
		if otherCount > 0 {
			toggle := fmt.Sprintf("a 展开其他地址（%d）", otherCount)
			if m.showOther {
				toggle = "a 收起其他地址"
			}
			actions = toggle + "   " + actions
		}
		r.add(actions, nil)
	case m.state.Status == share.ReceiveExpired:
		r.add("接收链接已到期。按 n 开启新链接。", heading)
	default:
		r.add("接收链接已关闭。按 n 开启新链接。", heading)
	}
	if m.state.Status != share.ReceiveOpen && slices.ContainsFunc(m.state.Files, func(file share.ReceivedFile) bool {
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
			r.add("  错误 "+file.Err.Error(), nil)
		}
	}
	m.files = r.lines
}

func progress(file share.ReceivedFile) string {
	received := transferfmt.Bytes(float64(file.Bytes))
	if file.Total < 0 {
		return "已接收 " + received + "（总大小未知）"
	}
	_, percent := transferfmt.Progress(uint64(file.Bytes), uint64(file.Total))
	text := fmt.Sprintf("%s / %s  %d%%", received, transferfmt.Bytes(float64(file.Total)), percent)
	if file.Status == share.ReceiveActive {
		filled := percent / 10
		text = "[" + strings.Repeat("#", filled) + strings.Repeat("-", 10-filled) + "] " + text
	}
	return text
}

func (m *model) View() tea.View {
	var content strings.Builder
	for line := 0; line < m.pageSize(); line++ {
		if line > 0 {
			content.WriteByte('\n')
		}
		i := m.offset + line
		switch {
		case i < len(m.header):
			content.WriteString(m.header[i])
		case i-len(m.header) < len(m.files):
			content.WriteString(m.files[i-len(m.header)])
		}
	}
	if m.height > 1 {
		footer := "↑↓ 滚动   PgUp/PgDn 翻页   Home/End 首尾   q/Ctrl+C 退出"
		if m.form != nil {
			footer = "输入替换当前值   Tab/Shift+Tab 切换字段   Enter 开启   Esc 取消   ↑↓ 滚动"
			if ansi.StringWidth(footer) > m.width {
				footer = "Tab 切换  ↵ 开启  Esc 取消"
			}
		} else if ansi.StringWidth(footer) > m.width {
			footer = "↑↓ 滚动   q 退出"
		}
		content.WriteByte('\n')
		content.WriteString(ansi.Truncate(footer, m.width, ""))
	}
	view := tea.NewView(content.String())
	view.AltScreen = true
	view.WindowTitle = "HakoLink · 接收文件"
	return view
}
