// Package settings owns the preferences and the desktop settings dialog.
package settings

import (
	"maps"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"

	"hakolink/internal/desktop/locales"
	"hakolink/internal/networkview"
	"hakolink/internal/share"
)

const preferencesKey = "transfers"

type transferPreferences struct {
	Port       uint16                 `json:"preferredPort"`
	Directory  string                 `json:"receiveDirectory,omitempty"`
	Visibility networkview.Visibility `json:"networkVisibility,omitempty"`
}

// Panel keeps edits separate from the settings used by active transfers.
type Panel struct {
	Open, Choosing       bool
	Port                 uint16
	Directory, Downloads string
	Visibility           networkview.Visibility
	Appearance           mygo.ThemeSource
	PickDirectory        func(initial string, done func(string, error))

	form          form
	appearanceErr error
}

type form struct {
	port, directory string
	visibility      networkview.Visibility
	picker          addressPicker
	issue           func() string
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
	p.Visibility = prefs.Visibility
}

func (p *Panel) Show() {
	p.form = form{
		port: strconv.Itoa(int(p.Port)), directory: p.Directory,
		visibility: make(networkview.Visibility, len(p.Visibility)),
	}
	maps.Copy(p.form.visibility, p.Visibility)
	p.Open = true
}

func (p *Panel) changed() bool {
	return p.form.port != strconv.Itoa(int(p.Port)) || p.form.directory != p.Directory ||
		!maps.Equal(p.form.visibility, p.Visibility)
}

func (p *Panel) save() bool {
	port, err := strconv.ParseUint(strings.TrimSpace(p.form.port), 10, 16)
	if err != nil || port == 0 {
		p.form.issue = locales.SettingsInvalidPort
		return false
	}
	p.form.port = strconv.Itoa(int(port))
	if p.changed() {
		prefs := transferPreferences{Port: uint16(port), Visibility: maps.Clone(p.form.visibility)}
		if p.form.directory != p.Downloads {
			prefs.Directory = p.form.directory
		}
		if err := preferences.Set(preferencesKey, prefs); err != nil {
			p.form.issue = func() string { return locales.SettingsSaveFailed(locales.Error(err)) }
			return false
		}
		p.Port, p.Directory, p.Visibility = prefs.Port, p.form.directory, prefs.Visibility
	}
	p.form.issue = nil
	return true
}
