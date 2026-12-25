package sharing

import (
	"testing"

	"hakolink/internal/history"
)

func TestManualCrossSectionHeadersAppend(t *testing.T) {
	v, store := offlineDragView(t, "a", "b", "c", "d", "e")
	offlineGroup(t, store, "资料", "a", "b")
	target := offlineGroup(t, store, "目标", "c", "d")
	enableManualOrder(t, store)
	view := folderTester(v, 532, 560)

	dragLabel(t, view, "查看 a 的详情", "分组 "+target.Name)
	assertManualUIOrder(t, view, "c", "d", "a")
	if got := offlineMembership(t, store, "a"); got.GroupID != target.ID {
		t.Fatalf("group-heading drop did not join the target: %+v", got)
	}

	dragText(t, view, "查看 c 的详情", "未分组 · 1")
	assertManualUIOrder(t, view, "e", "c")
	requireOfflineUngrouped(t, store, "c")
}

func TestNameOrderCrossSectionStillAppendsOverCard(t *testing.T) {
	v, store := offlineDragView(t, "a", "b", "c")
	offlineGroup(t, store, "资料", "b", "c")
	enableManualOrder(t, store)
	if err := store.SetManualOrder(false); err != nil {
		t.Fatal(err)
	}
	view := folderTester(v, 532, 480)
	beginDrag(t, view, "查看 a 的详情")
	x, y := manualCardPoint(t, view, "查看 b 的详情", false)
	view.Move(x, y)
	if view.HasText("放在") {
		t.Fatal("name order offered a manual position")
	}
	view.Release(x, y)
	view.Frame()
	assertManualUIOrder(t, view, "a", "b", "c")
	enableManualOrder(t, store)
	view.Frame()
	assertManualUIOrder(t, view, "b", "c", "a")
}

func TestManualCrossSectionSelectionMovesOnlyOutsideMembersInDisplayOrder(t *testing.T) {
	v, store := offlineDragView(t, "a", "b", "c", "d", "e")
	offlineGroup(t, store, "源", "a", "b")
	target := offlineGroup(t, store, "目标", "c", "d")
	enableManualOrder(t, store)
	view := folderTester(v, 640, 560)
	clickGroupControl(t, view, "选择")
	for _, name := range []string{"e", "b", "c", "a"} {
		clickGroupControl(t, view, "选择 "+name)
	}
	if !view.HasText("已选 4 项") {
		t.Fatalf("selection count missing: %v", view.Texts())
	}
	clickGroupControl(t, view, "分组 源")
	if heading, ok := view.Access("分组 源"); !ok || heading.Expanded {
		t.Fatalf("selected source group did not fold: %+v", heading)
	}

	unchanged := map[string]history.Membership{
		"c": offlineMembership(t, store, "c"),
		"d": offlineMembership(t, store, "d"),
	}
	before := store.Revision()
	// Drop on the upper half of d so the incoming block lands between the
	// existing target members c and d.
	x, y := manualCardPoint(t, view, "切换选择 d", false)
	dragToPoint(t, view, "切换选择 e", x, y)
	if store.Revision() != before+1 || v.selected != nil {
		t.Fatalf("mixed cross-section drag did not finish: revision=%d selected=%v texts=%v", store.Revision(), v.selected, view.Texts())
	}
	for _, name := range []string{"a", "b", "e"} {
		if got := offlineMembership(t, store, name); got.GroupID != target.ID {
			t.Fatalf("outside member %q did not join the target: %+v", name, got)
		}
	}
	for name, membership := range unchanged {
		if got := offlineMembership(t, store, name); got != membership {
			t.Fatalf("existing target member %q was rewritten: before=%+v after=%+v", name, membership, got)
		}
	}
	assertManualUIOrder(t, view, "c", "a", "b", "e", "d")
}

func TestManualCrossSectionDropOnSelectedCardIsNoop(t *testing.T) {
	v, store := offlineDragView(t, "a", "b", "c", "d")
	offlineGroup(t, store, "源", "a")
	offlineGroup(t, store, "目标", "c", "d")
	enableManualOrder(t, store)
	view := folderTester(v, 640, 520)
	clickGroupControl(t, view, "选择")
	clickGroupControl(t, view, "选择 a")
	clickGroupControl(t, view, "选择 c")
	before := store.Revision()
	aBefore, cBefore := offlineMembership(t, store, "a"), offlineMembership(t, store, "c")
	x, y := manualCardPoint(t, view, "切换选择 c", true)
	dragToPoint(t, view, "切换选择 a", x, y)
	if store.Revision() != before || view.HasText("撤销") || len(v.selected) != 2 {
		t.Fatalf("dropping on a selected card changed the selection or catalog: revision=%d selected=%v texts=%v", store.Revision(), v.selected, view.Texts())
	}
	if got := offlineMembership(t, store, "a"); got != aBefore {
		t.Fatalf("selected source changed after a no-op drop: before=%+v after=%+v", aBefore, got)
	}
	if got := offlineMembership(t, store, "c"); got != cBefore {
		t.Fatalf("selected target changed after a no-op drop: before=%+v after=%+v", cBefore, got)
	}
}

