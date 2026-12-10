package desktop

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/preferences"

	"lanshare/internal/share"
)

const preferencesKey = "transfers"

type transferPreferences struct {
	Port      uint16 `json:"preferredPort"`
	Directory string `json:"receiveDirectory,omitempty"`
}

type settingsForm struct {
	port, directory string
	issue           string
}

func (a *application) loadPreferences() {
	a.preferredPort = share.DefaultPort
	var prefs transferPreferences
	if !preferences.Get(preferencesKey, &prefs) {
		return
	}
	if prefs.Port != 0 {
		a.preferredPort = prefs.Port
	}
	if filepath.IsAbs(prefs.Directory) {
		a.receive.directory = prefs.Directory
	}
}

func (a *application) openSettings() {
	a.form = settingsForm{port: strconv.Itoa(int(a.preferredPort)), directory: a.receive.directory}
	a.settingsOpen = true
	a.checkRelease()
}

func (a *application) saveSettings() bool {
	port, err := strconv.ParseUint(strings.TrimSpace(a.form.port), 10, 16)
	if err != nil || port == 0 {
		a.form.issue = "首选端口必须是 1 到 65535 之间的整数。"
		return false
	}
	if a.preferredPort != uint16(port) || a.receive.directory != a.form.directory {
		prefs := transferPreferences{Port: uint16(port)}
		if a.form.directory != a.receive.downloads {
			prefs.Directory = a.form.directory
		}
		if err := preferences.Set(preferencesKey, prefs); err != nil {
			a.form.issue = "无法保存设置：" + err.Error()
			return false
		}
		a.preferredPort, a.receive.directory = prefs.Port, a.form.directory
	}
	a.form.port = strconv.Itoa(int(a.preferredPort))
	a.form.issue = ""
	return true
}
