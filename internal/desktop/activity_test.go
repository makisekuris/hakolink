package desktop

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/settings"
	"hakolink/internal/downloadview"
	"hakolink/internal/history"
	"hakolink/internal/share"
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
	tabs := transferTabStates(downloadview.FilesByPath(history.Catalog{Files: saved}, live), inbox)
	if tabs[0].description != "1 个文件可下载，3 个连接正在下载" || tabs[1].status != "正在接收 1 个文件" ||
		tabs[0].level != activityTransferring || tabs[1].level != activityTransferring {
		t.Fatalf("republished file and closed receive link: %+v", tabs)
	}

	live[0].Active, live[1].Active = nil, nil
	inbox[1].Files[1].Status, inbox[1].Status = share.ReceiveSaved, share.ReceiveOpen
	tabs = transferTabStates(downloadview.FilesByPath(history.Catalog{Files: saved}, live), inbox)
	if tabs[0].status != "1 个文件可下载" || tabs[1].status != "2 个链接等待上传" ||
		tabs[0].level != activityReady || tabs[1].level != activityReady {
		t.Fatalf("links ready after transfer: %+v", tabs)
	}

	inbox[0].Status, inbox[1].Status = share.ReceiveExpired, share.ReceiveRevoked
	tabs = transferTabStates(downloadview.FilesByPath(history.Catalog{Files: saved}, nil), inbox)
	if tabs[0].level != activityIdle || tabs[1].level != activityIdle {
		t.Fatalf("archived files should be idle: %+v", tabs)
	}
}

