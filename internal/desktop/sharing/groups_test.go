package sharing

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func groupTester(t *testing.T, names ...string) (*ui.Tester, *history.Store) {
	t.Helper()
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for _, name := range names {
		if err := store.RecordShare(history.File{Name: name, Path: filepath.Join(dir, name)}, history.Link{}); err != nil {
			t.Fatal(err)
		}
	}
	v := View{Panel: &Panel{}, History: store, Server: func() *share.Server { return nil },
		Report: func(title, detail string) { t.Fatalf("%s %s", title, detail) }}
	return formTester(v, 532, 540), store
}

func clickGroupControl(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	if err := view.Click(name); err != nil {
		t.Fatalf("%v, visible text %v", err, view.Texts())
	}
}

func TestShareActionsHaveMatchingBounds(t *testing.T) {
	for _, names := range [][]string{nil, {"notes.txt"}} {
		view, _ := groupTester(t, names...)
		for _, scale := range []float32{1, 1.5} {
			view.SetPreferences(ui.Preferences{TextScale: scale})
			add, hasAdd := view.AccessByRole(ui.RoleButton, "添加共享")
			menu, hasMenu := view.AccessByRole(ui.RoleMenuButton, "添加共享方式")
			group, hasGroup := view.AccessByRole(ui.RoleButton, "新建分组")
			a, m, g := add.Bounds, menu.Bounds, group.Bounds
			if !hasAdd || !hasMenu || !hasGroup || add.Offscreen || menu.Offscreen || group.Offscreen {
				t.Fatalf("missing sharing actions: %v", view.Texts())
			}
			width := m.X + m.W - a.X
			aligned := g.X == a.X && g.Y >= a.Y+a.H
			if len(names) > 0 {
				aligned = g.Y == a.Y && g.X >= m.X+m.W
			}
			if !aligned || a.H < 32 || a.H != m.H || a.H != g.H || a.Y != m.Y || math.Abs(float64(width-g.W)) > .5 {
				t.Errorf("files=%d text scale=%g: add %v, menu %v, new group %v", len(names), scale, a, m, g)
			}
		}
	}
}

func TestSelectionActionsAlignRight(t *testing.T) {
	view, _ := groupTester(t, "notes.txt")
	for _, width := range []int{532, 900} {
		view.SetSize(width, 420)
		enter, _ := view.AccessByRole(ui.RoleButton, "选择")
		clickGroupControl(t, view, "选择")
		right := enter.Bounds.X
		for _, label := range []string{"删除选中", "移出分组", "加入分组", "新建分组", "全选文件"} {
			item, ok := view.Access(label)
			b := item.Bounds
			if !ok || item.Offscreen || b.X < 0 || math.Abs(float64(right-b.X-b.W-8)) > .5 {
				t.Fatalf("width %d: %s at %v should sit 8 units before x=%g", width, label, b, right)
			}
			right = b.X
		}
		clickGroupControl(t, view, "取消")
	}
}

func TestSelectionToolbarIconToggle(t *testing.T) {
	view, _ := groupTester(t, "notes.txt")
	for _, dark := range []bool{false, true} {
		view.SetDark(dark)
		enter, ok := view.AccessByRole(ui.RoleButton, "选择")
		if !ok || !enter.Focusable || enter.Description != "选择文件" ||
			math.Abs(float64(enter.Bounds.W-32)) > .5 || enter.Bounds.H != 32 {
			t.Fatalf("selection icon: %+v", enter)
		}
		clickGroupControl(t, view, "选择")
		exit, ok := view.AccessByRole(ui.RoleButton, "取消")
		if !ok || !exit.Focused || exit.Description != "取消选择" ||
			math.Abs(float64(exit.Bounds.X-enter.Bounds.X)) > .5 || math.Abs(float64(exit.Bounds.W-32)) > .5 ||
			exit.Bounds.Y != enter.Bounds.Y || exit.Bounds.H != enter.Bounds.H {
			t.Fatalf("selection toggle moved or lost focus: %+v, %+v", enter, exit)
		}
		view.Key(0, ui.KeySpace)
		if !view.Focused("选择") {
			t.Fatal("Space did not return to the selection button")
		}
		clickGroupControl(t, view, "选择")
		clickGroupControl(t, view, "选择 notes.txt")
		clickGroupControl(t, view, "取消")
		clickGroupControl(t, view, "选择")
		if !view.HasText("已选 0 项") {
			t.Fatalf("cancel retained selected files: %v", view.Texts())
		}
		clickGroupControl(t, view, "取消")
	}
}

func TestOfflineGroupLifecycle(t *testing.T) {
	view, store := groupTester(t)
	click := func(name string) { t.Helper(); clickGroupControl(t, view, name) }
	click("新建分组")
	view.Type("   ")
	if create, ok := view.Access("创建分组"); !ok || !create.Disabled {
		t.Fatal("blank name was accepted")
	}
	view.Type("工作")
	view.Key(0, ui.KeyEnter)
	if groups := store.Catalog().Groups; len(groups) != 1 || groups[0].Name != "工作" || !view.HasText("0 个文件") {
		t.Fatalf("empty group: %+v, %v", groups, view.Texts())
	}
	click("工作 的更多操作")
	if remove, ok := view.AccessByRole(ui.RoleMenuItem, "删除全部"); !ok || !remove.Disabled {
		t.Fatal("empty group should disable bulk removal")
	}
	click("重命名分组")
	view.Key(ui.Cmd, ui.KeyA)
	view.Type("资料")
	click("保存名称")
	click("资料 的更多操作")
	click("解散分组")
	click("取消")
	if len(store.Catalog().Groups) != 1 {
		t.Fatal("cancel dissolved the group")
	}
	click("资料 的更多操作")
	click("解散分组")
	click("确认解散")
	if len(store.Catalog().Groups) != 0 || !view.HasText("启动服务后可添加文件") {
		t.Fatalf("empty state after dissolution: %v", view.Texts())
	}
}

