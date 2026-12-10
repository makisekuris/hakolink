package tui

import (
	"strconv"
	"strings"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"lanshare/internal/share"
)

type linkForm struct {
	lifetime, maxMiB string
	editLimit        bool
	replace          bool // Typing replaces the previous value when a field receives focus.
	issue            string
}

func (m *model) startForm() {
	lifetime := m.settings.lifetime.String()
	if m.settings.lifetime == 0 {
		lifetime = "never"
	}
	maxMiB := AutoMaxMiB
	if m.settings.maxBytes != 0 {
		maxMiB = strconv.FormatInt(m.settings.maxBytes>>20, 10)
	}
	m.form = &linkForm{lifetime: lifetime, maxMiB: maxMiB, replace: true}
	space, err := share.ReceiveDirectorySpace(m.directory)
	m.space = space
	if err != nil {
		m.form.issue = err.Error()
	}
	m.notice, m.offset = "", 0
	m.layoutHeader()
	m.revealSelection()
}

func (f *linkForm) field() *string {
	if f.editLimit {
		return &f.maxMiB
	}
	return &f.lifetime
}

func (f *linkForm) insert(text string) {
	field := f.field()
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
	case "tab", "shift+tab":
		f.editLimit, f.replace = !f.editLimit, true
	case "backspace":
		field := f.field()
		_, n := utf8.DecodeLastRuneInString(*field)
		*field = (*field)[:len(*field)-n]
		f.replace, f.issue = false, ""
	case "ctrl+u":
		*f.field() = ""
		f.replace, f.issue = false, ""
	case "enter":
		settings, err := ParseLinkSettings(f.lifetime, f.maxMiB)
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
	var lifeStyle, limitStyle ansi.Style
	lifeMark, limitMark := "  ", "  "
	if f.editLimit {
		limitStyle, limitMark = accent, "› "
	} else {
		lifeStyle, lifeMark = accent, "› "
		m.selectedLine = len(r.lines)
	}
	r.add(lifeMark+"有效期（如 30m 或 never）  "+f.lifetime, lifeStyle)
	if f.editLimit {
		m.selectedLine = len(r.lines)
	}
	r.add(limitMark+"单文件上限（MiB 或 auto）  "+f.maxMiB, limitStyle)
	if strings.TrimSpace(f.lifetime) == "never" {
		r.add(share.ReceiveNoExpiryNotice, warning)
	}
	if size, err := parseMaxMiB(f.maxMiB); err == nil && m.space.Total > 0 {
		limit, err := fileLimit(size, m.space)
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
