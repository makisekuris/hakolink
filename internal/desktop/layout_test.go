package desktop

import (
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/settings"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func visibleBounds(t *testing.T, v *ui.Tester, role ui.Role, name string) ui.Rect {
	t.Helper()
	item, ok := v.AccessByRole(role, name)
	if !ok || item.Offscreen || item.Bounds.W <= 0 || item.Bounds.H <= 0 {
		t.Fatalf("expected a visible %v %q, got %+v in %v", role, name, item, v.Texts())
	}
	return item.Bounds
}

func TestTransferFormColumns(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a := &application{history: store, server: &share.Server{}, settings: settings.Panel{Directory: dir}}
	v := ui.NewTester(a.view, minWindowWidth, minWindowHeight)
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	name := strings.Repeat("项目资料", 12) + ".pdf"
	if !v.DropFiles(80, 260, filepath.Join(dir, name), filepath.Join(dir, "notes.txt")) {
		t.Fatal("file drop did not open the sharing form")
	}
	click("有效期（小时）")
	v.Type("36")
	first := visibleBounds(t, v, ui.RoleTextField, "有效期（小时）")
	left := visibleBounds(t, v, ui.RoleHeading, "配置共享链接").X
	checkForm := func(title, confirm string, fields ...string) {
		t.Helper()
		heading := visibleBounds(t, v, ui.RoleHeading, title)
		action := visibleBounds(t, v, ui.RoleButton, confirm)
		checkAlignment(t, "dialog heading", left, heading.X)
		checkAlignment(t, "dialog actions", first.X+first.W, action.X+action.W)
		for _, field := range fields {
			label, ok := v.Find(field)
			if !ok {
				t.Fatalf("missing field label %q", field)
			}
			input := visibleBounds(t, v, ui.RoleTextField, field)
			checkAlignment(t, field+" label", left, label.X)
			checkAlignment(t, field+" input left", first.X, input.X)
			checkAlignment(t, field+" input right", first.X+first.W, input.X+input.W)
		}
	}
	checkForm("配置共享链接", "确认共享", "有效期（小时）", "下载次数")
	click("取消添加")
	click("接收文件")
	click("添加接收链接")
	click("不失效")
	checkForm("新建接收会话", "确认开启", "接收码", "有效期（分钟）", "单文件上限（MiB）")
}

func TestSettingsContentEdges(t *testing.T) {
	a := &application{server: &share.Server{}, settings: settings.Panel{
		Port: share.DefaultPort, Directory: strings.Repeat("/目录", 60),
	}}
	a.settings.Show()
	v := ui.NewTester(a.view, minWindowWidth, minWindowHeight)
	heading := visibleBounds(t, v, ui.RoleHeading, "设置")
	logo := visibleBounds(t, v, ui.RoleLink, "打开 HakoLink 的 GitHub 仓库")
	divider := visibleBounds(t, v, ui.RoleSeparator, "")
	port := visibleBounds(t, v, ui.RoleTextField, "首选 HTTP 端口")
	save := visibleBounds(t, v, ui.RoleButton, "保存设置")
	checkAlignment(t, "settings left edge", heading.X, divider.X, port.X)
	right := divider.X + divider.W
	checkAlignment(t, "settings right edge", right, logo.X+logo.W, save.X+save.W)
	body := visibleBounds(t, v, ui.RoleScroll, "")
	v.Scroll(body.X+body.W/2, body.Y+body.H/2, 0, 1000)
	for _, label := range []string{"选择文件夹…", "打开数据目录", "停止服务", "保存设置"} {
		button := visibleBounds(t, v, ui.RoleButton, label)
		checkAlignment(t, label+" right edge after scrolling", right, button.X+button.W)
	}
}

func checkAlignment(t *testing.T, edge string, want float32, positions ...float32) {
	t.Helper()
	for _, x := range positions {
		if math.Abs(float64(x-want)) > .5 {
			t.Errorf("%s should align at %g DIP, got %v", edge, want, positions)
			return
		}
	}
}

