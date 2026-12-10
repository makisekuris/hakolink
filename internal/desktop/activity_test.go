package desktop

import (
	"bytes"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"lanshare/internal/history"
	"lanshare/internal/share"
)

func TestTransferTabsCountLiveWorkAcrossRevocation(t *testing.T) {
	file := history.File{Path: "/shared/photo.jpg", Name: "photo.jpg"}
	saved := []history.Summary{{File: file, Completed: 7}, {File: history.File{Path: "/archive"}}}
	live := []share.Share{
		{File: file, ID: "old", Revoked: true, Active: make([]share.Transfer, 2)},
		{File: file, ID: "new", Active: make([]share.Transfer, 1)},
	}
	inbox := []share.ReceiveSession{
		{Status: share.ReceiveOpen},
		{Status: share.ReceiveRevoked, Files: []share.ReceivedFile{
			{Status: share.ReceiveSaved}, {Status: share.ReceiveActive}, {Status: share.ReceiveFailed},
		}},
	}
	tabs := transferTabStates(filesByPath(saved, live), inbox)
	if tabs[0].description != "1 个文件可下载，3 个连接正在下载" || tabs[1].status != "正在接收 1 个文件" ||
		tabs[0].level != activityTransferring || tabs[1].level != activityTransferring {
		t.Fatalf("republished file and closed receive link: %+v", tabs)
	}

	live[0].Active, live[1].Active = nil, nil
	inbox[1].Files[1].Status, inbox[1].Status = share.ReceiveSaved, share.ReceiveOpen
	tabs = transferTabStates(filesByPath(saved, live), inbox)
	if tabs[0].status != "1 个文件可下载" || tabs[1].status != "2 个链接等待上传" ||
		tabs[0].level != activityReady || tabs[1].level != activityReady {
		t.Fatalf("links ready after transfer: %+v", tabs)
	}

	inbox[0].Status, inbox[1].Status = share.ReceiveExpired, share.ReceiveRevoked
	tabs = transferTabStates(filesByPath(saved, nil), inbox)
	if tabs[0].level != activityIdle || tabs[1].level != activityIdle {
		t.Fatalf("archived files should be idle: %+v", tabs)
	}
}

func TestTransferTabKeyboardAndMinimumLayout(t *testing.T) {
	files := []share.Share{{File: history.File{Path: "/one", Name: "one"}, ID: "one", Active: []share.Transfer{{}}}}
	a := &application{server: &share.Server{}}
	v := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(18, 24).Children(func() { a.transferTabs(c, files) })
	}, 550, 420)
	sharing, okShare := v.AccessByRole(ui.RoleTab, "共享文件")
	inbox, okInbox := v.AccessByRole(ui.RoleTab, "接收文件")
	if !okShare || !okInbox || !sharing.Focusable || !inbox.Focusable || !sharing.Selected ||
		sharing.Description != "1 个文件可下载，1 个连接正在下载" || inbox.Description != "链接未开启" ||
		sharing.Bounds.X+sharing.Bounds.W > inbox.Bounds.X || inbox.Bounds.X+inbox.Bounds.W > 550 {
		t.Fatalf("minimum-size tab bar: %+v, %+v", sharing, inbox)
	}
	if err := v.Click("共享文件"); err != nil {
		t.Fatal(err)
	}
	v.Key(0, ui.KeyRight)
	inbox, okInbox = v.AccessByRole(ui.RoleTab, "接收文件")
	if panel, ok := v.AccessByRole(ui.RoleTabPanel, "接收文件"); !ok || panel.Offscreen || !okInbox || !inbox.Focused ||
		!inbox.Selected || !v.HasText("可下载 1 · 1 个下载连接") || !v.HasText("添加接收链接") {
		t.Fatalf("keyboard-selected inbox or activity on other tab missing: %+v, %+v", inbox, v.Texts())
	}
	if open, ok := v.AccessByRole(ui.RoleButton, "添加接收链接"); !ok || !open.Disabled {
		t.Fatalf("receive action without a destination: %+v", open)
	}
	v.Key(0, ui.KeyHome)
	if selected, _ := v.AccessByRole(ui.RoleTab, "共享文件"); !selected.Focused || !selected.Selected {
		t.Fatalf("Home did not return to sharing: %+v", selected)
	}
	a.settingsOpen = true
	v.Frame()
	if v.DragFiles(275, 200) {
		t.Fatal("queue accepted a file drop while Settings was open")
	}
}

