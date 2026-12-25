package sharing

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
)

func enableManualOrder(t *testing.T, store *history.Store) {
	t.Helper()
	if err := store.SetManualOrder(true); err != nil {
		t.Fatal(err)
	}
	if !store.Catalog().ManualOrder {
		t.Fatal("manual ordering was not enabled")
	}
}

func manualCardPoint(t *testing.T, view *ui.Tester, title string, lower bool) (float32, float32) {
	t.Helper()
	if lower {
		return dragSourcePoint(t, view, title)
	}
	b := dragBounds(t, view, title)
	return b.X + b.W/2, b.Y + b.H/2
}

func assertManualUIOrder(t *testing.T, view *ui.Tester, names ...string) {
	t.Helper()
	var previous float32
	for i, name := range names {
		y := dragBounds(t, view, "查看 "+name+" 的详情").Y
		if i > 0 && y <= previous {
			t.Fatalf("manual card order is not %v: %q at y=%g after y=%g", names, name, y, previous)
		}
		previous = y
	}
}

func TestManualDragUngroupedListUsesBothCardHalves(t *testing.T) {
	v, store := offlineDragView(t, "a.txt", "b.txt", "c.txt")
	enableManualOrder(t, store)
	view := folderTester(v, 600, 520)
	assertManualUIOrder(t, view, "a.txt", "b.txt", "c.txt")

	x, y := manualCardPoint(t, view, "查看 c.txt 的详情", true)
	dragToPoint(t, view, "查看 a.txt 的详情", x, y)
	assertManualUIOrder(t, view, "b.txt", "c.txt", "a.txt")
	if !view.HasText("撤销") {
		t.Fatal("manual reorder did not expose undo")
	}

	x, y = manualCardPoint(t, view, "查看 b.txt 的详情", false)
	dragToPoint(t, view, "查看 a.txt 的详情", x, y)
	assertManualUIOrder(t, view, "a.txt", "b.txt", "c.txt")
}

func TestManualDragSelfAndEscapeAreNoops(t *testing.T) {
	v, store := offlineDragView(t, "a.txt", "b.txt")
	enableManualOrder(t, store)
	view := folderTester(v, 600, 460)
	before := store.Revision()
	x, y := manualCardPoint(t, view, "查看 a.txt 的详情", true)
	dragToPoint(t, view, "查看 a.txt 的详情", x, y)
	if store.Revision() != before || view.HasText("撤销") {
		t.Fatalf("dropping a file on itself changed manual order: revision=%d texts=%v", store.Revision(), view.Texts())
	}

	before = store.Revision()
	x, y = dragSourcePoint(t, view, "查看 a.txt 的详情")
	view.Press(x, y)
	view.Move(x+20, y+4)
	targetX, targetY := manualCardPoint(t, view, "查看 b.txt 的详情", false)
	view.Move(targetX, targetY)
	view.Key(0, ui.KeyEscape)
	view.Release(targetX, targetY)
	view.Frame()
	if store.Revision() != before || view.HasText("撤销") {
		t.Fatalf("Escape changed manual order: revision=%d texts=%v", store.Revision(), view.Texts())
	}
	assertManualUIOrder(t, view, "a.txt", "b.txt")
}

