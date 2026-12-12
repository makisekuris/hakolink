package desktop

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/settings"
	"hakolink/internal/history"
	"hakolink/internal/lan"
	"hakolink/internal/share"
)

func TestReceiveSessionReusesKeyAfterRestart(t *testing.T) {
	const key, path = "aB09", "/r/aB09"
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	a := &application{
		tab: 1, history: store, settings: settings.Panel{Directory: t.TempDir()},
		addresses: func() ([]lan.Address, error) { return nil, nil },
	}
	stop := func() {
		t.Helper()
		if err := a.closeServer(); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(stop)
	v := ui.NewTester(a.view, 550, 420)
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	startSession := func(number int) {
		t.Helper()
		a.start(func() {})
		if a.server == nil {
			t.Fatal(a.startErr)
		}
		v.Frame()
		click("添加接收链接")
		click("接收码")
		v.Type(key)
		click("确认开启")
		links := a.server.Links(path)
		if len(links) != 1 || !v.HasText(links[0].URL) || !v.HasText(fmt.Sprintf("接收会话 %d 的链接", number)) {
			t.Fatalf("session %d did not publish its chosen path: %v", number, v.Texts())
		}
		click("关闭分享窗口")
	}

	startSession(1)
	click("从列表删除 接收会话 1")
	click("取消")
	stop()
	startSession(2)
	archived, hasArchive := v.AccessByRole(ui.RoleSwitch, "接收会话 1 · 接收链接")
	current, hasCurrent := v.AccessByRole(ui.RoleSwitch, "接收会话 2 · 接收链接")
	if !hasArchive || !archived.Disabled || archived.Checked || !hasCurrent || current.Disabled || !current.Checked {
		t.Fatalf("same path belongs to two distinct rows: archived %+v, current %+v", archived, current)
	}

	click("从列表删除 接收会话 1")
	if !v.HasText("此会话已归档") {
		t.Fatalf("archived session was mistaken for a live one: %v", v.Texts())
	}
	click("确认删除")
	if v.HasText("接收会话 1") {
		t.Fatalf("archived session remained visible: %v", v.Texts())
	}
	click("分享 / 复制 接收会话 2 的链接")
	sessions := a.server.ReceiveSnapshot()
	if len(sessions) != 1 || sessions[0].LinkPath != path ||
		sessions[0].Status != share.ReceiveOpen || !a.links.open || !v.HasText("接收会话 2 的链接") {
		t.Fatalf("deleting the archive changed the current session or its link dialog: %+v, %v", sessions, v.Texts())
	}
	click("关闭分享窗口")

	stop()
	startSession(3)
	click("从列表删除 接收会话 3")
	click("确认删除")
	if list, ok := v.AccessByRole(ui.RoleList, "接收会话"); !ok || list.SetSize != 1 || len(a.server.ReceiveSnapshot()) != 0 || !v.HasText("接收会话 2") || v.HasText("接收会话 3") {
		t.Fatalf("deleting the current session changed the archived row: %+v, %v", list, v.Texts())
	}
}
