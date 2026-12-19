package sharing

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/uitest"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func liveGroup(t *testing.T) (View, []share.Share) {
	t.Helper()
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
	var files []share.Share
	for _, name := range []string{"a.txt", "b.txt"} {
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
		f, err := server.ShareWithLimits(path, history.ShareLimits{MaxRequests: 3, LifetimeHours: 24})
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, f)
	}
	if _, err := store.CreateGroup("资料", store.Files()); err != nil {
		t.Fatal(err)
	}
	return View{Panel: &Panel{}, History: store, Server: func() *share.Server { return server },
		Report: func(title, detail string) { t.Fatalf("%s %s", title, detail) }}, files
}

func finishBatch(t *testing.T, tester *ui.Tester, p *Panel) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for p.batch.result != nil && time.Now().Before(deadline) {
		tester.Frame()
		time.Sleep(time.Millisecond)
	}
	if p.batch.result != nil {
		t.Fatal("group batch did not complete")
	}
	tester.Frame()
}

func TestGroupBadgeTracksLiveRows(t *testing.T) {
	v, files := liveGroup(t)
	tester := formTester(v, 532, 420)
	click := func(label string) { t.Helper(); clickGroupControl(t, tester, label); finishBatch(t, tester, v.Panel) }
	const label = "共享分组 资料"
	themes := []*ui.Theme{components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme())}
	checkBadge := func(status, count string, variant components.Variant) {
		t.Helper()
		tester.Move(0, 0)
		for _, theme := range themes {
			tester.SetDark(theme.Dark)
			badge, ok := tester.AccessByRole(ui.RoleMenuButton, label)
			fill := components.ButtonColors(theme, variant).Fill
			if variant == components.Secondary {
				fill = theme.SurfacePressed
			}
			if !ok || badge.Disabled || badge.Expanded || !badge.Focusable || !strings.HasPrefix(badge.Description, status) ||
				!tester.HasText(status) || !tester.HasText(count) || !uitest.ContainsInk(tester, badge.Bounds, fill) {
				t.Fatalf("badge %q dark=%v: %+v, %v", status, theme.Dark, badge, tester.Texts())
			}
			add, found := tester.Access("加入文件到 资料")
			more, hasMore := tester.Access("资料 的更多操作")
			gap := add.Bounds.X - badge.Bounds.X - badge.Bounds.W
			if !found || !hasMore || gap <= 0 || gap > 10 ||
				badge.Bounds.Y != add.Bounds.Y || badge.Bounds.Y != more.Bounds.Y ||
				badge.Bounds.H != add.Bounds.H || badge.Bounds.H != more.Bounds.H {
				t.Fatalf("misaligned group actions for %q: %+v, %+v, %+v", status, badge.Bounds, add.Bounds, more.Bounds)
			}
		}
	}
	checkMenu := func(canOpen, canClose bool) {
		t.Helper()
		click(label)
		on, hasOn := tester.AccessByRole(ui.RoleMenuItem, "全部共享")
		off, hasOff := tester.AccessByRole(ui.RoleMenuItem, "全部关闭")
		if !hasOn || !hasOff || on.Disabled == canOpen || off.Disabled == canClose || v.busy() {
			t.Fatalf("group actions: %+v, %+v", on, off)
		}
	}
	checkBadge("全部共享", "2/2 已共享 · 2 个可下载", components.Success)
	checkMenu(false, true)
	tester.Key(0, ui.KeyEscape)
	if !tester.Focused(label) || len(v.Server().Snapshot()) != 2 {
		t.Fatal("dismissing the menu changed sharing or lost focus")
	}
	click("共享 b.txt")
	checkBadge("部分共享", "1/2 已共享 · 1 个可下载", components.Warning)
	before, _ := v.History.Lookup(files[1].Path)
	checkMenu(true, true)
	for _, theme := range themes {
		tester.SetDark(theme.Dark)
		for _, action := range []struct {
			label, change string
			color         components.Variant
		}{
			{"全部共享", "+1", components.Success},
			{"全部关闭", "−1", components.Destructive},
		} {
			item, ok := tester.AccessByRole(ui.RoleMenuItem, action.label)
			bounds, found := tester.Find(action.change)
			if !ok || item.Description != action.change || !found ||
				!uitest.ContainsInk(tester, bounds, components.ButtonColors(theme, action.color).Ink) {
				t.Fatalf("dark=%v: missing %q for %q: %+v", theme.Dark, action.change, action.label, item)
			}
		}
	}
	if len(v.Server().Snapshot()) != 1 {
		t.Fatal("opening the menu changed sharing")
	}
	click("全部关闭")
	after, _ := v.History.Lookup(files[1].Path)
	if len(v.Server().Snapshot()) != 0 || before != after {
		t.Fatalf("closing a mixed group touched a closed file: %v", tester.Texts())
	}
	click("分组 资料")
	checkBadge("未共享", "0/2 已共享 · 0 个可下载", components.Secondary)
	checkMenu(true, false)
	if !tester.HasText("+2") {
		t.Fatalf("collapsed menu: %v", tester.Texts())
	}
	click("全部共享")
	if len(v.Server().Snapshot()) != 2 || tester.HasText("a.txt") || !tester.HasText("全部共享") {
		t.Fatalf("collapsed badge: %v", tester.Texts())
	}
	click("选择")
	if _, ok := tester.Access(label); ok {
		t.Fatal("selection mode shows publication controls")
	}
}

