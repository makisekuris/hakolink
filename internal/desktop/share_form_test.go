package desktop

import (
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestShareFormConfirmsFilesOneAtATime(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first.txt")
	second := filepath.Join(root, "second.txt")
	for _, path := range []string{first, second} {
		if err := os.WriteFile(path, []byte("data"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	server, err := share.Start(nil, 0, store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	a := &application{server: server, history: store}
	a.sharePaths([]string{first, first, second})
	v := ui.NewTester(a.view, 550, 420)
	if len(server.Snapshot()) != 0 {
		t.Fatal("selecting files published before confirmation")
	}
	if err := v.Click("跳过当前"); err != nil {
		t.Fatal(err)
	}
	if !v.HasText("第 2 / 2 个文件") || len(server.Snapshot()) != 0 {
		t.Fatalf("skip did not advance the unconfirmed queue: %v", v.Texts())
	}
	for _, field := range []struct{ name, value string }{{"有效期（小时）", "36"}, {"下载次数", "5"}} {
		if err := v.Click(field.name); err != nil {
			t.Fatal(err)
		}
		v.Key(ui.Cmd, ui.KeyA)
		v.Type(field.value)
	}
	if err := v.Click("确认共享"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		v.Frame()
		if !a.shareForm.open && !a.picking {
			break
		}
		time.Sleep(time.Millisecond)
	}
	rows := server.Snapshot()
	limits := history.ShareLimits{LifetimeHours: 36, MaxRequests: 5}
	if a.shareForm.open || a.picking || len(rows) != 1 || rows[0].Path != second || rows[0].Limits != limits {
		t.Fatalf("confirmation did not publish only the confirmed file: form=%+v rows=%+v", a.shareForm, server.Snapshot())
	}
	url := server.Links(rows[0].LinkPath)[0].URL
	download := func() {
		t.Helper()
		resp, err := http.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, err := io.ReadAll(resp.Body)
		if err != nil || resp.StatusCode != http.StatusOK || string(data) != "data" {
			t.Fatalf("download = %d %q, %v", resp.StatusCode, data, err)
		}
	}
	for range 4 {
		download()
	}
	v.Frame()
	if !v.HasText("剩余1/5") {
		t.Fatalf("remaining downloads after four requests: %v", v.Texts())
	}
	a.sharePaths([]string{second, first})
	v.Frame()
	if !v.HasText("1 天 12 小时 =") || a.shareForm.maxRequests != "5" {
		t.Fatalf("reselecting the file lost its settings: %v", v.Texts())
	}
	if err := v.Click("确认共享"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for a.shareForm.index == 0 && time.Now().Before(deadline) {
		v.Frame()
		time.Sleep(time.Millisecond)
	}
	if !a.shareForm.open || a.shareForm.index != 1 ||
		a.shareForm.lifetimeHours != "" || a.shareForm.maxRequests != "" || len(server.Snapshot()) != 1 {
		t.Fatalf("next file inherited the first file's limits or started early: %+v", a.shareForm)
	}
	v.Key(0, ui.KeyEscape)
	v.Frame()
	if a.picking || a.shareForm.open || len(server.Snapshot()) != 1 {
		t.Fatalf("Escape failed to discard remaining files: %+v", a.shareForm)
	}
	download()
	deadline = time.Now().Add(2 * time.Second)
	for len(server.Snapshot()) > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	v.Frame()
	if !v.HasText("剩余0/5") || !v.HasText("未共享") {
		t.Fatalf("exhausted share: %v", v.Texts())
	}
	if err := v.Click("共享 second.txt"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for a.picking && time.Now().Before(deadline) {
		v.Frame()
		time.Sleep(time.Millisecond)
	}
	if !v.HasText("剩余5/5") || !v.HasText("共享中") {
		t.Fatalf("new link did not reset the allowance: %v", v.Texts())
	}
}

func TestShareFormCancelDoesNotPublish(t *testing.T) {
	a := &application{
		server:  &share.Server{},
		picking: true,
		shareForm: shareForm{
			open:  true,
			files: []string{filepath.Join(t.TempDir(), "cancel.txt")},
			saved: map[string]history.ShareLimits{},
		},
	}
	v := ui.NewTester(a.view, 550, 420)
	if err := v.Click("取消添加"); err != nil {
		t.Fatal(err)
	}
	if a.shareForm.open || a.picking {
		t.Fatalf("cancel left the selection gate open: %+v", a.shareForm)
	}
}

func TestShareFormFieldsAlignWithFooter(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		files         []string
	}{
		{"single", defaultWindowWidth, defaultWindowHeight, []string{"example.txt"}},
		{"batch", 550, 420, []string{strings.Repeat("设计稿", 18) + ".pdf", "next.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &application{server: &share.Server{}, shareForm: shareForm{
				open: true, files: tc.files, lifetimeHours: "36", maxRequests: "1",
			}}
			v := ui.NewTester(a.view, tc.width, tc.height)
			cancel, hasCancel := v.AccessByRole(ui.RoleButton, "取消添加")
			confirm, hasConfirm := v.AccessByRole(ui.RoleButton, "确认共享")
			if !hasCancel || !hasConfirm || confirm.Disabled || cancel.Offscreen || confirm.Offscreen {
				t.Fatalf("expected visible actions for a valid download limit: cancel %+v, confirm %+v", cancel, confirm)
			}
			gap := confirm.Bounds.X - (cancel.Bounds.X + cancel.Bounds.W)
			if math.Abs(float64(gap-8)) > .5 || cancel.Bounds.Y != confirm.Bounds.Y {
				t.Errorf("cancel should sit beside confirm on the right: cancel %v, confirm %v", cancel.Bounds, confirm.Bounds)
			}
			heading, ok := v.AccessByRole(ui.RoleHeading, "配置共享链接")
			if !ok {
				t.Fatal("missing share dialog heading")
			}
			confirmRight := confirm.Bounds.X + confirm.Bounds.W
			for _, title := range []string{"有效期（小时）", "下载次数"} {
				label, hasLabel := v.Find(title)
				field, hasField := v.AccessByRole(ui.RoleTextField, title)
				fieldRight := field.Bounds.X + field.Bounds.W
				if !hasLabel || !hasField || field.Offscreen || label.X != heading.Bounds.X ||
					math.Abs(float64(fieldRight-confirmRight)) > .5 {
					t.Errorf("%s: label %v and field %v should align with %v and %v", title, label, field.Bounds, heading.Bounds, confirm.Bounds)
				}
			}
			if v.HasText("阅后即焚") || v.HasText("1 次时，完整下载后关闭") {
				t.Errorf("unexpected shortcut or hint in share form: %v", v.Texts())
			}
		})
	}
}

func TestShareFormValidationAndLifetimePreview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "limits.txt")
	a := &application{
		server:    &share.Server{},
		picking:   true,
		shareForm: shareForm{open: true, files: []string{path}, saved: map[string]history.ShareLimits{}},
	}
	v := ui.NewTester(a.view, 550, 420)
	if err := v.Click("有效期（小时）"); err != nil {
		t.Fatal(err)
	}
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("25")
	if !v.HasText("1 天 1 小时 =") {
		t.Fatalf("missing whole-day lifetime preview: %v", v.Texts())
	}
	v.Key(ui.Cmd, ui.KeyA)
	v.Type("9223372036854775807")
	field, ok := v.AccessByRole(ui.RoleTextField, "有效期（小时）")
	confirm, hasConfirm := v.AccessByRole(ui.RoleButton, "确认共享")
	if !ok || !hasConfirm || !field.Invalid || !confirm.Disabled || !v.HasText("有效期超出可用的小时范围") {
		t.Fatalf("out-of-range lifetime was accepted: field=%+v confirm=%+v text=%v", field, confirm, v.Texts())
	}
}
