// Package tui displays HakoLink transfers in a terminal.
package tui

import (
	"slices"
	"time"

	tea "charm.land/bubbletea/v2"

	"hakolink/internal/cli"
	"hakolink/internal/share"
)

type model struct {
	server       *share.Server
	directory    string
	networkIssue error
	settings     cli.LinkSettings
	space        share.ReceiveSpace
	form         *linkForm
	prompt       *sessionPrompt

	state    share.ReceiveSession
	sessions []share.ReceiveSession
	session  int // Index in the newest-first snapshot.
	revision uint64
	opening  bool
	screen
	active map[uint64]sample
}

type sample struct {
	at             time.Time
	bytes          int64
	bytesPerSecond float64
}

// NewReceiver opens the terminal's first link on the running server.
func NewReceiver(server *share.Server, directory string, settings cli.LinkSettings, networkIssue error, qr bool) (tea.Model, error) {
	opened := openLink(server, directory, settings)
	if opened.err != nil {
		return nil, opened.err
	}
	m := &model{
		server: server, directory: directory, settings: settings, space: opened.space,
		networkIssue: networkIssue, screen: screen{width: 80, height: 24},
	}
	m.refresh()
	m.showQR = qr && len(m.links) > 0
	return m, nil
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
		if m.showQR {
			return m, m.navigate(msg.String(), m.server, m.state.LinkPath, m.layoutHeader)
		}
		if m.form != nil {
			return m, m.updateForm(msg)
		}
		if m.prompt != nil {
			m.updateSessionPrompt(msg.String())
			return m, nil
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
		case "c", "o", "r", "d":
			m.sessionAction(msg.String())
		default:
			return m, m.navigate(msg.String(), m.server, m.state.LinkPath, m.layoutHeader)
		}
	}
	return m, nil
}

func (m *model) refresh() {
	revision := m.server.ReceiveRevision()
	changed := m.sessions == nil || revision != m.revision
	if changed {
		m.sessions = m.server.ReceiveSnapshot()
		index := slices.IndexFunc(m.sessions, func(s share.ReceiveSession) bool {
			return s.LinkPath == m.state.LinkPath
		})
		if index < 0 {
			// After removal keep the nearest row in the newest-first list.
			index = max(0, min(m.session, len(m.sessions)-1))
			m.offset = 0
		}
		m.selectSession(index)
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
	var state share.ReceiveSession
	if len(m.sessions) > 0 {
		state = m.sessions[index]
	}
	if state.LinkPath != m.state.LinkPath || state.Status != m.state.Status {
		var links []share.Link
		if state.Status == share.ReceiveOpen {
			links = m.server.Links(state.LinkPath)
		}
		m.setLinks(links)
		if p := m.prompt; p != nil && (p.path != state.LinkPath || !p.remove) {
			m.prompt, m.offset, m.notice = nil, 0, "会话状态已变更，操作已取消。"
		}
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
