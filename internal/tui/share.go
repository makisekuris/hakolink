package tui

import (
	"fmt"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"hakolink/internal/downloadview"
	"hakolink/internal/history"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

// A sharing command owns one temporary publication, either a file or a group.
type shareModel struct {
	screen
	server       *share.Server
	store        *history.Store
	path         string
	networkIssue error
	once         bool

	title                               string
	deadline                            time.Time
	count, available, active, completed int
	revision                            uint64
}

func NewShare(server *share.Server, store *history.Store, path string, networkIssue error, qr, once bool) tea.Model {
	m := &shareModel{
		screen: screen{width: 80, height: 24}, server: server, store: store,
		path: path, networkIssue: networkIssue, once: once,
	}
	catalog := store.Catalog()
	first := catalog.Files[0].File
	m.title = "文件链接  ·  " + first.Name
	if len(catalog.Groups) > 0 {
		m.title = "分组链接  ·  " + catalog.Groups[0].Name
	}
	m.deadline = first.ExpiresAt()
	m.refresh(true)
	m.showQR = qr && len(m.links) > 0
	return m
}

func (m *shareModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tickMsg:
		m.refresh(false)
		if m.once && m.completed == m.count && m.active == 0 {
			return m, tea.Quit
		}
		return m, m.Init()
	case tea.WindowSizeMsg:
		m.width, m.height = max(1, msg.Width), max(1, msg.Height)
		m.refresh(true)
	case tea.KeyPressMsg:
		return m, m.navigate(msg.String(), m.server, m.path, m.layoutHeader)
	}
	return m, nil
}

func (m *shareModel) View() tea.View {
	return m.screen.view("共享文件", "")
}

func (m *shareModel) refresh(resized bool) {
	live := m.server.Snapshot()
	active, available := 0, 0
	for _, file := range live {
		active += len(file.Active)
		if file.Published() {
			available++
		}
	}
	// Skip text layout and history reads for idle folders. Snapshot also
	// retires expired links, which advances the store revision.
	revision := m.store.Revision()
	if !resized && m.revision == revision && m.available == available && m.active == 0 && active == 0 {
		return
	}
	m.revision, m.active, m.available = revision, active, available
	if links := m.server.Links(m.path); (len(links) == 0) != (len(m.links) == 0) {
		m.setLinks(links)
	}
	files := downloadview.FilesByPath(m.store.Catalog(), live)
	m.count, m.completed = len(files), 0
	r := rows{width: m.width}
	for i, file := range files {
		if file.Completed > 0 {
			m.completed++
		}
		name := file.Name
		if (i > 0 && files[i-1].Name == name) || (i+1 < len(files) && files[i+1].Name == name) {
			name = file.Path
		}
		addShareFile(&r, file, name)
		if file.HasRequests || len(file.Active) > 0 {
			for _, row := range downloadview.Connections(file, m.store.Downloads(file.Path)) {
				addConnection(&r, row.Details())
			}
		}
	}
	m.files = r.lines
	m.layoutHeader()
}

func (m *shareModel) layoutHeader() {
	r := rows{width: m.width}
	r.add("HakoLink  ·  共享文件", accent)
	if m.networkIssue != nil {
		r.add("网络提示  "+m.networkIssue.Error(), warning)
	}
	r.add(m.title, heading)
	if len(m.links) == 0 {
		r.add("当前链接不可用", warning)
	} else {
		if !m.deadline.IsZero() {
			r.add(transferfmt.LocalDateTime(m.deadline)+" 到期", nil)
		}
		m.addLinks(&r)
	}
	if m.notice != "" {
		r.add(m.notice, nil)
	}
	r.add("", nil)
	r.add(fmt.Sprintf("可下载 %d/%d   活动连接 %d", m.available, m.count, m.active), heading)
	if m.once {
		r.add(fmt.Sprintf("已完整发送 %d/%d  ·  全部发送完成后自动退出", m.completed, m.count), nil)
	}
	m.header = r.lines
	m.clampOffset()
}

func addShareFile(r *rows, file share.Share, name string) {
	text := name + "  " + transferfmt.ByteSize(uint64(file.Size))
	if limit := file.Limits.MaxRequests; limit > 0 {
		text += fmt.Sprintf("  剩余 %d/%d", limit-file.UsedRequests, limit)
	}
	var style ansi.Style
	if !file.Enabled() {
		text += "  已关闭"
	} else if !file.Published() {
		text += "  源文件暂不可用"
		style = warning
	}
	r.add(text, style)
}

func addConnection(r *rows, d downloadview.Details) {
	var style ansi.Style
	switch d.Result {
	case "":
		style = accent
	case history.Completed:
		style = saved
	default:
		style = failed
	}
	r.add("  "+d.Label+"  "+d.IP+"  "+d.TimeRange(), style)
	if d.Offset < 0 {
		r.add("  响应已发送 "+transferfmt.ByteSize(d.Covered), nil)
	} else {
		r.add("  "+progressBar(d.Covered, d.Size, d.Result == ""), nil)
	}
}