func TestSelectionCreatesAndMovesExistingFiles(t *testing.T) {
	view, store := groupTester(t, "a.txt", "b.txt", "c.txt")
	click := func(name string) { t.Helper(); clickGroupControl(t, view, name) }
	click("选择")
	click("选择 a.txt")
	click("选择 b.txt")
	click("新建分组")
	click("选取 c.txt")
	click("取消")
	if !view.HasText("已选 2 项") {
		t.Fatalf("cancel changed selection: %v", view.Texts())
	}
	click("新建分组")
	view.Type("资料")
	click("创建分组")
	catalog := store.Catalog()
	if len(catalog.Groups) != 1 || len(catalog.Files) != 3 || catalog.Files[0].Membership.GroupID != catalog.Groups[0].ID ||
		catalog.Files[1].Membership.GroupID != catalog.Groups[0].ID || catalog.Files[2].Membership.GroupID != "" {
		t.Fatalf("selection created wrong members: %+v", catalog)
	}
	click("分组 资料")
	if view.HasText("a.txt") || !view.HasText("c.txt") {
		t.Fatalf("collapsed group: %v", view.Texts())
	}
	click("选择")
	click("全选分组 资料")
	click("移出分组")
	if !view.HasText("0 个文件") || len(store.Files()) != 3 || !view.HasText("a.txt") {
		t.Fatalf("ungroup removed rows or empty group: %+v, %v", store.Catalog(), view.Texts())
	}
	click("资料 的更多操作")
	click("加入文件")
	click("选取 b.txt")
	click("确认加入")
	if !view.HasText("b.txt") || store.Files()[1].Membership.GroupID != catalog.Groups[0].ID {
		t.Fatalf("add did not reveal group: %v", view.Texts())
	}
	click("a.txt 的更多操作")
	click("加入分组")
	click("资料")
	click("确认移动")
	if store.Files()[0].Membership.GroupID != catalog.Groups[0].ID {
		t.Fatal("move did not assign a.txt")
	}
	click("a.txt 的更多操作")
	click("移出分组")
	if store.Files()[0].Membership.GroupID != "" || len(store.Files()) != 3 {
		t.Fatal("row move out removed file")
	}
	click("资料 的更多操作")
	click("解散分组")
	click("确认解散")
	if len(store.Catalog().Groups) != 0 || len(store.Files()) != 3 || store.Files()[1].Membership.GroupID != "" {
		t.Fatalf("dissolve left members or removed files: %+v", store.Catalog())
	}
}

func TestGroupPickerAndStaleSelection(t *testing.T) {
	view, store := groupTester(t, "one.txt", "two.txt")
	click := func(name string) { t.Helper(); clickGroupControl(t, view, name) }
	click("新建分组")
	view.Type("一组")
	click("选取 one.txt")
	click("创建分组")
	first := store.Catalog().Groups[0]
	second, err := store.CreateGroup("二组", nil)
	if err != nil {
		t.Fatal(err)
	}
	view.Frame()
	click("one.txt 的更多操作")
	click("移至其他分组")
	click("二组")
	click("确认移动")
	if got := store.Files()[0].Membership.GroupID; got != second.ID {
		t.Fatalf("moved to %q", got)
	}
	click("选择")
	click("全选文件")
	click("加入分组")
	click("一组")
	if err := store.MoveFiles(store.Files()[1:], first.ID); err != nil {
		t.Fatal(err)
	}
	click("确认移动")
	if rows := store.Files(); rows[0].Membership.GroupID != second.ID || !view.HasText("选择目标分组") {
		t.Fatalf("stale edit partially applied: %+v %v", rows, view.Texts())
	}
	view.Key(0, ui.KeyEscape)
	click("取消")
}

func TestGroupHeaderAtMinimumWidth(t *testing.T) {
	view, store := groupTester(t, "long-file.zip")
	name := strings.Repeat("项目资料", 30)
	if _, err := store.CreateGroup(name, store.Files()); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	for _, dark := range []bool{false, true} {
		view.SetDark(dark)
		header, ok := view.Access("分组 " + name)
		badge, hasBadge := view.AccessByRole(ui.RoleMenuButton, "共享分组 "+name)
		menu, hasMenu := view.Access(name + " 的更多操作")
		if !ok || !hasBadge || !hasMenu || badge.Bounds.W <= 0 ||
			header.Bounds.X+header.Bounds.W > badge.Bounds.X || badge.Bounds.X+badge.Bounds.W > menu.Bounds.X ||
			menu.Bounds.X+menu.Bounds.W > 532 {
			t.Fatalf("header controls overlap: %+v %+v %+v", header.Bounds, badge.Bounds, menu.Bounds)
		}
	}
	clickGroupControl(t, view, "分组 "+name)
	view.Key(0, ui.KeySpace)
	if !view.HasText("long-file.zip") {
		t.Fatalf("keyboard did not expand the group: %v", view.Texts())
	}
}
