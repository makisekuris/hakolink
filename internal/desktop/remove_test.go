package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestRemoveArchivedShareConfirmation(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	name := strings.Repeat("归档资料", 12) + ".pdf"
	root := t.TempDir()
	file := history.File{Name: name, Path: filepath.Join(root, "a", strings.Repeat("项目目录/", 60), name)}
	other := history.File{Name: name, Path: filepath.Join(root, "b", name)}
	for _, f := range []history.File{file, other} {
		if err := store.RecordShare(f, history.Link{}); err != nil {
			t.Fatal(err)
		}
		done := history.Attempt{Status: history.Completed}
		id, err := store.Begin(f, done)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Finish(id, f, done); err != nil {
			t.Fatal(err)
		}
	}
	a := &application{history: store}
	v := ui.NewTester(a.view, 550, 420)
	open := func() {
		t.Helper()
		if err := v.Click("从列表删除 " + name); err != nil {
			t.Fatal(err)
		}
		dialog, ok := v.AccessByRole(ui.RoleAlertDialog, "从列表删除文件？")
		_, hasName := v.Access(name)
		_, hasPath := v.Access(file.Path)
		if !ok || !hasName || !hasPath || !strings.Contains(dialog.Description, "下载记录") ||
			!strings.Contains(dialog.Description, "分享链接") || !strings.Contains(dialog.Description, "原文件会保留") ||
			!v.Focused("取消") {
			t.Fatalf("removal does not identify its target and consequences or safely focus Cancel: %+v", dialog)
		}
		for _, label := range []string{"取消", "确认删除"} {
			b, ok := v.AccessByRole(ui.RoleButton, label)
			if !ok || !b.Focusable || b.Offscreen || b.Bounds.W <= 0 || b.Bounds.H <= 0 ||
				b.Bounds.X < 0 || b.Bounds.X+b.Bounds.W > 550 || b.Bounds.Y < 0 || b.Bounds.Y+b.Bounds.H > 420 {
				t.Fatalf("minimum-size dialog clips %q: %+v", label, b)
			}
		}
		if _, ok := v.AccessByRole(ui.RoleButton, "设置"); ok {
			t.Fatal("removal left the background window accessible")
		}
	}
	for _, key := range []ui.Key{ui.KeyEscape, ui.KeyEnter} {
		open()
		v.Key(0, key)
		if v.HasText("从列表删除文件？") || len(store.Files()) != 2 || len(store.Downloads(file.Path)) != 1 {
			t.Fatalf("cancellation with %v changed archived files or downloads", key)
		}
	}
	open()
	v.Key(0, ui.KeyTab)
	if !v.Focused("确认删除") {
		t.Fatal("Tab did not reach the confirmation button")
	}
	v.Key(0, ui.KeyEnter)
	rows := store.Files()
	remaining, ok := v.AccessByRole(ui.RoleButton, "从列表删除 "+name)
	if v.HasText("从列表删除文件？") || len(rows) != 1 || rows[0].File.Path != other.Path ||
		len(store.Downloads(file.Path)) != 0 || len(store.Downloads(other.Path)) != 1 || !ok || !strings.HasSuffix(remaining.Description, "\n"+other.Path) {
		t.Fatalf("removing one archived path affected the wrong row: %v, %+v", rows, remaining)
	}
}

func TestRemoveSharedFileRetriesFailedSave(t *testing.T) {
	dir := t.TempDir()
	historyPath := filepath.Join(dir, "history.json")
	store, err := history.Open(historyPath)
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
	name := strings.Repeat("long-name-", 12) + ".txt"
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte("original"), 0600); err != nil {
		t.Fatal(err)
	}
	file, err := server.Share(path)
	if err != nil {
		t.Fatal(err)
	}
	a := &application{history: store, server: server}
	v := ui.NewTester(a.view, 550, 420)
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	remove := "从列表删除 " + name
	for _, label := range []string{"分享 / 复制 " + name + " 的链接", "共享 " + name, "查看 " + name + " 的详情", remove} {
		b, ok := v.Access(label)
		visual, found := v.Find(label)
		if !ok || !found || b.Offscreen || b.Disabled || b.Bounds.W+1 < visual.W || b.Bounds.H+1 < visual.H {
			t.Fatalf("minimum-size shared row clips %q: %v, %+v", label, visual, b)
		}
	}
	click(remove)
	if v.DragFiles(35, 320) {
		t.Fatal("removal dialog accepted a file drag")
	}
	click("取消")
	if len(server.Links(file.LinkPath)) != 1 {
		t.Fatal("cancelling removal revoked the active link")
	}

	// An existing directory at the history file's path prevents the atomic rename.
	if err := os.Rename(historyPath, filepath.Join(dir, "previous.json")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(historyPath, 0700); err != nil {
		t.Fatal(err)
	}
	click(remove)
	click("确认删除")
	alert, ok := v.AccessByRole(ui.RoleAlert, "")
	if !ok || alert.Offscreen || !strings.Contains(alert.Name, "删除失败") || len(server.Links(file.LinkPath)) != 1 ||
		len(store.Files()) != 1 || !v.HasText("从列表删除文件？") {
		t.Fatalf("failed removal lost the file, link or retry action: %+v", alert)
	}
	if err := os.Remove(historyPath); err != nil {
		t.Fatal(err)
	}
	click("确认删除")
	if v.HasText("从列表删除文件？") || len(server.Links(file.LinkPath)) != 0 || len(store.Files()) != 0 || !v.HasText("将文件或文件夹拖到这里") {
		t.Fatalf("retry did not remove the shared row and link: %v", v.Texts())
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "original" {
		t.Fatalf("removing the share changed its source file: %q, %v", data, err)
	}

	if _, err := server.Share(path); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	click("共享 " + name)
	click(remove)
	click("确认删除")
	if v.HasText("从列表删除文件？") || len(store.Files()) != 0 || !v.HasText("将文件或文件夹拖到这里") {
		t.Fatalf("revoked row remained in the list: %v", v.Texts())
	}
}