func manualLiveCrossSection(t *testing.T) (View, history.Group, string) {
	t.Helper()
	v, files := liveGroup(t)
	row, ok := v.History.Lookup(files[1].Path)
	if !ok {
		t.Fatal("missing live neighbor")
	}
	target, err := v.History.CreateGroup("目标", []history.Summary{row})
	if err != nil {
		t.Fatal(err)
	}
	enableManualOrder(t, v.History)
	return v, target, row.File.Path
}

func TestManualLiveCrossSectionPlacementKeepsConfirmationAndUndo(t *testing.T) {
	v, target, _ := manualLiveCrossSection(t)
	view := folderTester(v, 600, 500)
	original := offlineMembership(t, v.History, "a.txt")

	dragWithHint := func(lower bool, side string) {
		t.Helper()
		targetX, targetY := manualCardPoint(t, view, "查看 b.txt 的详情", lower)
		beginDrag(t, view, "查看 a.txt 的详情")
		view.Move(targetX, targetY)
		view.Frame()
		if !view.HasText("放在「b.txt」" + side) {
			t.Fatalf("missing %s-edge preview: %v", side, view.Texts())
		}
		view.Release(targetX, targetY)
		view.Frame()
		if !v.groupEdit.open || !view.HasText("确认移动") || !view.HasText("放在「b.txt」"+side) || !view.Focused("取消") {
			t.Fatalf("cross-section access prompt lost the %s edge: %v", side, view.Texts())
		}
	}

	before := v.History.Revision()
	dragWithHint(true, "后面")
	clickGroupControl(t, view, "取消")
	if v.groupEdit.open || v.History.Revision() != before || offlineMembership(t, v.History, "a.txt") != original {
		t.Fatalf("cancelling precise cross-section move changed state: revision=%d texts=%v", v.History.Revision(), view.Texts())
	}

	dragWithHint(false, "前面")
	clickGroupControl(t, view, "确认移动")
	moved := offlineMembership(t, v.History, "a.txt")
	if moved.GroupID != target.ID || moved.EntryKey == original.EntryKey {
		t.Fatalf("confirmed precise move did not replace membership: %+v", moved)
	}
	assertManualUIOrder(t, view, "a.txt", "b.txt")

	clickGroupControl(t, view, "撤销")
	if !view.HasText("确认撤销") || !view.Focused("取消") {
		t.Fatalf("precise move undo did not require confirmation: %v", view.Texts())
	}
	clickGroupControl(t, view, "确认撤销")
	if got := offlineMembership(t, v.History, "a.txt"); got.GroupID != original.GroupID || got.EntryKey == moved.EntryKey || got.EntryKey == original.EntryKey {
		t.Fatalf("undo did not restore the original group: %+v", got)
	}
}

func TestManualLiveCrossSectionConfirmationRejectsChangedNeighbor(t *testing.T) {
	v, _, path := manualLiveCrossSection(t)
	view := folderTester(v, 600, 500)
	original := offlineMembership(t, v.History, "a.txt")
	x, y := manualCardPoint(t, view, "查看 b.txt 的详情", true)
	dragToPoint(t, view, "查看 a.txt 的详情", x, y)
	if !v.groupEdit.open || !view.HasText("确认移动") {
		t.Fatalf("missing precise access confirmation: %v", view.Texts())
	}

	currentNeighbor, ok := v.History.Lookup(path)
	if !ok {
		t.Fatal("missing current neighbor")
	}
	if err := v.History.MoveFiles([]history.Summary{currentNeighbor}, ""); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	clickGroupControl(t, view, "确认移动")
	if !v.groupEdit.open || v.groupEdit.issue == "" || view.HasText("撤销") {
		t.Fatalf("changed insertion neighbor was accepted: issue=%q texts=%v", v.groupEdit.issue, view.Texts())
	}
	if got := offlineMembership(t, v.History, "a.txt"); got != original {
		t.Fatalf("stale precise move changed the source: before=%+v after=%+v", original, got)
	}
}
