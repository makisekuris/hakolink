package locales

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/i18n"
)

// MyGo allows missing translations and falls back to the source language.
// Reject incomplete catalogs here so a release doesn't mix languages.
func TestCatalogsComplete(t *testing.T) {
	data, err := files.ReadFile(Catalog.Source() + ".json")
	if err != nil {
		t.Fatal(err)
	}
	var source map[string]json.RawMessage
	if err := json.Unmarshal(data, &source); err != nil {
		t.Fatal(err)
	}
	for key := range source {
		if strings.HasPrefix(key, "@") {
			continue
		}
		original, _, ok := Catalog.Message(Catalog.Source(), key)
		if !ok {
			t.Fatalf("missing source message %s", key)
		}
		for _, tag := range Catalog.Languages() {
			msg, lang, ok := Catalog.Message(tag, key)
			if !ok || lang != tag || strings.TrimSpace(msg.String()) == "" {
				t.Errorf("%s has no translation for %s", tag, key)
				continue
			}
			args := msg.Args()
			for _, expected := range original.Args() {
				if !slices.ContainsFunc(args, func(a i18n.Arg) bool { return a.Name == expected.Name }) {
					t.Errorf("%s %s omits {%s}", tag, key, expected.Name)
				}
			}
		}
	}
}

func TestTransferDescriptions(t *testing.T) {
	for _, tc := range []struct{ tag, one, many string }{
		{"en", "1 file available", "2 files available"},
		{"zh-Hans", "1 个文件可下载", "2 个文件可下载"},
		{"ja", "ダウンロード可能 1 件", "ダウンロード可能 2 件"},
	} {
		m := In(tc.tag)
		if m.TabsAvailable(1) != tc.one || m.TabsAvailable(2) != tc.many {
			t.Errorf("%s: %q, %q", tc.tag, m.TabsAvailable(1), m.TabsAvailable(2))
		}
	}
	if got := In("en").HeaderPort("7355"); got != "Port 7355" {
		t.Errorf("unexpected port formatting: %q", got)
	}
	if got := LocalDateTime(time.Time{}); got != CommonNoRecord() {
		t.Errorf("zero time: %q", got)
	}
}

func TestRegionalTagsAndFallback(t *testing.T) {
	for _, tc := range []struct{ tag, title string }{
		{"zh-CN", "设置"}, {"ja-JP", "設定"}, {"en-GB", "Settings"}, {"fr-FR", "Settings"},
	} {
		if got := In(tc.tag).SettingsTitle(); got != tc.title {
			t.Errorf("settings title for %s = %q, want %q", tc.tag, got, tc.title)
		}
	}
}
