package desktop

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"unicode"

	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/desktop/settings"
	"hakolink/internal/desktop/sharing"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

// Existing interaction tests address controls by their Simplified Chinese names.
func init() {
	i18n.SetLocaleFunc(func() string { return "zh-Hans" })
}

// A headless Tester controls text shaping separately from the application
// catalog. Exercise both without changing a developer's saved language.
func changeLanguage(t *testing.T, v *ui.Tester, tag string) {
	t.Helper()
	previous := i18n.Locale()
	t.Cleanup(func() { i18n.SetLocaleFunc(func() string { return previous }) })
	i18n.SetLocaleFunc(func() string { return tag })
	v.SetLocale(tag)
}

func TestDesktopLanguagesAtMinimumSize(t *testing.T) {
	for _, tag := range []string{"en", "zh-Hans", "ja", "en-XA"} {
		t.Run(tag, func(t *testing.T) {
			a := &application{
				server: &share.Server{}, networkIssue: errors.New("offline"),
				release: releaseStatus{update: buildinfo.Update{Version: "v0.1.0-alpha.12"}},
			}
			v := ui.NewTester(a.view, minWindowWidth, minWindowHeight)
			changeLanguage(t, v, tag)
			m := locales.In(tag)
			for _, scale := range []float32{1, 1.25} {
				v.SetPreferences(ui.Preferences{TextScale: scale})
				gear := visibleBounds(t, v, ui.RoleButton, m.SettingsTitle())
				status := visibleBounds(t, v, ui.RoleStatus, m.HeaderPort("0"))
				if status.X+status.W > gear.X || gear.X+gear.W > minWindowWidth-windowMargin+.5 {
					t.Fatalf("header at scale %.2f: port %v, settings %v", scale, status, gear)
				}
				visibleBounds(t, v, ui.RoleTab, m.TabsShare())
				visibleBounds(t, v, ui.RoleTab, m.TabsReceive())
				visibleBounds(t, v, ui.RoleButton, m.ShareAddShare())
				visibleBounds(t, v, ui.RoleButton, m.GroupNew())
			}
			if err := v.Click(m.SettingsTitle()); err != nil {
				t.Fatal(err)
			}
			visibleBounds(t, v, ui.RoleHeading, m.SettingsTitle())
			visibleBounds(t, v, ui.RoleButton, m.CommonCancel())
			if tag == "en" {
				for _, text := range v.Texts() {
					if strings.IndexFunc(text, func(r rune) bool { return unicode.Is(unicode.Han, r) }) >= 0 {
						t.Errorf("untranslated settings text %q", text)
					}
				}
			}
		})
	}
}

func TestLanguageChangeKeepsTransferAndForm(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a := &application{history: store, server: &share.Server{}, settings: settings.Panel{Directory: dir}}
	path, err := a.server.OpenReceive(share.ReceiveOptions{Directory: dir, MaxBytes: 1024})
	if err != nil {
		t.Fatal(err)
	}
	v := ui.NewTester(a.view, defaultWindowWidth, defaultWindowHeight)
	const name = "資料 100% {original}.pdf"
	if !v.DropFiles(80, 270, filepath.Join(dir, name)) {
		t.Fatal("expected share form")
	}
	if err := v.Click("有效期（小时）"); err != nil {
		t.Fatal(err)
	}
	v.Type("36")
	for _, tag := range []string{"en", "ja", "zh-Hans"} {
		changeLanguage(t, v, tag)
		m := locales.In(tag)
		visibleBounds(t, v, ui.RoleHeading, m.ShareConfigureLink())
		field, ok := v.AccessByRole(ui.RoleTextField, m.ShareLifetimeHours())
		if !ok || field.Value != "36" || !v.HasText(name) {
			t.Fatalf("%s lost filename or form value: %+v, %v", tag, field, v.Texts())
		}
	}
	if err := v.Click("取消添加"); err != nil {
		t.Fatal(err)
	}
	if err := v.Click("接收文件"); err != nil {
		t.Fatal(err)
	}
	for _, tag := range []string{"ja", "en", "zh-Hans"} {
		changeLanguage(t, v, tag)
		tab, ok := v.AccessByRole(ui.RoleTab, locales.In(tag).TabsReceive())
		sessions := a.server.ReceiveSnapshot()
		if !ok || !tab.Selected || len(sessions) != 1 || sessions[0].LinkPath != path {
			t.Fatalf("%s changed tab or live link: %+v, %v", tag, tab, sessions)
		}
	}
}

func TestLanguageChangeUpdatesSourceWarning(t *testing.T) {
	status := share.SourceStatus{Kind: share.SourceWaiting, Err: share.ErrVolumeDetached}
	v := ui.NewTester(func(c *ui.Context) {
		ui.Text(c, sharing.SourceReason(status))
	}, 600, 120)
	for _, tc := range []struct{ tag, reason string }{
		{"en", "The drive was disconnected."},
		{"ja", "ドライブが取り外されました。"},
		{"zh-Hans", "存储卷已断开。"},
	} {
		changeLanguage(t, v, tc.tag)
		if !v.HasText(tc.reason) {
			t.Fatalf("%s: waiting reason did not update: %v", tc.tag, v.Texts())
		}
	}
}
