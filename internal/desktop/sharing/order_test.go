package sharing

import (
	"fmt"
	"testing"
	"time"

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

func TestCrossSectionDropOnTheInsertionLine(t *testing.T) {
	for _, dark := range []bool{false, true} {
		v, store := offlineDragView(t, "a", "b", "c")
		group := offlineGroup(t, store, "资料", "a", "b")
		enableManualOrder(t, store)
		view := folderTester(v, 532, 460)
		view.SetDark(dark)
		theme := ui.LightTheme()
		if dark {
			theme = ui.DarkTheme()
		}
		accent := components.ButtonColors(components.Theme(theme), components.TransferAdd).Fill
		header := dragBounds(t, view, "分组 资料")
		b := dragBounds(t, view, "查看 b 的详情")
		tint := func() [2]ui.Color {
			img := view.Image()
			var colors [2]ui.Color
			for i, r := range []ui.Rect{header, b} {
				pixel := img.RGBAAt(components.ListInset+4, int(r.Y+r.H/2))
				colors[i] = ui.RGB(pixel.R, pixel.G, pixel.B)
			}
			return colors
		}
		base := tint()
		beginDrag(t, view, "查看 c 的详情")
		view.Move(header.X+5, header.Y+5)
		appendTint := tint()
		above := ui.Rect{X: 310, Y: b.Y - 22, W: 100, H: 21}
		if uitest.ContainsInk(view, above, accent) || view.HasText("放在") {
			t.Fatal("a header offered an insertion")
		}
		view.Move(b.X+5, b.Y+5)
		insertTint := tint()
		for i := range base {
			if base[i] == insertTint[i] || appendTint[i] == insertTint[i] || base[i] == appendTint[i] {
				t.Fatalf("expected distinct header and insertion highlights on shell %d, dark=%v", i, dark)
			}
		}
		if !uitest.ContainsInk(view, above, accent) || !view.HasText("放在「b」前面") || !view.HasText("移至「资料」") {
			t.Fatalf("missing simultaneous target and position: %v", view.Texts())
		}
		// Release on the actual painted line, outside either card.
		image := view.Image()
		x, y := float32(180), above.Y
		for ; y < b.Y; y++ {
			p := image.RGBAAt(int(x), int(y))
			if p.R == accent.R && p.G == accent.G && p.B == accent.B {
				break
			}
		}
		view.Move(x, y)
		if y >= b.Y || tint() != insertTint || !uitest.ContainsInk(view, above, accent) {
			t.Fatal("the insertion line disappeared over the gap")
		}
		view.Release(x, y)
		view.Frame()
		assertManualUIOrder(t, view, "a", "c", "b")
		if offlineMembership(t, store, "c").GroupID != group.ID || tint() != base {
			t.Fatal("dropping on the line lost the group or left it highlighted")
		}
	}
}

func TestCrossSectionReleaseAfterEdgeScrolling(t *testing.T) {
	names := make([]string, 18)
	for i := range names {
		names[i] = fmt.Sprintf("f-%02d", i)
	}
	v, store := offlineDragView(t, names...)
	offlineGroup(t, store, "A", names[0])
	target := offlineGroup(t, store, "B", names[1:]...)
	enableManualOrder(t, store)
	view := folderTester(v, 532, 320)
	list := dragBounds(t, view, "共享文件列表")
	beginDrag(t, view, "查看 f-00 的详情")
	view.Move(80, list.Y+list.H-3)
	view.Advance(4 * time.Second)
	if header, ok := view.Access("分组 B"); ok && !header.Offscreen {
		t.Fatal("the destination header should have scrolled away")
	}
	view.Move(manualCardPoint(t, view, "查看 f-16 的详情", false))
	if !view.HasText("放在「f-16」前面") {
		t.Fatalf("missing edge after scrolling: %v", view.Texts())
	}
	view.Release(manualCardPoint(t, view, "查看 f-16 的详情", true))
	view.Frame()
	files := store.Catalog().Files
	if files[16].Membership.GroupID != target.ID || files[16].File.Name != names[0] || files[17].File.Name != names[17] {
		t.Fatalf("release did not insert after f-16 in B: %v", files[16].File.Name)
	}
}

func TestLooseInsertionDoesNotHighlightTheWholeListOrAffectToolbarDrop(t *testing.T) {
	v, store := offlineDragView(t, "a", "b", "c")
	offlineGroup(t, store, "资料", "a")
	enableManualOrder(t, store)
	view := folderTester(v, 532, 480)
	beginDrag(t, view, "查看 a 的详情")
	out, ok := view.Find("移出分组")
	if !ok {
		t.Fatal("missing fixed ungroup target")
	}
	list := dragBounds(t, view, "共享文件列表")
	b := dragBounds(t, view, "查看 b 的详情")
	before := view.Image()
	view.Move(b.X+5, b.Y+5)
	after := view.Image()
	if !view.HasText("放在「b」前面") || !view.HasText("移出 1 个文件") {
		t.Fatalf("missing precise ungroup hint: %v", view.Texts())
	}
	for _, p := range []ui.Point{{X: 2, Y: list.Y + 10}, {X: out.X - 4, Y: out.Y + 4}} {
		if before.RGBAAt(int(p.X), int(p.Y)) != after.RGBAAt(int(p.X), int(p.Y)) {
			t.Fatalf("precise ungrouping highlighted another drop surface at %v", p)
		}
	}
	view.Release(out.X+4, out.Y+4)
	view.Frame()
	requireOfflineUngrouped(t, store, "a")
	assertManualUIOrder(t, view, "b", "c", "a")
}
