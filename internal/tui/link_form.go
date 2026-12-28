package tui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"hakolink/internal/cli"
	"hakolink/internal/share"
)

const (
	lifetimeField = iota
	maxMiBField
	keyField
)

var linkFieldLabels = [...]string{
	lifetimeField: "有效期（如 30m 或 never）",
	maxMiBField:   "单文件上限（MiB 或 auto）",
	keyField:      "接收码（4 位英文字母或数字，区分大小写，留空随机生成）",
}

type linkForm struct {
	values  [len(linkFieldLabels)]string
	focus   int
	replace bool // Typing replaces the previous value when a field receives focus.
	issue   string
}

func (m *model) startForm() {
	lifetime := m.settings.Lifetime.String()
	if m.settings.Lifetime == 0 {
		lifetime = "never"
	}
	maxMiB := cli.AutoMaxMiB
	if m.settings.MaxBytes != 0 {
		maxMiB = strconv.FormatInt(m.settings.MaxBytes>>20, 10)
	}
	m.form = &linkForm{replace: true}
	m.form.values[lifetimeField], m.form.values[maxMiBField] = lifetime, maxMiB
	space, err := share.ReceiveDirectorySpace(m.directory)
	m.space = space
	if err != nil {
		m.form.issue = err.Error()
	}
	m.notice, m.offset = "", 0
	m.layoutHeader()
	m.revealSelection()
}

func (f *linkForm) insert(text string) {
	field := &f.values[f.focus]
	if f.replace {
		*field = ""
	}
	*field += text
	f.replace, f.issue = false, ""
}

func (m *model) updateForm(key tea.KeyPressMsg) tea.Cmd {
	if m.opening {
		return nil
	}
	f := m.form
	switch key.String() {
	case "esc":
		m.form, m.offset = nil, 0
	case "tab":
		f.focus, f.replace = (f.focus+1)%len(f.values), true
	case "shift+tab":
		f.focus, f.replace = (f.focus+len(f.values)-1)%len(f.values), true
	case "backspace":
		field := &f.values[f.focus]
		_, n := utf8.DecodeLastRuneInString(*field)
		*field = (*field)[:len(*field)-n]
		f.replace, f.issue = false, ""
	case "ctrl+u":
		f.values[f.focus] = ""
		f.replace, f.issue = false, ""
	case "enter":
		settings, err := cli.ParseLinkSettings(f.values[lifetimeField], f.values[maxMiBField], f.values[keyField])
		if err != nil {
			f.issue = err.Error()
			break
		}
		m.opening, f.issue = true, ""
		m.layoutHeader()
		server, directory := m.server, m.directory
		return func() tea.Msg { return openLink(server, directory, settings) }
	case "up", "down", "pgup", "pgdown", "home", "end":
		m.scroll(key.String())
		return nil
	default:
		if key.Text != "" {
			f.insert(key.Text)
		}
	}
	m.layoutHeader()
	if m.form != nil {
		m.revealSelection()
	}
	return nil
}

func (m *model) layoutForm(r *rows) {
	f := m.form
	r.add("新接收链接", heading)
	for i, label := range linkFieldLabels {
		mark := "  "
		var style ansi.Style
		if i == f.focus {
			mark, style, m.selectedLine = "› ", accent, len(r.lines)
		}
		r.add(mark+label+"  "+f.values[i], style)
	}
	if strings.TrimSpace(f.values[lifetimeField]) == "never" {
		r.add(share.ReceiveNoExpiryNotice, warning)
	}
	if size, err := cli.ParseMaxMiB(f.values[maxMiBField]); err == nil && m.space.Total > 0 {
		limit, err := cli.FileLimit(size, m.space)
		if err == nil {
			m.addFileLimit(r, limit)
		} else if f.issue == "" {
			r.add(err.Error(), failed)
		}
	}
	if f.issue != "" {
		r.add(f.issue, failed)
	}
	if m.opening {
		r.add("正在开启接收链接…", heading)
	}
}