func TestManualDragSelectedFilesMovesInDisplayOrderAndUndo(t *testing.T) {
	v, store := offlineDragView(t, "a.txt", "b.txt", "c.txt")
	groupA := offlineGroup(t, store, "A", "b.txt")
	groupB := offlineGroup(t, store, "B", "a.txt")
	target := offlineGroup(t, store, "C", "c.txt")
	enableManualOrder(t, store)
	view := folderTester(v, 640, 560)
	clickGroupControl(t, view, "选择")
	for _, name := range []string{"a.txt", "b.txt"} {
		clickGroupControl(t, view, "选择 "+name)
	}
	if !view.HasText("已选 2 项") {
		t.Fatalf("selection count missing before manual drag: %v", view.Texts())
	}
	clickGroupControl(t, view, "分组 B")
	dragLabel(t, view, "切换选择 b.txt", "切换选择 c.txt")
	if v.selected != nil || !view.HasText("撤销") {
		t.Fatalf("manual selection drag did not finish: selected=%v texts=%v", v.selected, view.Texts())
	}
	if got := offlineMembership(t, store, "a.txt"); got.GroupID != target.ID {
		t.Fatalf("a.txt did not join the target group: %+v", got)
	}
	if got := offlineMembership(t, store, "b.txt"); got.GroupID != target.ID {
		t.Fatalf("b.txt did not join the target group: %+v", got)
	}
	if got := offlineMembership(t, store, "c.txt"); got.GroupID != target.ID {
		t.Fatalf("existing target member moved away: %+v", got)
	}
	assertManualUIOrder(t, view, "b.txt", "a.txt", "c.txt")

	clickGroupControl(t, view, "撤销")
	if offlineMembership(t, store, "b.txt").GroupID != groupA.ID || offlineMembership(t, store, "a.txt").GroupID != groupB.ID || !v.collapsed[groupB.ID] {
		t.Fatal("undo did not restore the selected files' groups")
	}
	if offlineMembership(t, store, "c.txt").GroupID != target.ID {
		t.Fatal("undo changed the existing target member")
	}
}

func TestManualDragNonAdjacentFilesMovesOneBlock(t *testing.T) {
	v, store := offlineDragView(t, "a", "b", "c", "d")
	offlineGroup(t, store, "资料", "a", "b", "c", "d")
	enableManualOrder(t, store)
	view := folderTester(v, 532, 500)
	for _, label := range []string{"选择", "选择 c", "选择 a"} {
		clickGroupControl(t, view, label)
	}
	before := store.Revision()
	x, y := dragSourcePoint(t, view, "切换选择 d")
	dragToPoint(t, view, "切换选择 c", x, y)
	if store.Revision() != before+1 || v.selected != nil {
		t.Fatal("expected one edit and an exit from selection mode")
	}
	assertManualUIOrder(t, view, "b", "d", "a", "c")
	clickGroupControl(t, view, "撤销")
	assertManualUIOrder(t, view, "a", "b", "c", "d")
}

func TestManualDragCrossSectionInsertsAtCardEdge(t *testing.T) {
	for _, tc := range []struct {
		from, to string
		lower    bool
		order    []string
	}{
		{"a", "c", false, []string{"b", "a", "c", "d"}},
		{"a", "c", true, []string{"b", "c", "a", "d"}},
		{"c", "a", false, []string{"c", "a", "b", "d"}},
		{"c", "a", true, []string{"a", "c", "b", "d"}},
	} {
		t.Run(fmt.Sprintf("%s to %s lower=%t", tc.from, tc.to, tc.lower), func(t *testing.T) {
			v, store := offlineDragView(t, "a", "b", "c", "d")
			offlineGroup(t, store, "资料", "a", "b")
			enableManualOrder(t, store)
			view := folderTester(v, 532, 540)
			x, y := manualCardPoint(t, view, "查看 "+tc.to+" 的详情", tc.lower)
			// A quick drag can release at the destination without a hover frame.
			view.Press(dragSourcePoint(t, view, "查看 "+tc.from+" 的详情"))
			view.Release(x, y)
			view.Frame()
			assertManualUIOrder(t, view, tc.order...)
			if offlineMembership(t, store, tc.from).GroupID != offlineMembership(t, store, tc.to).GroupID {
				t.Fatal("the file did not join the destination section")
			}
		})
	}
}

func TestManualDragUsesReleaseEdgeAfterScrolling(t *testing.T) {
	names := make([]string, 18)
	for i := range names {
		names[i] = fmt.Sprintf("f-%02d", i)
	}
	v, store := offlineDragView(t, names...)
	enableManualOrder(t, store)
	view := folderTester(v, 532, 300)
	list := dragBounds(t, view, "共享文件列表")
	view.Press(dragSourcePoint(t, view, "查看 f-00 的详情"))
	view.Move(80, list.Y+list.H-3)
	view.Advance(4 * time.Second)
	if item, ok := view.Access("查看 f-00 的详情"); ok && !item.Offscreen {
		t.Fatal("source did not leave the viewport")
	}
	view.Move(manualCardPoint(t, view, "查看 f-16 的详情", false))
	if !view.HasText("放在「f-16」前面") {
		t.Fatalf("missing insertion preview after scrolling: %v", view.Texts())
	}
	view.Release(dragSourcePoint(t, view, "查看 f-16 的详情"))
	view.Frame()
	files := store.Catalog().Files
	if files[15].File.Name != "f-16" || files[16].File.Name != "f-00" || files[17].File.Name != "f-17" {
		t.Fatalf("release should win over hover: %s, %s, %s", files[15].File.Name, files[16].File.Name, files[17].File.Name)
	}
}