func TestWindowContentAlignment(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	a := &application{history: store, server: &share.Server{}, settings: settings.Panel{Directory: dir}}
	for i := 0; i < 8; i++ {
		file := history.File{Name: fmt.Sprintf("project-%d.zip", i), Path: fmt.Sprintf("/path/%d", i), Size: 1024}
		// Exercise both title fonts with and without restriction tags.
		if i%4 >= 2 {
			file.Name = fmt.Sprintf("项目资料-%d.zip", i)
		}
		if i%2 == 0 {
			file.Limits = history.ShareLimits{LifetimeHours: 36, MaxRequests: 5}
		}
		if err := store.RecordShare(file, history.Link{}); err != nil {
			t.Fatal(err)
		}
		if _, err := a.server.OpenReceive(share.ReceiveOptions{Directory: dir, MaxBytes: 1024}); err != nil {
			t.Fatal(err)
		}
	}
	for _, size := range [][2]int{{minWindowWidth, minWindowHeight}, {defaultWindowWidth, defaultWindowHeight}, {960, 680}} {
		t.Run(fmt.Sprintf("%dx%d", size[0], size[1]), func(t *testing.T) {
			v := ui.NewTester(a.view, size[0], size[1])
			for _, dark := range []bool{false, true} {
				v.SetDark(dark)
				divider := visibleBounds(t, v, ui.RoleSeparator, "")
				logo := visibleBounds(t, v, ui.RoleHeading, appName)
				gear := visibleBounds(t, v, ui.RoleButton, "设置")
				left, right := divider.X, divider.X+divider.W
				checkAlignment(t, "outer insets", left, logo.X, float32(size[0])-right)
				checkAlignment(t, "header right edge", right, gear.X+gear.W)
				var firstCard, firstAction, firstRemove, firstStatus ui.Rect
				for i, tab := range []struct{ name, action, remove string }{
					{"共享文件", "添加共享", "从列表删除 project-0.zip"},
					{"接收文件", "添加接收链接", "从列表删除 接收会话 8"},
				} {
					if err := v.Click(tab.name); err != nil {
						t.Fatal(err)
					}
					add := visibleBounds(t, v, ui.RoleButton, tab.action)
					list := visibleBounds(t, v, ui.RoleList, "")
					card := visibleBounds(t, v, ui.RoleListItem, "")
					remove := visibleBounds(t, v, ui.RoleButton, tab.remove)
					checkAlignment(t, tab.name+" left edge", left, add.X, card.X)
					checkAlignment(t, tab.name+" right edge", right, card.X+card.W)
					for _, item := range v.AccessAll() {
						if item.Role == ui.RoleListItem && !item.Offscreen {
							checkAlignment(t, "list item left edge", left, item.Bounds.X)
							checkAlignment(t, "list item right edge", right, item.Bounds.X+item.Bounds.W)
							// Accessibility bounds are clipped at the scroll viewport.
							if item.Bounds.Y+card.H < list.Y+list.H {
								checkAlignment(t, "single-line card height", card.H, item.Bounds.H)
							}
						}
					}
					if i == 0 {
						firstCard, firstAction, firstRemove = card, add, remove
						firstStatus = visibleBounds(t, v, ui.RoleStatus, "未共享")
						continue
					}
					checkAlignment(t, "toolbar top", firstAction.Y, add.Y)
					checkAlignment(t, "first row top", firstCard.Y, card.Y)
					checkAlignment(t, "first row height", firstCard.H, card.H)
					checkAlignment(t, "status top", firstStatus.Y, visibleBounds(t, v, ui.RoleStatus, "接收中").Y)
					checkAlignment(t, "remove button column", firstRemove.X, remove.X)
					checkAlignment(t, "first row action center", firstRemove.Y+firstRemove.H/2, remove.Y+remove.H/2)
				}
			}
		})
	}
}
