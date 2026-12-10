package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"
)

func TestAppearanceSettingsApplyAndSaveImmediately(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() {
		if err := preferences.Delete(appearanceKey); err != nil {
			t.Error(err)
		}
		mygo.App.SetPath(mygo.PathUserData, "")
	})
	if got := loadAppearance(); got != mygo.ThemeSystem {
		t.Fatalf("appearance without a preference = %q", got)
	}
	if err := preferences.Set(appearanceKey, "unknown"); err != nil {
		t.Fatal(err)
	}
	if got := loadAppearance(); got != mygo.ThemeSystem {
		t.Fatalf("appearance with an unknown preference = %q", got)
	}

	a := &application{settingsOpen: true, appearance: loadAppearance(), form: settingsForm{port: "invalid"}}
	view := ui.NewTester(a.view, 550, 420)
	assertChoice := func(label string) ui.AccessInfo {
		t.Helper()
		choice, ok := view.AccessByRole(ui.RoleRadio, label)
		if !ok || choice.Offscreen || !choice.Focusable {
			t.Fatalf("appearance choice %q is unavailable: %+v", label, choice)
		}
		return choice
	}
	light, dark, system := assertChoice("浅色"), assertChoice("深色"), assertChoice("跟随系统")
	if !system.Checked || light.Checked || dark.Checked ||
		light.Bounds.Y != dark.Bounds.Y || dark.Bounds.Y != system.Bounds.Y ||
		light.Bounds.X+light.Bounds.W > dark.Bounds.X || dark.Bounds.X+dark.Bounds.W > system.Bounds.X {
		t.Fatalf("appearance choices must be on one row with System selected: %v, %v, %v", light, dark, system)
	}
	assertApplied := func(label string, source mygo.ThemeSource) {
		t.Helper()
		if !assertChoice(label).Checked || a.appearance != source || loadAppearance() != source {
			t.Fatalf("appearance %q did not apply and reload as %q", label, source)
		}
		data, err := os.ReadFile(filepath.Join(dir, "preferences.json"))
		if err != nil {
			t.Fatal(err)
		}
		var saved map[string]mygo.ThemeSource
		if err := json.Unmarshal(data, &saved); err != nil || saved[appearanceKey] != source {
			t.Fatalf("appearance was not saved immediately: %s, %v", data, err)
		}
	}
	for _, option := range []struct {
		label  string
		source mygo.ThemeSource
	}{
		{"浅色", mygo.ThemeLight},
		{"深色", mygo.ThemeDark},
		{"跟随系统", mygo.ThemeSystem},
	} {
		if err := view.Click(option.label); err != nil {
			t.Fatal(err)
		}
		assertApplied(option.label, option.source)
	}
	view.Key(0, ui.KeyLeft)
	assertApplied("深色", mygo.ThemeDark)
	if err := view.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if a.settingsOpen || a.appearance != mygo.ThemeDark || loadAppearance() != mygo.ThemeDark {
		t.Fatal("Cancel rolled back the saved appearance")
	}
}