func TestCollapsedGroupsKeepActivityAndFileControls(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	file := history.File{Path: "/report.pdf", Name: "report.pdf"}
	if err := store.RecordShare(file, history.Link{}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateGroup("项目", store.Files()); err != nil {
		t.Fatal(err)
	}
	a := &application{history: store}
	view := ui.NewTester(func(c *ui.Context) {
		shares := a.sharingView()
		files := shares.Files()
		files[0].ID = "current"
		files[0].Active = []share.Transfer{{}}
		a.transferTabs(c, files, shares, a.receiveView())
	}, minWindowWidth, minWindowHeight)
	for _, expanded := range []bool{true, false, true} {
		_, present := view.Access("查看 report.pdf 的详情")
		if present != expanded || !view.HasText("可下载 1 · 1 个下载连接") {
			t.Fatalf("expanded=%t, visible=%t: %v", expanded, present, view.Texts())
		}
		if err := view.Click("分组 项目"); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTransferTabKeyboardAndMinimumLayout(t *testing.T) {
	files := []share.Share{{File: history.File{Path: "/one", Name: "one"}, ID: "one", Active: []share.Transfer{{}}}}
	a := &application{server: &share.Server{}}
	v := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(18, 24).Children(func() { a.transferTabs(c, files, a.sharingView(), a.receiveView()) })
	}, minWindowWidth, minWindowHeight)
	sharing, okShare := v.AccessByRole(ui.RoleTab, "共享文件")
	inbox, okInbox := v.AccessByRole(ui.RoleTab, "接收文件")
	if !okShare || !okInbox || !sharing.Focusable || !inbox.Focusable || !sharing.Selected ||
		sharing.Description != "1 个文件可下载，1 个连接正在下载" || inbox.Description != "链接未开启" ||
		sharing.Bounds.X+sharing.Bounds.W > inbox.Bounds.X || inbox.Bounds.X+inbox.Bounds.W > minWindowWidth {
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
	a.settings.Open = true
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
	a := &application{history: store, server: &share.Server{}, settings: settings.Panel{Directory: t.TempDir()}}
	v := ui.NewTester(a.view, minWindowWidth, minWindowHeight)
	panels := []struct {
		name, action, hint, list string
	}{
		{"共享文件", "添加共享", "将文件或文件夹拖到这里", "共享文件列表"},
		{"接收文件", "添加接收链接", "暂无接收会话", "接收会话"},
	}
	palettes := []struct {
		dark   bool
		colors components.Palette
	}{
		{false, components.Palette{
			Fill: ui.Hex("#9f6844"), Hover: ui.Hex("#895739"), Pressed: ui.Hex("#76492f"), Ink: ui.Hex("#ffffff"),
		}},
		{true, components.Palette{
			Fill: ui.Hex("#c4875c"), Hover: ui.Hex("#d59a6e"), Pressed: ui.Hex("#dfac87"), Ink: ui.Hex("#171717"),
		}},
	}
	for _, populated := range []bool{false, true} {
		if populated {
			if err := store.RecordShare(history.File{Path: "/one", Name: "one"}, history.Link{}); err != nil {
				t.Fatal(err)
			}
			const path = "/r/archived"
			a.receive.ServerStopped([]share.ReceiveSession{{LinkPath: path, Status: share.ReceiveRevoked}})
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
			for _, palette := range palettes {
				v.SetDark(palette.dark)
				colors := palette.colors
				assertTransferButtonColors(t, v, b, colors)
				x, y := b.X+b.W/2, b.Y+b.H/2
				v.Move(x, y)
				assertTransferButtonColors(t, v, b, components.Palette{Fill: colors.Hover, Ink: colors.Ink})
				v.Press(x, y)
				assertTransferButtonColors(t, v, b, components.Palette{Fill: colors.Pressed, Ink: colors.Ink})
				v.CancelPress()
				v.Move(0, 0)
			}
			if !populated {
				hint, ok := v.Find(p.hint)
				panel, found := v.AccessByRole(ui.RoleTabPanel, p.name)
				actionWidth := b.W
				if p.name == "共享文件" {
					menu, present := v.AccessByRole(ui.RoleMenuButton, "添加共享方式")
					if !present || menu.Offscreen || menu.Bounds.Y != b.Y || menu.Bounds.H != b.H ||
						math.Abs(float64(menu.Bounds.X-b.X-b.W-1)) > .5 {
						t.Fatalf("misaligned file and folder actions: %v, %+v", b, menu)
					}
					actionWidth = menu.Bounds.X + menu.Bounds.W - b.X
				}
				offset := b.X + actionWidth/2 - (panel.Bounds.X + panel.Bounds.W/2)
				if !ok || !found || hint.Y+hint.H > b.Y || offset < -1 || offset > 1 {
					t.Fatalf("%s empty panel: button %v, hint %v, panel %v", p.name, b, hint, panel.Bounds)
				}
				continue
			}
			bar, foundBar := v.AccessByRole(ui.RoleToolbar, p.name+"操作")
			list, foundList := v.AccessByRole(ui.RoleList, p.list)
			if !foundBar || !foundList || !bar.Horizontal || b.X != list.Bounds.X+components.ListInset ||
				b.Y < bar.Bounds.Y || b.Y+b.H > bar.Bounds.Y+bar.Bounds.H ||
				bar.Bounds.Y+bar.Bounds.H > list.Bounds.Y || list.Bounds.H <= 0 {
				t.Fatalf("%s populated panel: button %v, toolbar %v, list %v", p.name, b, bar, list)
			}
		}
	}
	a.settings.Choosing = true
	v.Frame()
	if action, ok := v.AccessByRole(ui.RoleButton, "添加接收链接"); !ok || !action.Disabled {
		t.Fatalf("receive action while choosing a directory: %+v", action)
	}
	a.server = nil
	if err := v.Click("共享文件"); err != nil {
		t.Fatal(err)
	}
	if action, ok := v.AccessByRole(ui.RoleButton, "添加共享"); !ok || !action.Disabled {
		t.Fatalf("share action while offline: %+v", action)
	}
}

func TestTransferCardSummaryInsetsAtMinimumSize(t *testing.T) {
	a := &application{server: &share.Server{}}
	file := share.Share{
		ID: "shared", File: history.File{Path: "/旅行照片.jpg", Name: "旅行照片.jpg", Size: 1024},
	}
	inbox := share.ReceiveSession{Status: share.ReceiveOpen, MaxBytes: 1024}
	tests := []struct {
		title, subtitle, toggle, share string
		draw                           func(*ui.Context)
	}{
		{file.Name, "1.0 KiB", "共享 " + file.Name, "分享 / 复制 " + file.Name + " 的链接",
			func(c *ui.Context) { a.sharingView().List(c, []share.Share{file}, false) }},
		{"接收会话 1", "不失效", "接收会话 1 · 接收链接", "分享 / 复制 接收会话 1 的链接",
			func(c *ui.Context) { a.receiveView().List(c, []share.ReceiveSession{inbox}) }},
	}
	for _, tt := range tests {
		t.Run(tt.title, func(t *testing.T) {
			view := ui.NewTester(func(c *ui.Context) {
				c.SetTheme(components.Theme(c.Theme()))
				ui.Column(c).Fill().Padding(20, 24).Children(func() {
					tt.draw(c)
				})
			}, minWindowWidth, minWindowHeight)
			card, hasCard := view.AccessByRole(ui.RoleListItem, "")
			title, hasTitle := view.Find(tt.title)
			subtitle, hasSubtitle := view.Find(tt.subtitle)
			toggle, hasToggle := view.AccessByRole(ui.RoleSwitch, tt.toggle)
			share, hasShare := view.AccessByRole(ui.RoleButton, tt.share)
			if !hasCard || !hasTitle || !hasSubtitle || !hasToggle || !hasShare {
				t.Fatalf("missing card content: %v", view.Texts())
			}
			if title.X != subtitle.X || subtitle.Y < title.Y+title.H ||
				title.X+title.W > share.Bounds.X || subtitle.X+subtitle.W > share.Bounds.X {
				t.Fatalf("title %v and subtitle %v do not fit beside the share action %v", title, subtitle, share.Bounds)
			}
			cardCenter := card.Bounds.Y + card.Bounds.H/2
			if share.Bounds.W != 32 || share.Bounds.H != 32 || toggle.Bounds.H <= 0 ||
				math.Abs(float64(share.Bounds.Y+share.Bounds.H/2-cardCenter)) > .5 ||
				math.Abs(float64(toggle.Bounds.Y+toggle.Bounds.H/2-cardCenter)) > .5 ||
				share.Bounds.X+share.Bounds.W > toggle.Bounds.X {
				t.Fatalf("action group does not fit beside the summary: share %v, toggle %v, card %v", share.Bounds, toggle.Bounds, card.Bounds)
			}

			// Read the rasterized text, excluding the card outline, rounded
			// corners, and action group from the scan.
			frame := view.Image()
			topEdge := int(card.Bounds.Y)
			bottomEdge := int(math.Ceil(float64(card.Bounds.Y+card.Bounds.H))) - 1
			firstInk, lastInk := bottomEdge, topEdge
			for y := topEdge + 2; y < bottomEdge-1; y++ {
				for x := int(title.X); x < int(share.Bounds.X-4); x++ {
					pixel := frame.RGBAAt(x, y)
					if pixel.R < 200 && pixel.G < 200 && pixel.B < 200 {
						firstInk = min(firstInk, y)
						lastInk = max(lastInk, y)
						break
					}
				}
			}
			topInset, bottomInset := firstInk-topEdge, bottomEdge-lastInk
			// Fractional bounds and platform font rasterization can round
			// the glyphs and card edge to different physical pixels.
			if firstInk >= lastInk || math.Abs(float64(topInset-bottomInset)) > 2 {
				t.Fatalf("painted text has uneven insets: top %d px, bottom %d px", topInset, bottomInset)
			}
		})
	}
}

func TestActivityPaintOnlyWhileTransferring(t *testing.T) {
	inbox := []share.ReceiveSession{{Status: share.ReceiveRevoked}}
	var tab, builds int
	a := &application{}
	v := ui.NewTesterWith(func(c *ui.Context) {
		builds++
		ui.Column(c).Fill().Children(func() {
			transferTabList(c, &tab, transferTabStates(nil, inbox))
			if len(inbox[0].Files) > 0 {
				a.receiveView().List(c, inbox)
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
	// Allow the list switch to change while reduced motion is still enabled.
	inbox[0].Files[0].Status, inbox[0].Status = share.ReceiveSaved, share.ReceiveOpen
	v.Frame()
	v.SetPreferences(ui.Preferences{TextScale: 1})
	if v.FramePending() || !v.HasText("等待上传") {
		t.Fatalf("ready link and saved upload continued animating: %v", v.Texts())
	}
}
