// Package settings owns the preferences and the desktop settings dialog.
package settings

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"

	"hakolink/internal/share"
)

const preferencesKey = "transfers"

type transferPreferences struct {
	Port      uint16 `json:"preferredPort"`
	Directory string `json:"receiveDirectory,omitempty"`
}

// Panel keeps edits separate from the settings used by active transfers.
type Panel struct {
	Open, Choosing       bool
	Port                 uint16
	Directory, Downloads string
	Appearance           mygo.ThemeSource
	PickDirectory        func(initial string, done func(string, error))

	form          form
	appearanceErr error
}

type form struct {
	port, directory string
	issue           string
}

func (p *Panel) LoadPreferences() {
	p.Port = share.DefaultPort
	var prefs transferPreferences
	if !preferences.Get(preferencesKey, &prefs) {
		return
	}
	if prefs.Port != 0 {
		p.Port = prefs.Port
	}
	if filepath.IsAbs(prefs.Directory) {
		p.Directory = prefs.Directory
	}
}

func (p *Panel) Show() {
	p.form = form{port: strconv.Itoa(int(p.Port)), directory: p.Directory}
	p.Open = true
}

func (p *Panel) save() bool {
	port, err := strconv.ParseUint(strings.TrimSpace(p.form.port), 10, 16)
	if err != nil || port == 0 {
		p.form.issue = "首选端口必须是 1 到 65535 之间的整数。"
		return false
	}
	if p.Port != uint16(port) || p.Directory != p.form.directory {
		prefs := transferPreferences{Port: uint16(port)}
		if p.form.directory != p.Downloads {
			prefs.Directory = p.form.directory
		}
		if err := preferences.Set(preferencesKey, prefs); err != nil {
			p.form.issue = "无法保存设置：" + err.Error()
			return false
		}
		p.Port, p.Directory = prefs.Port, p.form.directory
	}
	p.form.port = strconv.Itoa(int(p.Port))
	p.form.issue = ""
	return true
}
