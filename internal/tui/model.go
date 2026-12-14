// Package tui displays incoming HakoLink uploads in a terminal.
package tui

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"hakolink/internal/networkview"
	"hakolink/internal/share"
)

type model struct {
	server       *share.Server
	directory    string
	networkIssue error
	settings     LinkSettings
	space        share.ReceiveSpace
	form         *linkForm

	state        share.ReceiveSession
	sessions     []share.ReceiveSession
	session      int // Index in the newest-first snapshot.
	revision     uint64
	links        []share.Link // Primary links first, followed by other links.
	primaryCount int
	selected     int
	showOther    bool
	opening      bool
	notice       string

	active map[uint64]sample

	width, height int
	offset        int // First visible line of the combined link and file sections.
	selectedLine  int
	header, files []string
}

type sample struct {
	at             time.Time
	bytes          int64
	bytesPerSecond float64
}

// New opens the terminal's first link on the running server.
func New(server *share.Server, directory string, settings LinkSettings, networkIssue error) (tea.Model, error) {
	opened := openLink(server, directory, settings)
	if opened.err != nil {
		return nil, opened.err
	}
	m := &model{
		server: server, directory: directory, settings: settings, space: opened.space,
		networkIssue: networkIssue, width: 80, height: 24,
	}
	m.refresh()
	return m, nil
}

type tickMsg struct{}

func (m *model) Init() tea.Cmd {
	return tea.Tick(500*time.Millisecond, func(time.Time) tea.Msg { return tickMsg{} })
}

func (m *model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		m.refresh()
		return m, m.Init()
	case openedMsg:
		m.opening = false
		m.space = msg.space
		m.refresh()
		if msg.err != nil {
			m.form.issue = "开启接收链接失败：" + msg.err.Error()
		} else {
			m.settings, m.form, m.offset = msg.settings, nil, 0
			m.selectSession(0)
			m.layoutFiles()
		}
		m.layoutHeader()
	case tea.WindowSizeMsg:
		m.width, m.height = max(1, msg.Width), max(1, msg.Height)
		m.layoutFiles()
		m.layoutHeader()
	case tea.PasteMsg:
		if m.form != nil && !m.opening {
			m.form.insert(msg.Content)
			m.layoutHeader()
		}
	case tea.KeyPressMsg:
		if msg.String() == "ctrl+c" {
			return m, tea.Quit
		}
		if m.form != nil {
			return m, m.updateForm(msg)
		}
		switch msg.String() {
		case "q":
			return m, tea.Quit
		case "n":
			m.startForm()
		case "left", "right":
			if count := len(m.sessions); count > 1 {
				step := 1
				if msg.String() == "right" {
					step = -1
				}
				m.selectSession((m.session + step + count) % count)
				m.offset = 0
				m.layoutFiles()
				m.layoutHeader()
			}
		case "a":
			if m.state.Status == share.ReceiveOpen && m.otherLinkCount() > 0 {
				m.showOther = !m.showOther
				if !m.showOther && m.selected >= m.primaryCount {
					m.selected = 0
				}
				m.notice = ""
				m.layoutHeader()
				if !m.showOther {
					m.revealSelection()
				}
			}
		case "c":
			if m.state.Status == share.ReceiveOpen {
				m.server.CloseReceive(m.state.LinkPath)
				m.offset = 0
				m.refresh()
			}
		case "tab", "shift+tab":
			if n := len(m.visibleLinks()); n > 1 {
				step := 1
				if msg.String() == "shift+tab" {
					step = -1
				}
				m.selected = (m.selected + step + n) % n
				m.notice = ""
				m.layoutHeader()
				m.revealSelection()
			}
		case "y":
			// The displayed link can expire between a refresh and this keypress.
			visible := m.visibleLinks()
			if len(visible) > 0 && slices.Contains(m.server.Links(m.state.LinkPath), visible[m.selected]) {
				m.notice = "已请求终端复制所选链接"
				m.layoutHeader()
				m.revealSelection()
				return m, tea.SetClipboard(visible[m.selected].URL)
			}
			m.refresh()
		default:
			m.scroll(msg.String())
		}
	}
	return m, nil
}

func (m *model) visibleLinks() []share.Link {
	if m.showOther {
		return m.links
	}
	return m.links[:m.primaryCount]
}

func (m *model) otherLinkCount() int {
	return len(m.links) - m.primaryCount
}

func (m *model) setLinks(links []share.Link) {
	primary, other := networkview.GroupLinks(links, nil)
	m.links = append(primary, other...)
	m.primaryCount = len(primary)
	m.selected, m.showOther, m.notice = 0, false, ""
}

func (m *model) refresh() {
	revision := m.server.ReceiveRevision()
	changed := len(m.files) == 0 || revision != m.revision
	if changed {
		m.sessions = m.server.ReceiveSnapshot()
		if len(m.sessions) > 0 {
			index := slices.IndexFunc(m.sessions, func(s share.ReceiveSession) bool {
				return s.LinkPath == m.state.LinkPath
			})
			m.selectSession(max(0, index))
		}
		m.revision = revision
	}

	// Sample when the snapshot is read, even if the event loop handled a tick late.
	if changed || len(m.active) > 0 {
		m.sampleActive(time.Now())
		m.layoutFiles()
	}
	m.layoutHeader()
}

func (m *model) selectSession(index int) {
	state := m.sessions[index]
	if state.LinkPath != m.state.LinkPath || state.Status != m.state.Status {
		m.setLinks(m.server.Links(state.LinkPath))
	}
	m.state, m.session = state, index
}

func (m *model) sampleActive(now time.Time) {
	next := make(map[uint64]sample)
	for _, session := range m.sessions {
		for _, file := range session.Files {
			if file.Status != share.ReceiveActive {
				continue
			}
			from, delta := file.StartedAt, file.Bytes
			if previous, ok := m.active[file.ID]; ok {
				from, delta = previous.at, file.Bytes-previous.bytes
			}
			next[file.ID] = sample{at: now, bytes: file.Bytes, bytesPerSecond: transferRate(delta, now.Sub(from))}
		}
	}
	m.active = next
}

func transferRate(bytes int64, elapsed time.Duration) float64 {
	if elapsed <= 0 {
		return -1
	}
	return float64(bytes) / elapsed.Seconds()
}

func (m *model) pageSize() int  { return max(1, m.height-1) }
func (m *model) maxOffset() int { return max(0, len(m.header)+len(m.files)-m.pageSize()) }
func (m *model) clampOffset()   { m.offset = min(max(0, m.offset), m.maxOffset()) }

func (m *model) scroll(key string) {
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

func (m *model) revealSelection() {
	if m.selectedLine < m.offset || m.selectedLine+1 >= m.offset+m.pageSize() {
		m.offset = min(m.selectedLine, m.maxOffset())
	}
}
