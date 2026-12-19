package desktop

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/transferfmt"
)

func TestArchivedFileDrawer(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	started := time.Date(2026, 12, 7, 12, 15, 0, 0, time.Local)
	meta := history.File{
		Path: "/" + strings.Repeat("项目资料/", 14) + "归档.pdf", Name: "归档.pdf",
		Size: 4096, ModifiedAt: started.Add(-time.Hour), SharedAt: started,
	}
	if err := store.RecordShare(meta, history.Link{}); err != nil {
		t.Fatal(err)
	}
	record := func(minute int, offset int64, sent uint64, status history.Status) {
		t.Helper()
		start := started.Add(time.Duration(minute) * time.Minute)
		attempt := history.Attempt{
			IP: "192.168.1.8", UserAgent: "阅读器", StartedAt: start, EndedAt: start.Add(time.Second),
			BytesSent: sent, TotalBytes: uint64(meta.Size - offset), Offset: offset, Status: status,
		}
		id, err := store.Begin(meta, attempt)
		if err != nil {
			t.Fatal(err)
		}
		if err := store.Finish(id, meta, attempt); err != nil {
			t.Fatal(err)
		}
	}
	record(1, 0, 4096, history.Completed)
	record(2, 0, 1536, history.Interrupted)
	record(3, 1024, 1024, history.Stopped)
	app := &application{history: store}
	view := ui.NewTester(app.view, 550, 420)
	click := func(name string) {
		t.Helper()
		if err := view.Click(name); err != nil {
			t.Fatal(err)
		}
		view.Advance(time.Second)
	}
	toggle, ok := view.AccessByRole(ui.RoleSwitch, "共享 "+meta.Name)
	_, hasCopyLink := view.AccessByRole(ui.RoleButton, "分享 / 复制 "+meta.Name+" 的链接")
	if !ok || !toggle.Disabled || toggle.Checked || !view.HasText("未共享") || hasCopyLink {
		t.Fatalf("offline file row: %v", view.Texts())
	}
	texts := view.Texts()
	if !view.HasText("已请求") || slices.Contains(texts, "服务已停止") || slices.Contains(texts, "已中断") ||
		view.HasText("1.0 KiB / 3.0 KiB") || view.HasText("1.5 KiB / 4.0 KiB") || view.HasText("4.0 KiB / 4.0 KiB") {
		t.Fatalf("request history expanded the shared row: %v", texts)
	}
	click("查看 归档.pdf 的详情")
	view.Advance(2 * time.Second)
	if view.FramePending() {
		t.Fatal("settled drawer is still requesting frames")
	}
	tab, ok := view.AccessByRole(ui.RoleTab, "连接记录")
	if !ok || !tab.Selected || !view.HasText("已传 2.0 KiB / 文件 4.0 KiB") {
		t.Fatalf("missing saved history: %v", view.Texts())
	}
	if _, ok := view.AccessByRole(ui.RoleButton, "设置"); ok {
		t.Fatal("controls behind the drawer remained accessible")
	}
	texts = view.Texts()
	if stopped, full := slices.Index(texts, "服务已停止"), slices.Index(texts, "已发送完整文件"); stopped < 0 || full <= stopped {
		t.Fatalf("downloads are not newest first: %v", texts)
	}
	drawerList := slices.Index(texts, "下载连接记录")
	if drawerList < 0 || slices.Contains(texts[drawerList:], "请求明细（2）") ||
		slices.Contains(texts[drawerList:], "1.0 KiB / 3.0 KiB") {
		t.Fatalf("individual requests are still in the drawer: %v", texts)
	}
	title, ok := view.AccessByRole(ui.RoleButton, "复制文件名 "+meta.Name)
	if !ok || !title.Focusable {
		t.Fatalf("missing title action: %+v", title)
	}
	view.ClickAt(title.Bounds.X+title.Bounds.W/2, title.Bounds.Y+title.Bounds.H/2)
	if got := view.Clipboard(); got != meta.Name || !view.HasText("文件名已复制") {
		t.Fatalf("copy drawer title: clipboard %q, texts %v", got, view.Texts())
	}
	click("详细信息")
	if !view.HasText(meta.Path) || !view.HasText("系统未提供创建时间") || !view.HasText(transferfmt.LocalDateTime(meta.ModifiedAt)) || !view.HasText(transferfmt.LocalDateTime(meta.SharedAt)) {
		t.Fatalf("missing file metadata: %v", view.Texts())
	}
	for _, field := range []struct{ action, value string }{{"复制文件名", meta.Name}, {"复制路径", meta.Path}} {
		button, ok := view.AccessByRole(ui.RoleButton, field.action)
		if !ok || !button.Focusable || button.Description != field.value {
			t.Fatalf("copy action %s: %+v", field.action, button)
		}
		view.Move(button.Bounds.X+2, button.Bounds.Y+button.Bounds.H/2)
		if view.Cursor() != ui.CursorPointer {
			t.Errorf("hovering %s has cursor %v", field.action, view.Cursor())
		}
	}
	click("复制文件名")
	if got := view.Clipboard(); got != meta.Name || !view.HasText("文件名已复制") {
		t.Fatalf("copy filename: clipboard %q, texts %v", got, view.Texts())
	}
	view.Key(0, ui.KeyTab)
	if !view.Focused("复制路径") {
		t.Fatal("Tab did not move from filename to path")
	}
	view.Key(0, ui.KeySpace)
	if got := view.Clipboard(); got != meta.Path || !view.HasText("路径已复制") {
		t.Fatalf("copy path with Space: clipboard %q, texts %v", got, view.Texts())
	}
	view.FailClipboard(errors.New("剪贴板不可用"))
	click("复制文件名")
	if _, ok := view.AccessByRole(ui.RoleDialog, "无法复制文件名"); !ok || !view.HasText("剪贴板不可用") || view.Clipboard() != meta.Path {
		t.Fatalf("clipboard failure: %v", view.Texts())
	}
	click("好")
	if app.problem.open || !view.Focused("复制文件名") {
		t.Fatal("closing the problem dialog did not return focus to the copy button")
	}
	// The OK button can leave the pointer over the path's copy tooltip trigger.
	// Move to the scrim so Escape targets the drawer.
	view.Move(1, 1)
	view.Key(0, ui.KeyEscape)
	view.Advance(time.Second)
	if _, ok := view.AccessByRole(ui.RoleButton, "设置"); !ok {
		t.Fatal("Escape did not dismiss the drawer")
	}
	click("查看 归档.pdf 的详情")
	view.SetPreferences(ui.Preferences{ReduceMotion: true})
	click("关闭文件详情")
	if _, ok := view.AccessByRole(ui.RoleButton, "设置"); !ok {
		t.Fatal("the Close button did not dismiss the drawer and restore the window")
	}
}
