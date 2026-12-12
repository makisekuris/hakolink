package sharing

import (
	"errors"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func formTester(v View, width, height int) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		files := v.Files(c, true)
		v.List(c, files, true)
		v.Dialogs(c, files)
	}, width, height)
}

func TestStoppedPublicationCannotChangeNextSelection(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		v := View{Panel: &Panel{form: shareForm{open: true, files: []string{"old.txt"}}}}
		finish := make(chan struct{})
		v.publishShare(func() {}, func() (share.Share, error) {
			<-finish
			return share.Share{}, errors.New("old service stopped")
		})
		v.ServerStopped()
		if v.busy() {
			t.Fatal("the stopped service kept the selection busy")
		}
		v.form = shareForm{open: true, files: []string{"new.txt"}}
		close(finish)
		synctest.Wait()
		v.finishPublication()
		if !v.form.open || v.form.issue != "" || v.form.files[v.form.index] != "new.txt" {
			t.Fatalf("a result from the old service changed the selection: %+v", v.form)
		}
	})
}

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
	p := &Panel{}
	v := View{
		Panel: p, Server: func() *share.Server { return server }, History: store,
		Report: func(title, detail string) { t.Fatalf("%s: %s", title, detail) },
	}
	v.sharePaths([]string{first, first, second})
	tester := formTester(v, 550, 420)
	if len(server.Snapshot()) != 0 {
		t.Fatal("selecting files published before confirmation")
	}
	if err := tester.Click("跳过当前"); err != nil {
		t.Fatal(err)
	}
	if !tester.HasText("第 2 / 2 个文件") || len(server.Snapshot()) != 0 {
		t.Fatalf("skip did not advance the unconfirmed queue: %v", tester.Texts())
	}
	for _, field := range []struct{ name, value string }{{"有效期（小时）", "36"}, {"下载次数", "5"}} {
		if err := tester.Click(field.name); err != nil {
			t.Fatal(err)
		}
		tester.Key(ui.Cmd, ui.KeyA)
		tester.Type(field.value)
	}
	if err := tester.Click("确认共享"); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		tester.Frame()
		if !p.busy() {
			break
		}
		time.Sleep(time.Millisecond)
	}
	rows := server.Snapshot()
	limits := history.ShareLimits{LifetimeHours: 36, MaxRequests: 5}
	if p.busy() || len(rows) != 1 || rows[0].Path != second || rows[0].Limits != limits {
		t.Fatalf("confirmation did not publish only the confirmed file: form=%+v rows=%+v", p.form, server.Snapshot())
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
	tester.Frame()
	if !tester.HasText("剩余1/5") {
		t.Fatalf("remaining downloads after four requests: %v", tester.Texts())
	}
	v.sharePaths([]string{second, first})
	tester.Frame()
	if !tester.HasText("1 天 12 小时 =") || p.form.maxRequests != "5" {
		t.Fatalf("reselecting the file lost its settings: %v", tester.Texts())
	}
	if err := tester.Click("确认共享"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for p.form.index == 0 && time.Now().Before(deadline) {
		tester.Frame()
		time.Sleep(time.Millisecond)
	}
	if !p.form.open || p.form.index != 1 || p.form.lifetimeHours != "" || p.form.maxRequests != "" || len(server.Snapshot()) != 1 {
		t.Fatalf("next file inherited the first file's limits or started early: %+v", p.form)
	}
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if p.busy() || len(server.Snapshot()) != 1 {
		t.Fatalf("Escape failed to discard remaining files: %+v", p.form)
	}
	download()
	deadline = time.Now().Add(2 * time.Second)
	for len(server.Snapshot()) > 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	tester.Frame()
	if !tester.HasText("剩余0/5") || !tester.HasText("未共享") {
		t.Fatalf("exhausted share: %v", tester.Texts())
	}
	if err := tester.Click("共享 second.txt"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(2 * time.Second)
	for p.busy() && time.Now().Before(deadline) {
		tester.Frame()
		time.Sleep(time.Millisecond)
	}
	if !tester.HasText("剩余5/5") || !tester.HasText("共享中") {
		t.Fatalf("new link did not reset the allowance: %v", tester.Texts())
	}
}

func TestShareFormCancelDoesNotPublish(t *testing.T) {
	p := &Panel{
		form: shareForm{open: true, files: []string{filepath.Join(t.TempDir(), "cancel.txt")}, saved: map[string]history.ShareLimits{}},
	}
	server := &share.Server{}
	v := View{Panel: p, Server: func() *share.Server { return server }}
	tester := formTester(v, 550, 420)
	if err := tester.Click("取消添加"); err != nil {
		t.Fatal(err)
	}
	if p.busy() {
		t.Fatalf("cancel left the selection gate open: %+v", p.form)
	}
}

func TestShareFormFieldsAlignWithFooter(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
		files         []string
	}{
		{"single", 720, 520, []string{"example.txt"}},
		{"batch", 550, 420, []string{strings.Repeat("设计稿", 18) + ".pdf", "next.txt"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := &Panel{form: shareForm{open: true, files: tc.files, lifetimeHours: "36", maxRequests: "1"}}
			server := &share.Server{}
			v := View{Panel: p, Server: func() *share.Server { return server }}
			tester := formTester(v, tc.width, tc.height)
			cancel, hasCancel := tester.AccessByRole(ui.RoleButton, "取消添加")
			confirm, hasConfirm := tester.AccessByRole(ui.RoleButton, "确认共享")
			if !hasCancel || !hasConfirm || confirm.Disabled || cancel.Offscreen || confirm.Offscreen {
				t.Fatalf("expected visible actions for a valid download limit: cancel %+v, confirm %+v", cancel, confirm)
			}
			gap := confirm.Bounds.X - (cancel.Bounds.X + cancel.Bounds.W)
			if math.Abs(float64(gap-8)) > .5 || cancel.Bounds.Y != confirm.Bounds.Y {
				t.Errorf("cancel should sit beside confirm on the right: cancel %v, confirm %v", cancel.Bounds, confirm.Bounds)
			}
			heading, ok := tester.AccessByRole(ui.RoleHeading, "配置共享链接")
			if !ok {
				t.Fatal("missing share dialog heading")
			}
			confirmRight := confirm.Bounds.X + confirm.Bounds.W
			for _, title := range []string{"有效期（小时）", "下载次数"} {
				label, hasLabel := tester.Find(title)
				field, hasField := tester.AccessByRole(ui.RoleTextField, title)
				fieldRight := field.Bounds.X + field.Bounds.W
				if !hasLabel || !hasField || field.Offscreen || label.X != heading.Bounds.X ||
					math.Abs(float64(fieldRight-confirmRight)) > .5 {
					t.Errorf("%s: label %v and field %v should align with %v and %v", title, label, field.Bounds, heading.Bounds, confirm.Bounds)
				}
			}
			if tester.HasText("阅后即焚") || tester.HasText("1 次时，完整下载后关闭") {
				t.Errorf("unexpected shortcut or hint in share form: %v", tester.Texts())
			}
		})
	}
}

func TestShareFormValidationAndLifetimePreview(t *testing.T) {
	path := filepath.Join(t.TempDir(), "limits.txt")
	p := &Panel{form: shareForm{open: true, files: []string{path}, saved: map[string]history.ShareLimits{}}}
	server := &share.Server{}
	v := View{Panel: p, Server: func() *share.Server { return server }}
	tester := formTester(v, 550, 420)
	if err := tester.Click("有效期（小时）"); err != nil {
		t.Fatal(err)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("25")
	if !tester.HasText("1 天 1 小时 =") {
		t.Fatalf("missing whole-day lifetime preview: %v", tester.Texts())
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("9223372036854775807")
	field, ok := tester.AccessByRole(ui.RoleTextField, "有效期（小时）")
	confirm, hasConfirm := tester.AccessByRole(ui.RoleButton, "确认共享")
	if !ok || !hasConfirm || !field.Invalid || !confirm.Disabled || !tester.HasText("有效期超出可用的小时范围") {
		t.Fatalf("out-of-range lifetime was accepted: field=%+v confirm=%+v text=%v", field, confirm, tester.Texts())
	}
}