func TestManualDragPublishedSameGroupReordersWithoutConfirmation(t *testing.T) {
	v, files := liveGroup(t)
	store := v.History
	enableManualOrder(t, store)
	view := folderTester(v, 600, 460)
	group := store.Catalog().Groups[0]
	x, y := manualCardPoint(t, view, "查看 b.txt 的详情", true)
	dragToPoint(t, view, "查看 a.txt 的详情", x, y)
	if v.groupEdit.open || view.HasText("确认移动") || !view.HasText("撤销") {
		t.Fatalf("same-group published reorder opened access confirmation: %v", view.Texts())
	}
	for _, file := range files {
		if got := offlineMembership(t, store, file.Name); got.GroupID != group.ID {
			t.Fatalf("same-group reorder changed membership for %q: %+v", file.Name, got)
		}
	}
	assertManualUIOrder(t, view, "b.txt", "a.txt")

	clickGroupControl(t, view, "撤销")
	if v.groupEdit.open || view.HasText("确认撤销") {
		t.Fatalf("pure reorder undo opened access confirmation: %v", view.Texts())
	}
	assertManualUIOrder(t, view, "a.txt", "b.txt")
}

func TestManualDragPublishedCrossGroupConfirmsAndUndoRestores(t *testing.T) {
	v, files := liveGroup(t)
	store := v.History
	target, err := store.CreateGroup("目标", nil)
	if err != nil {
		t.Fatal(err)
	}
	enableManualOrder(t, store)
	view := folderTester(v, 600, 460)
	original, ok := store.Lookup(files[0].Path)
	if !ok {
		t.Fatal("missing original published file")
	}
	dragLabel(t, view, "查看 a.txt 的详情", "分组 "+target.Name)
	pending, _ := store.Lookup(files[0].Path)
	if !v.groupEdit.open || !view.HasText("确认移动") || pending.Membership != original.Membership {
		t.Fatalf("cross-group published drag skipped confirmation: %v", view.Texts())
	}
	clickGroupControl(t, view, "确认移动")
	moved, _ := store.Lookup(files[0].Path)
	if moved.Membership.GroupID != target.ID || moved.Membership.EntryKey == original.Membership.EntryKey {
		t.Fatalf("cross-group move did not update membership: %+v", moved)
	}

	clickGroupControl(t, view, "撤销")
	if !view.HasText("确认撤销") {
		t.Fatal("cross-group undo did not require access confirmation")
	}
	clickGroupControl(t, view, "确认撤销")
	restored, _ := store.Lookup(files[0].Path)
	if restored.Membership.GroupID != original.Membership.GroupID || restored.Membership.EntryKey == moved.Membership.EntryKey {
		t.Fatalf("cross-group undo did not restore the original group: %+v", restored)
	}
}

func TestManualModeKeepsExternalGroupDropTarget(t *testing.T) {
	v, files := liveGroup(t)
	store := v.History
	enableManualOrder(t, store)
	group := store.Catalog().Groups[0]
	view := folderTester(v, 600, 460)
	target := dragBounds(t, view, "查看 b.txt 的详情")
	x, y := target.X+target.W/2, target.Y+target.H/2
	if !view.DragFiles(x, y) || !view.HasText("＋ 添加到「资料」") || view.HasText("放在") {
		t.Fatalf("external drag offered a manual position: %v", view.Texts())
	}
	if !view.DropFiles(x, y, files[0].Path) || v.form.target != group {
		t.Fatalf("manual mode lost the external group target: %v", view.Texts())
	}
	clickGroupControl(t, view, "取消添加")
}