func TestMixedGroupBadgeOpensByKeyboard(t *testing.T) {
	v, files := liveGroup(t)
	tester := formTester(v, 532, 420)
	const label = "共享分组 资料"
	clickGroupControl(t, tester, "共享 b.txt")
	for i := 0; i < 30 && !tester.Focused(label); i++ {
		tester.Key(0, ui.KeyTab)
	}
	if !tester.Focused(label) {
		t.Fatal("Tab could not reach the group badge")
	}
	tester.Key(0, ui.KeySpace)
	if _, ok := tester.AccessByRole(ui.RoleMenuItem, "全部共享"); !ok || len(v.Server().Snapshot()) != 1 {
		t.Fatal("Space should only open the menu")
	}
	tester.Key(0, ui.KeyEnter)
	finishBatch(t, tester, v.Panel)
	row, _ := v.History.Lookup(files[0].Path)
	if len(v.Server().Snapshot()) != 2 || !row.File.SharedAt.Equal(files[0].SharedAt) {
		t.Fatal("opening a mixed group changed the active file or left a file closed")
	}
}

func TestGroupBadgeRetryOnlyFailedRows(t *testing.T) {
	v, files := liveGroup(t)
	tester := formTester(v, 532, 420)
	click := func(label string) { t.Helper(); clickGroupControl(t, tester, label); finishBatch(t, tester, v.Panel) }
	click("共享分组 资料")
	click("全部关闭")
	path := files[1].Path
	if err := os.Rename(path, path+".away"); err != nil {
		t.Fatal(err)
	}
	click("共享分组 资料")
	click("全部共享")
	active := v.Server().Snapshot()
	if len(active) != 1 || active[0].Name != "a.txt" || !tester.HasText("部分文件无法共享") ||
		!tester.HasText("1 个文件已共享，1 个失败") || !tester.HasText("b.txt") {
		t.Fatalf("missing partial result: %+v, %v", active, tester.Texts())
	}
	// Even if an earlier success closes while the dialog is open, retry
	// must not grant that file a new allowance.
	if err := v.Server().Revoke(active[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path+".away", path); err != nil {
		t.Fatal(err)
	}
	click("重试失败项")
	active = v.Server().Snapshot()
	if v.busy() || len(active) != 1 || active[0].Name != "b.txt" ||
		!tester.HasText("部分共享") || !tester.HasText("1/2 已共享 · 1 个可下载") {
		t.Fatalf("retry published another file: %+v, %v", active, tester.Texts())
	}
}

func TestGroupBadgeOfflineEmptyAndWaiting(t *testing.T) {
	v, files := liveGroup(t)
	if _, err := v.History.CreateGroup("空组", nil); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Dir(files[1].Path)
	if err := os.Rename(dir, dir+".away"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Rename(dir+".away", dir); err != nil {
			t.Error(err)
		}
	})
	v.Server().CheckSources()
	tester := formTester(v, 532, 540)
	if badge, ok := tester.AccessByRole(ui.RoleMenuButton, "共享分组 空组"); !ok || !badge.Disabled {
		t.Fatalf("empty group: %+v", badge)
	}
	if !tester.HasText("全部共享") || !tester.HasText("2/2 已共享 · 1 个可下载") {
		t.Fatalf("waiting share counted as off: %v", tester.Texts())
	}
	v.Server = func() *share.Server { return nil }
	offline := formTester(v, 532, 540)
	if badge, ok := offline.AccessByRole(ui.RoleMenuButton, "共享分组 资料"); !ok || !badge.Disabled {
		t.Fatalf("offline group: %+v", badge)
	}
}

func TestStoppedGroupBatchCannotShowLateFailures(t *testing.T) {
	done := make(chan []share.GroupSharingResult, 1)
	p := &Panel{batch: groupBatch{result: done}}
	p.ServerStopped()
	done <- []share.GroupSharingResult{{Err: history.ErrGroupMemberChanged}}
	p.finishGroupSharing()
	if p.busy() || p.batch.open {
		t.Fatal("old service result affected the next session")
	}
}
