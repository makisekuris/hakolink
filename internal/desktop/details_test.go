package desktop

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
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
	if err := store.RecordShare(meta); err != nil {
		t.Fatal(err)
	}
	record := func(minute int, offset int64, sent uint64, status history.Status) {
		t.Helper()
		start := started.Add(time.Duration(minute) * time.Minute)
		attempt := history.Attempt{
			IP: "192.168.1.8", UserAgent: "阅读器", StartedAt: start, EndedAt: start.Add(time.Second),
			BytesSent: sent, TotalBytes: uint64(meta.Size - offset), Offset: offset, Status: status,
		}
		if err := store.Finish(store.Begin(meta, attempt), meta, attempt); err != nil {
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
	toggle, ok := view.AccessByRole(ui.RoleToggleButton, "共享 "+meta.Name)
	_, hasCopyLink := view.AccessByRole(ui.RoleButton, "分享 / 复制 "+meta.Name+" 的链接")
	if !ok || !toggle.Disabled || toggle.Checked || !view.HasText("未共享") || hasCopyLink {
		t.Fatalf("offline file row: %v", view.Texts())
	}
	texts := view.Texts()
	stopped, interrupted, completed := slices.Index(texts, "服务已停止"), slices.Index(texts, "已中断"), slices.Index(texts, "已完成")
	if stopped < 0 || stopped >= interrupted || interrupted >= completed ||
		!view.HasText("1.0 KiB / 3.0 KiB") || !view.HasText("1.5 KiB / 4.0 KiB") || !view.HasText("4.0 KiB / 4.0 KiB") {
		t.Fatalf("missing inline request summaries or requests out of order: %v", texts)
	}
	if view.HasText("起始偏移 1024 字节") || view.HasText("阅读器") {
		t.Fatalf("request entries show fields beyond the summary: %v", texts)
	}
	click("查看 归档.pdf 的详情")
	view.Advance(2 * time.Second)
	if view.FramePending() {
		t.Fatal("settled drawer is still requesting frames")
	}
	tab, ok := view.AccessByRole(ui.RoleTab, "连接记录")
	if !ok || !tab.Selected || !app.drawer.open || !view.HasText("已传 2.0 KiB / 文件 4.0 KiB") {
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
	click("详细信息")
	if !view.HasText(meta.Path) || !view.HasText("系统未提供创建时间") || !view.HasText(localDateTime(meta.ModifiedAt)) || !view.HasText(localDateTime(meta.SharedAt)) {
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
	if app.problem.open || !app.drawer.open || !view.Focused("复制文件名") {
		t.Fatal("closing the problem dialog did not return focus to the copy button")
	}
	// The OK button can leave the pointer over the path's copy tooltip trigger.
	// Move to the scrim so Escape targets the drawer.
	view.Move(1, 1)
	view.Key(0, ui.KeyEscape)
	view.Advance(time.Second)
	if app.drawer.open {
		t.Fatal("Escape did not dismiss the drawer")
	}
	click("查看 归档.pdf 的详情")
	view.SetPreferences(ui.Preferences{ReduceMotion: true})
	click("关闭文件详情")
	if _, ok := view.AccessByRole(ui.RoleButton, "设置"); app.drawer.open || !ok {
		t.Fatal("the Close button did not dismiss the drawer and restore the window")
	}
}

func TestDrawerTextAlignment(t *testing.T) {
	name := strings.Repeat("项目资料", 10) + ".pdf"
	file := share.Share{File: history.File{Name: name, Path: "/归档/" + name}}
	a := &application{drawer: drawerState{path: file.Path, open: true}}
	view := ui.NewTester(func(c *ui.Context) { a.fileDrawer(c, []share.Share{file}) }, 480, 500)
	view.Advance(2 * time.Second)
	heading, ok := view.AccessByRole(ui.RoleHeading, name)
	if !ok || heading.Offscreen {
		t.Fatalf("missing drawer heading: %+v", heading)
	}
	checkLeft := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			r, ok := view.Find(label)
			if !ok || r.X != heading.Bounds.X {
				t.Errorf("%q at %+v, want left edge %v", label, r, heading.Bounds.X)
			}
		}
	}
	checkLeft("连接记录", "暂无连接记录")
	file.Active = []share.Transfer{{DownloadID: "download", IP: "192.168.1.8"}}
	view.Frame()
	checkLeft("连接记录", file.Active[0].IP)
	if err := view.Click("详细信息"); err != nil {
		t.Fatal(err)
	}
	checkLeft("连接记录", "文件名", "复制文件名", "路径", "复制路径")
	tab, _ := view.Find("连接记录")
	for _, label := range []string{"复制文件名", "复制路径"} {
		value, _ := view.Find(label)
		if value.H < 2*tab.H || value.X+value.W > 480 {
			t.Errorf("%q did not wrap inside the drawer: %+v", label, value)
		}
	}
}

func TestInlineRequestsScrollWithFile(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	file := history.File{Path: "/tmp/归档.zip", Name: "归档.zip", Size: 100}
	for i := 1; i <= 20; i++ {
		start := time.Unix(int64(i), 0)
		attempt := history.Attempt{
			StartedAt: start, EndedAt: start.Add(time.Second), Status: history.Interrupted,
			BytesSent: uint64(i), TotalBytes: 100,
		}
		if err := store.Finish(store.Begin(file, attempt), file, attempt); err != nil {
			t.Fatal(err)
		}
	}
	a := &application{history: store}
	view := ui.NewTester(a.view, 550, 420)
	newest, ok := view.Find("20 B / 100 B")
	if !ok || newest.Y+newest.H > 420 {
		t.Fatalf("newest request is not initially visible: %v", newest)
	}
	view.Scroll(275, 300, 0, 1000)
	oldest, ok := view.Find("1 B / 100 B")
	if !ok || oldest.Y < 185 || oldest.Y+oldest.H > 420 {
		t.Fatalf("oldest request is not visible after scrolling: %v", oldest)
	}
}

func TestSamePathSharesAndLiveResume(t *testing.T) {
	meta := history.File{Path: "/测试.dat", Name: "测试.dat", Size: 4096}
	at := time.Now()
	live := share.Transfer{
		DownloadID: "continuation", IP: "192.168.1.9", Offset: 1024, BytesSent: 1536,
		TotalBytes: 3072, StartedAt: at,
	}
	current := share.Share{ID: "new", LinkPath: "/s/new", File: meta, BytesSent: 1200}
	draining := share.Share{ID: "old", File: meta, Revoked: true, BytesSent: 2500, Active: []share.Transfer{live}}
	saved := []history.Summary{{File: meta, Completed: 2, BytesSent: 9000}}
	for _, input := range [][]share.Share{{current, draining}, {draining, current}} {
		files := filesByPath(saved, input)
		if len(files) != 1 || files[0].ID != current.ID || files[0].LinkPath != current.LinkPath || files[0].Revoked || len(files[0].Active) != 1 ||
			files[0].BytesSent != 9000 || files[0].Completed != 2 {
			t.Fatalf("failed to merge archived totals, current link and old reader: %+v", files)
		}
	}
	historyRows := []history.Download{{
		ID: live.DownloadID, File: meta, CoveredBytes: 1536,
		Attempts: []history.Attempt{{
			IP: live.IP, Offset: 0, BytesSent: 1536, TotalBytes: 4096, Status: history.Interrupted,
			StartedAt: at.Add(-time.Hour), EndedAt: at.Add(-time.Minute),
		}},
	}}
	app := &application{}
	view := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { app.connections(c, draining, historyRows) })
	}, 390, 350)
	if !view.HasText("续传中") || !view.HasText("已传 2.5 KiB / 文件 4.0 KiB") {
		t.Fatalf("resume does not include the first request's coverage: %v", view.Texts())
	}
	requestView := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { fileRequests(c, draining, historyRows) })
	}, 390, 350)
	if !requestView.HasText("传输中（1）") || !requestView.HasText("已中断") {
		t.Fatalf("resumed request or earlier attempt missing from file item: %v", requestView.Texts())
	}
	historyRows[0].Attempts = append(historyRows[0].Attempts, history.Attempt{
		StartedAt: live.StartedAt, EndedAt: at.Add(time.Second), Status: history.Completed,
		BytesSent: 3072, TotalBytes: 3072,
	})
	requestView.Frame()
	if !requestView.HasText("已完成") || !requestView.HasText("3.0 KiB / 3.0 KiB") || requestView.HasText("传输中（1）") {
		t.Fatalf("finished request still shows as active or is missing its final summary: %v", requestView.Texts())
	}
}