func TestTransferPanelActionsAtMinimumSize(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	a := &application{history: store, server: &share.Server{}, receive: receiveControls{directory: t.TempDir()}}
	v := ui.NewTester(a.view, 550, 420)
	panels := []struct{ name, action, hint, list string }{
		{"共享文件", "选择文件…", "将文件拖到这里", "共享文件列表"},
		{"接收文件", "添加接收链接", "暂无接收会话", "接收会话"},
	}
	for _, populated := range []bool{false, true} {
		if populated {
			if err := store.RecordShare(history.File{Path: "/one", Name: "one"}); err != nil {
				t.Fatal(err)
			}
			a.receive.previous = []share.ReceiveSession{{Status: share.ReceiveRevoked}}
			v.Frame()
		}
		for _, p := range panels {
			if err := v.Click(p.name); err != nil {
				t.Fatal(err)
			}
			v.Key(0, ui.KeyTab)
			button, ok := v.AccessByRole(ui.RoleButton, p.action)
			if !ok || button.Disabled || !button.Focused || button.Offscreen {
				t.Fatalf("%s action after Tab, populated=%t: %+v", p.name, populated, button)
			}
			b := button.Bounds
			if !populated {
				hint, ok := v.Find(p.hint)
				panel, found := v.AccessByRole(ui.RoleTabPanel, p.name)
				offset := b.X + b.W/2 - (panel.Bounds.X + panel.Bounds.W/2)
				if !ok || !found || hint.Y+hint.H > b.Y || offset < -1 || offset > 1 {
					t.Fatalf("%s empty panel: button %v, hint %v, panel %v", p.name, b, hint, panel.Bounds)
				}
				continue
			}
			bar, foundBar := v.AccessByRole(ui.RoleToolbar, p.name+"操作")
			list, foundList := v.AccessByRole(ui.RoleList, p.list)
			if !foundBar || !foundList || !bar.Horizontal || b.X != list.Bounds.X ||
				b.Y < bar.Bounds.Y || b.Y+b.H > bar.Bounds.Y+bar.Bounds.H ||
				bar.Bounds.Y+bar.Bounds.H > list.Bounds.Y || list.Bounds.H <= 0 {
				t.Fatalf("%s populated panel: button %v, toolbar %v, list %v", p.name, b, bar, list)
			}
		}
	}
	a.picking, a.receive.choosing = true, true
	v.Frame()
	for _, p := range panels {
		if err := v.Click(p.name); err != nil {
			t.Fatal(err)
		}
		if action, ok := v.AccessByRole(ui.RoleButton, p.action); !ok || !action.Disabled {
			t.Fatalf("%s action while the picker is open: %+v", p.name, action)
		}
	}
}

func TestActivityPaintOnlyWhileTransferring(t *testing.T) {
	inbox := []share.ReceiveSession{{Status: share.ReceiveRevoked}}
	var tab, builds int
	v := ui.NewTesterWith(func(c *ui.Context) {
		builds++
		ui.Column(c).Fill().Children(func() {
			transferTabList(c, &tab, transferTabStates(nil, inbox))
			if len(inbox[0].Files) > 0 {
				receivedFile(c, inbox[0].Files[0])
			}
		})
	}, 500, 240, ui.TesterOptions{Now: time.Unix(100, 0)})
	if v.FramePending() {
		t.Fatal("idle tabs requested an animation frame")
	}
	inbox[0].Files = []share.ReceivedFile{{Name: "file.bin", Total: 8, Bytes: 3, Status: share.ReceiveActive}}
	v.Frame()
	if !v.FramePending() || !v.HasText("正在接收 1 个文件") {
		t.Fatalf("active inbox on the other tab: %v", v.Texts())
	}
	count, first := builds, bytes.Clone(v.Image().Pix)
	v.Advance(350 * time.Millisecond)
	if builds != count || bytes.Equal(first, v.Image().Pix) {
		t.Fatalf("highlight must move without rebuilding; view builds %d → %d", count, builds)
	}
	inbox[0].Files[0].Total = -1
	v.SetPreferences(ui.Preferences{ReduceMotion: true, TextScale: 1})
	bar, found := v.AccessByRole(ui.RoleProgress, "file.bin 的接收进度")
	if v.FramePending() || !found || bar.Now >= 0 || !v.HasText("正在接收 1 个文件") {
		t.Fatalf("reduced motion for an unknown-length upload: %+v, pending %v", bar, v.FramePending())
	}
	inbox[0].Files[0].Status, inbox[0].Status = share.ReceiveSaved, share.ReceiveOpen
	v.SetPreferences(ui.Preferences{TextScale: 1})
	if v.FramePending() || !v.HasText("等待上传") {
		t.Fatalf("ready link and saved upload continued animating: %v", v.Texts())
	}
}
