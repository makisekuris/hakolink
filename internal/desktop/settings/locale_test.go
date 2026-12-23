package settings

import (
	"testing"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
)

// Existing interaction tests address controls by their Simplified Chinese names.
func init() {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
}

func TestLanguageMenuPreservesDraft(t *testing.T) {
	original := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return original }) })
	v := View{Panel: &Panel{Port: 7355}, Version: func(*ui.Context) {}}
	v.SetLocale = func(tag string) {
		v.ChosenLocale = tag
		if tag == "" {
			tag = original
		}
		i18n.SetLocaleFunc(func() string { return tag })
	}
	v.Show()
	v.form.port = "65536"
	if v.save() {
		t.Fatal("invalid port was accepted")
	}
	view := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		v.Dialog(c)
	}, 600, 420)
	for _, tag := range []string{"en", "ja", "zh-Hans", ""} {
		trigger, ok := view.AccessByRole(ui.RolePopUpButton, locales.SettingsLanguage())
		if !ok || trigger.Offscreen {
			t.Fatalf("language menu missing: %v", view.Texts())
		}
		b := trigger.Bounds
		view.ClickAt(b.X+b.W/2, b.Y+b.H/2)
		if tag == "" {
			view.Key(0, ui.KeyHome)
			view.Key(0, ui.KeyEnter)
		} else if err := view.Click(i18n.Autonym(tag)); err != nil {
			t.Fatalf("%v: %v", err, view.Texts())
		}
		view.Frame()
		shown := tag
		if tag == "" {
			shown = original
		}
		m := locales.In(shown)
		if v.ChosenLocale != tag || !view.HasText(m.SettingsPreferredPort()) || !view.HasText(m.SettingsInvalidPort()) {
			t.Fatalf("wanted %q but chose %q: %v", tag, v.ChosenLocale, view.Texts())
		}
		if !v.Open || v.form.port != "65536" || v.Port != 7355 {
			t.Fatalf("switching to %q saved or discarded edits", tag)
		}
	}
}
