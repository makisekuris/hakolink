package sharing

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/uitest"
)

func TestFileOrderMenuAndKeyboardMoves(t *testing.T) {
	v, store := offlineDragView(t, "b.txt", "a.txt", "c.txt")
	offlineGroup(t, store, "资料", "a.txt", "b.txt")
	view := folderTester(v, 532, 460)
	click := func(label string) { t.Helper(); clickGroupControl(t, view, label) }
	mode := func(label string) {
		t.Helper()
		click("文件排序")
		item, ok := view.AccessByRole(ui.RoleMenuItemRadio, label)
		if !ok || item.Offscreen || item.Disabled {
			t.Fatalf("missing %s: %v", label, view.Texts())
		}
		view.ClickAt(item.Bounds.X+5, item.Bounds.Y+item.Bounds.H/2)
		if !view.HasText(label) || store.Catalog().ManualOrder != (label == "手动排序") {
			t.Fatalf("mode did not change to %s: %v", label, view.Texts())
		}
	}
	if !view.HasText("按名称") {
		t.Fatal("expected name order by default")
	}
	click("a.txt 的更多操作")
	if view.HasText("下移一位") {
		t.Fatal("name order offered a manual move")
	}
	view.Key(0, ui.KeyEscape)
	mode("手动排序")
	click("b.txt 的更多操作")
	if down, ok := view.AccessByRole(ui.RoleMenuItem, "下移一位"); !ok || !down.Disabled {
		t.Fatal("the last member could move into the next section")
	}
	view.Key(0, ui.KeyHome)
	view.Key(0, ui.KeyEnter)
	assertManualUIOrder(t, view, "b.txt", "a.txt", "c.txt")
	click("撤销")
	assertManualUIOrder(t, view, "a.txt", "b.txt", "c.txt")
	click("a.txt 的更多操作")
	click("下移一位")
	assertManualUIOrder(t, view, "b.txt", "a.txt", "c.txt")
	mode("按名称")
	assertManualUIOrder(t, view, "a.txt", "b.txt", "c.txt")
	mode("手动排序")
	assertManualUIOrder(t, view, "b.txt", "a.txt", "c.txt")
}

func TestInsertionLineTracksTheCardEdgeAndClearsOnCancel(t *testing.T) {
	v, store := offlineDragView(t, "a", "b", "c", "d")
	offlineGroup(t, store, "资料", "a", "b", "c", "d")
	enableManualOrder(t, store)
	view := folderTester(v, 532, 490)
	for _, theme := range []*ui.Theme{components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme())} {
		view.SetDark(theme.Dark)
		accent := components.ButtonColors(theme, components.TransferAdd).Fill
		b := dragBounds(t, view, "查看 b 的详情")
		c := dragBounds(t, view, "查看 c 的详情")
		above := ui.Rect{X: 310, Y: b.Y - 22, W: 100, H: 21}
		below := above
		below.Y += c.Y - b.Y
		check := func(before, after bool) {
			t.Helper()
			if uitest.ContainsInk(view, above, accent) != before || uitest.ContainsInk(view, below, accent) != after {
				t.Fatalf("wrong insertion line around b, want above=%t below=%t dark=%t: %v", before, after, theme.Dark, view.Texts())
			}
			if dragBounds(t, view, "查看 b 的详情") != b || dragBounds(t, view, "查看 c 的详情") != c {
				t.Fatal("the line shifted the drop target")
			}
		}
		check(false, false)
		x, y := dragSourcePoint(t, view, "查看 d 的详情")
		view.Press(x, y)
		view.Move(b.X+5, b.Y+5)
		check(true, false)
		view.Move(dragSourcePoint(t, view, "查看 b 的详情"))
		check(false, true)
		view.Move(dragSourcePoint(t, view, "查看 c 的详情"))
		if !view.HasText("当前位置不变") {
			t.Fatalf("dropping d after c should be a no-op: %v", view.Texts())
		}
		check(false, false)
		view.Move(b.X+5, b.Y+5)
		view.Key(0, ui.KeyEscape)
		view.Release(b.X+5, b.Y+5)
		check(false, false)
	}
}
