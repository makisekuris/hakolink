package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"hakolink/internal/networkview"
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

func (r *rows) add(text string, style ansi.Style) {
	text = transferfmt.TerminalText(text)
	for line := range strings.SplitSeq(ansi.Hardwrap(text, r.width, true), "\n") {
		if r.width == 1 {
			line = ansi.Truncate(line, 1, "…")
		}
		r.lines = append(r.lines, style.Styled(line))
	}
}

// Both transfer screens scroll the address list and the file list together.
type screen struct {
	links                  []share.Link
	primaryCount, selected int
	showOther, showQR      bool
	qr                     terminalQR
	notice                 string

	width, height        int
	offset, selectedLine int
	header, files        []string
}

type tickMsg struct{}

func (m *screen) Init() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *screen) visibleLinks() []share.Link {
	if m.showOther {
		return m.links
	}
	return m.links[:m.primaryCount]
}

func (m *screen) otherLinkCount() int {
	return len(m.links) - m.primaryCount
}

func (m *screen) setLinks(links []share.Link) {
	primary, other := networkview.GroupLinks(links, nil)
	m.links = append(primary, other...)
	m.primaryCount = len(primary)
	m.selected, m.showOther, m.showQR, m.notice = 0, false, false, ""
}

func (m *screen) navigate(key string, server *share.Server, path string, layoutHeader func()) tea.Cmd {
	var cmd tea.Cmd
	switch key {
	case "q", "ctrl+c":
		return tea.Quit
	case "esc":
		m.showQR = false
		return nil
	case "a":
		if m.otherLinkCount() == 0 {
			return nil
		}
		m.showOther = !m.showOther
		if !m.showOther && m.selected >= m.primaryCount {
			m.selected = 0
		}
		m.notice = ""
	case "tab", "shift+tab":
		n := len(m.visibleLinks())
		if n < 2 {
			return nil
		}
		step := 1
		if key == "shift+tab" {
			step = -1
		}
		m.selected = (m.selected + step + n) % n
		m.notice = ""
	case "y", "v":
		if key == "v" && m.showQR {
			m.showQR = false
			return nil
		}
		if len(m.visibleLinks()) == 0 {
			return nil
		}
		chosen := m.links[m.selected]
		// Links can expire between the last tick and this keypress.
		if live := server.Links(path); !slices.Contains(live, chosen) {
			m.setLinks(live)
		} else if key == "v" {
			m.showQR = true
			m.notice = ""
		} else {
			m.notice = "已请求终端复制所选链接"
			cmd = tea.SetClipboard(chosen.URL)
		}
	default:
		if !m.showQR {
			m.scroll(key)
		}
		return nil
	}
	layoutHeader()
	if key != "a" || !m.showOther {
		m.revealSelection()
	}
	return cmd
}

func (m *screen) addLinks(r *rows) {
	links := m.visibleLinks()
	otherCount := m.otherLinkCount()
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
	actions := "v 二维码   y 复制所选链接"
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
}

func (m *screen) pageSize() int  { return max(1, m.height-1) }
func (m *screen) maxOffset() int { return max(0, len(m.header)+len(m.files)-m.pageSize()) }
func (m *screen) clampOffset()   { m.offset = min(max(0, m.offset), m.maxOffset()) }

func (m *screen) scroll(key string) {
	switch key {
	case "up":
		m.offset--
	case "down":
		m.offset++
	case "pgup":
		m.offset -= m.pageSize()
	case "pgdown":
		m.offset += m.pageSize()
	case "home":
		m.offset = 0
	case "end":
		m.offset = m.maxOffset()
	}
	m.clampOffset()
}

func (m *screen) revealSelection() {
	if m.selectedLine < m.offset || m.selectedLine+1 >= m.offset+m.pageSize() {
		m.offset = min(m.selectedLine, m.maxOffset())
	}
}

func progressBar(sent, total uint64, active bool) string {
	text, percent := transferfmt.ProgressLabel(sent, total)
	if active {
		filled := percent / 10
		text = "[" + strings.Repeat("#", filled) + strings.Repeat("-", 10-filled) + "] " + text
	}
	return text
}

func (m *screen) view(title, footer string) tea.View {
	header, files, offset := m.header, m.files, m.offset
	if m.showQR {
		link := m.links[m.selected]
		label := link.URL
		if link.Network.Prefix.Addr().IsLoopback() {
			label = "仅本机可用  " + label
		}
		header = []string{accent.Styled(ansi.Truncate(label, m.width, "…"))}
		files = m.qr.render(link.URL, m.width, m.pageSize()-1)
		offset = 0
		footer = "v/Esc 返回   Tab 切换网络   y 复制   q 退出"
		if m.notice != "" {
			footer = "v/Esc 返回   " + m.notice
		}
	} else if footer == "" {
		footer = "↑↓ 滚动   PgUp/PgDn 翻页   Home/End 首尾   q/Ctrl+C 退出"
		if ansi.StringWidth(footer) > m.width {
			footer = "↑↓ 滚动   q 退出"
		}
	}
	var content strings.Builder
	for line := 0; line < m.pageSize(); line++ {
		if line > 0 {
			content.WriteByte('\n')
		}
		i := offset + line
		switch {
		case i < len(header):
			content.WriteString(header[i])
		case i-len(header) < len(files):
			content.WriteString(files[i-len(header)])
		}
	}
	if m.height > 1 {
		content.WriteByte('\n')
		content.WriteString(ansi.Truncate(footer, m.width, ""))
	}
	view := tea.NewView(content.String())
	view.AltScreen = true
	view.WindowTitle = "HakoLink · " + title
	return view
}
