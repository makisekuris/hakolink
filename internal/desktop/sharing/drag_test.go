package sharing

import (
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func offlineDragView(t *testing.T, names ...string) (View, *history.Store) {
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
	v := View{
		Panel:   &Panel{},
		History: store,
		Server:  func() *share.Server { return nil },
		Report:  func(title, detail string) { t.Fatalf("%s: %s", title, detail) },
	}
	return v, store
}

func offlineGroup(t *testing.T, store *history.Store, name string, members ...string) history.Group {
	t.Helper()
	rows := store.Catalog().Files
	selected := make([]history.Summary, 0, len(members))
	for _, member := range members {
		for _, row := range rows {
			if row.File.Name == member {
				selected = append(selected, row)
				break
			}
		}
	}
	if len(selected) != len(members) {
		t.Fatalf("missing group member in %q: want %v, got %+v", name, members, rows)
	}
	group, err := store.CreateGroup(name, selected)
	if err != nil {
		t.Fatal(err)
	}
	return group
}

func offlineMembership(t *testing.T, store *history.Store, name string) history.Membership {
	t.Helper()
	for _, row := range store.Catalog().Files {
		if row.File.Name == name {
			return row.Membership
		}
	}
	t.Fatalf("missing file %q", name)
	return history.Membership{}
}

func requireOfflineUngrouped(t *testing.T, store *history.Store, name string) {
	t.Helper()
	if got := offlineMembership(t, store, name); got != (history.Membership{}) {
		t.Fatalf("file %q remains in a group: %+v", name, got)
	}
}

func dragBounds(t *testing.T, view *ui.Tester, label string) ui.Rect {
	t.Helper()
	item, ok := view.Access(label)
	if !ok || item.Offscreen || item.Disabled {
		t.Fatalf("drag source/target %q unavailable: %+v, texts=%v", label, item, view.Texts())
	}
	return item.Bounds
}

// Start on the file size just below the clickable name.
func dragSourcePoint(t *testing.T, view *ui.Tester, title string) (float32, float32) {
	t.Helper()
	b := dragBounds(t, view, title)
	return b.X + 8, b.Y + b.H + 10
}

func dragLabel(t *testing.T, view *ui.Tester, from, to string) {
	t.Helper()
	x, y := dragSourcePoint(t, view, from)
	dragTo(view, x, y, dragBounds(t, view, to))
}

func dragControl(t *testing.T, view *ui.Tester, from, to string) {
	t.Helper()
	source := dragBounds(t, view, from)
	dragTo(view, source.X+source.W/2, source.Y+source.H/2, dragBounds(t, view, to))
}

func dragTo(view *ui.Tester, x, y float32, target ui.Rect) {
	dragPoint(view, x, y, target.X+target.W/2, target.Y+target.H/2)
}

func dragPoint(view *ui.Tester, sourceX, sourceY, targetX, targetY float32) {
	view.Press(sourceX, sourceY)
	view.Move(sourceX+20, sourceY+4)
	view.Move(targetX, targetY)
	view.Release(targetX, targetY)
	view.Frame()
}

func dragToPoint(t *testing.T, view *ui.Tester, from string, x, y float32) {
	t.Helper()
	sourceX, sourceY := dragSourcePoint(t, view, from)
	dragPoint(view, sourceX, sourceY, x, y)
}

func beginDrag(t *testing.T, view *ui.Tester, from string) {
	t.Helper()
	x, y := dragSourcePoint(t, view, from)
	view.Press(x, y)
	view.Move(x+20, y+4)
	view.Frame()
}

func dragText(t *testing.T, view *ui.Tester, from, to string) {
	t.Helper()
	target, ok := view.Find(to)
	if !ok {
		t.Fatalf("drop heading %q unavailable: texts=%v", to, view.Texts())
	}
	x, y := dragSourcePoint(t, view, from)
	dragTo(view, x, y, target)
}

func dragEscape(t *testing.T, view *ui.Tester, from, over string) {
	t.Helper()
	target := dragBounds(t, view, over)
	x, y := dragSourcePoint(t, view, from)
	view.Press(x, y)
	view.Move(x+20, y+4)
	view.Move(target.X+target.W/2, target.Y+target.H/2)
	view.Key(0, ui.KeyEscape)
	view.Release(target.X+target.W/2, target.Y+target.H/2)
	view.Frame()
}

func dragToToolbarUngroup(t *testing.T, view *ui.Tester, from string) {
	t.Helper()
	x, y := dragSourcePoint(t, view, from)
	view.Press(x, y)
	view.Move(x+20, y+4)
	view.Frame()
	action, ok := view.Find("移出分组")
	if !ok {
		t.Fatalf("fixed ungroup drop target unavailable during drag: texts=%v", view.Texts())
	}
	x, y = action.X+action.W/2, action.Y+action.H/2
	view.Move(x, y)
	view.Release(x, y)
	view.Frame()
}

func TestOfflineDragDisabledFileToGroupMemberAndUndo(t *testing.T) {
	v, store := offlineDragView(t, "loose.txt", "member.txt")
	group := offlineGroup(t, store, "资料", "member.txt")
	view := folderTester(v, 600, 420)

	dragLabel(t, view, "查看 loose.txt 的详情", "查看 member.txt 的详情")
	if got := offlineMembership(t, store, "loose.txt"); got.GroupID != group.ID {
		t.Fatalf("member-target drop did not join the group: %+v", got)
	}
	if !view.HasText("撤销") {
		t.Fatalf("successful offline move did not expose undo: %v", view.Texts())
	}
	if err := view.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	if got := offlineMembership(t, store, "loose.txt"); got != (history.Membership{}) || !view.HasText("未分组 · 1") {
		t.Fatalf("undo did not restore the ungrouped membership: %+v", got)
	}
}

func TestOfflineDragGroupedFileToBothUngroupTargets(t *testing.T) {
	t.Run("heading", func(t *testing.T) {
		v, store := offlineDragView(t, "grouped.txt", "loose.txt")
		group := offlineGroup(t, store, "资料", "grouped.txt")
		view := folderTester(v, 600, 420)

		dragText(t, view, "查看 grouped.txt 的详情", "未分组 · 1")
		if got := offlineMembership(t, store, "grouped.txt"); got != (history.Membership{}) {
			t.Fatalf("heading drop did not clear membership from %q: %+v", group.Name, got)
		}
		if !view.HasText("未分组 · 2") || !view.HasText("0 个文件") {
			t.Fatalf("ungrouped heading or empty group not rendered after move: %v", view.Texts())
		}
	})

	t.Run("fixed toolbar", func(t *testing.T) {
		v, store := offlineDragView(t, "grouped.txt")
		group := offlineGroup(t, store, "资料", "grouped.txt")
		view := folderTester(v, 600, 420)

		dragToToolbarUngroup(t, view, "查看 grouped.txt 的详情")
		if got := offlineMembership(t, store, "grouped.txt"); got != (history.Membership{}) {
			t.Fatalf("fixed ungroup drop did not clear membership from %q: %+v", group.Name, got)
		}
		if !view.HasText("未分组 · 1") || !view.HasText("0 个文件") {
			t.Fatalf("fixed ungroup drop did not reveal the loose row: %v", view.Texts())
		}
	})
}

func TestOfflineDragToEmptyAndCollapsedGroupPreservesFold(t *testing.T) {
	v, store := offlineDragView(t, "empty-target.txt", "collapsed-target.txt", "into-collapsed.txt")
	empty := offlineGroup(t, store, "空组")
	collapsed := offlineGroup(t, store, "折叠组", "collapsed-target.txt")
	view := folderTester(v, 600, 460)

	dragLabel(t, view, "查看 empty-target.txt 的详情", "分组 "+empty.Name)
	if got := offlineMembership(t, store, "empty-target.txt"); got.GroupID != empty.ID {
		t.Fatalf("empty group did not accept a dropped file: %+v", got)
	}

	if err := view.Click("分组 " + collapsed.Name); err != nil {
		t.Fatal(err)
	}
	heading, ok := view.Access("分组 " + collapsed.Name)
	if !ok || heading.Expanded {
		t.Fatalf("group did not collapse before the drag: %+v", heading)
	}
	dragLabel(t, view, "查看 into-collapsed.txt 的详情", "分组 "+collapsed.Name)
	if got := offlineMembership(t, store, "into-collapsed.txt"); got.GroupID != collapsed.ID {
		t.Fatalf("collapsed group did not accept a dropped file: %+v", got)
	}
	heading, ok = view.Access("分组 " + collapsed.Name)
	if !ok || heading.Expanded {
		t.Fatalf("drop changed the collapsed state or revealed members: %+v, %v", heading, view.Texts())
	}
	if _, visible := view.Access("查看 into-collapsed.txt 的详情"); visible {
		t.Fatal("a newly moved member escaped its collapsed group")
	}
	if _, visible := view.Access("查看 collapsed-target.txt 的详情"); visible {
		t.Fatal("an existing collapsed member became visible")
	}
}

func TestOfflineDragAfterScrollingLongGroupUsesFixedUngroupTarget(t *testing.T) {
	names := make([]string, 40)
	for i := range names {
		names[i] = fmt.Sprintf("member-%02d.txt", i)
	}
	v, store := offlineDragView(t, names...)
	group := offlineGroup(t, store, "长组", names...)
	view := folderTester(v, 600, 300)

	list, ok := view.AccessByRole(ui.RoleList, "共享文件列表")
	if !ok || list.Offscreen {
		t.Fatalf("sharing list is not scrollable: %+v, texts=%v", list, view.Texts())
	}
	view.Scroll(list.Bounds.X+list.Bounds.W/2, list.Bounds.Y+list.Bounds.H/2, 0, 2600)
	name := names[len(names)-6]
	source, ok := view.Access("查看 " + name + " 的详情")
	if !ok || source.Offscreen {
		t.Fatalf("member did not become visible after scrolling: %+v", source)
	}

	dragToToolbarUngroup(t, view, "查看 "+name+" 的详情")
	if got := offlineMembership(t, store, name); got != (history.Membership{}) {
		t.Fatalf("scrolled member did not leave %q: %+v", group.Name, got)
	}
}

func TestOfflineDragEscapeBlankAndControlsKeepTheirContracts(t *testing.T) {
	v, store := offlineDragView(t, "one.txt", "two.txt")
	one := offlineGroup(t, store, "一组", "one.txt")
	two := offlineGroup(t, store, "二组", "two.txt")
	view := folderTester(v, 600, 420)
	beforeOne, beforeTwo := offlineMembership(t, store, "one.txt"), offlineMembership(t, store, "two.txt")
	revision := store.Revision()

	dragEscape(t, view, "查看 one.txt 的详情", "分组 "+two.Name)
	if gotOne, gotTwo := offlineMembership(t, store, "one.txt"), offlineMembership(t, store, "two.txt"); gotOne != beforeOne || gotTwo != beforeTwo || store.Revision() != revision {
		t.Fatalf("Escape changed membership: one=%+v two=%+v revision=%d", gotOne, gotTwo, store.Revision())
	}

	list := dragBounds(t, view, "共享文件列表")
	blankX, blankY := list.X+list.W/2, list.Y+list.H-4
	beginDrag(t, view, "查看 one.txt 的详情")
	view.Move(blankX, blankY)
	view.Frame()
	if !view.HasText("移出 1 个文件") {
		t.Fatalf("list blank did not preview removal: %v", view.Texts())
	}
	view.Release(blankX, blankY)
	view.Frame()
	if gotOne, gotTwo := offlineMembership(t, store, "one.txt"), offlineMembership(t, store, "two.txt"); gotOne != (history.Membership{}) || gotTwo != beforeTwo || store.Revision() == revision || !view.HasText("撤销") {
		t.Fatalf("list blank did not remove only the dragged membership: one=%+v two=%+v texts=%v", gotOne, gotTwo, view.Texts())
	}
	if err := view.Click("撤销"); err != nil {
		t.Fatal(err)
	}
	if got := offlineMembership(t, store, "one.txt"); got.GroupID != one.ID || got.EntryKey == "" {
		t.Fatalf("undo did not restore the blank-drop group: got=%+v want=%+v texts=%v", got, one, view.Texts())
	}
	beforeOne = offlineMembership(t, store, "one.txt")
	revision = store.Revision()

	dragControl(t, view, "one.txt 的更多操作", "分组 "+two.Name)
	if gotOne, gotTwo := offlineMembership(t, store, "one.txt"), offlineMembership(t, store, "two.txt"); gotOne != beforeOne || gotTwo != beforeTwo || store.Revision() != revision {
		t.Fatalf("control drag changed membership: one=%+v two=%+v revision=%d", gotOne, gotTwo, store.Revision())
	}

	dragLabel(t, view, "查看 one.txt 的详情", "分组 "+one.Name)
	if gotOne, gotTwo := offlineMembership(t, store, "one.txt"), offlineMembership(t, store, "two.txt"); gotOne != beforeOne || gotTwo != beforeTwo || store.Revision() != revision {
		t.Fatalf("same-group drop changed membership: one=%+v two=%+v revision=%d", gotOne, gotTwo, store.Revision())
	}

	toolbar := dragBounds(t, view, "共享文件操作")
	dragToPoint(t, view, "查看 one.txt 的详情", toolbar.X+2, toolbar.Y+toolbar.H/2)
	if gotOne, gotTwo := offlineMembership(t, store, "one.txt"), offlineMembership(t, store, "two.txt"); gotOne != beforeOne || gotTwo != beforeTwo || store.Revision() != revision {
		t.Fatalf("other toolbar space changed membership: one=%+v two=%+v revision=%d", gotOne, gotTwo, store.Revision())
	}

	list = dragBounds(t, view, "共享文件列表")
	x, y := dragSourcePoint(t, view, "查看 one.txt 的详情")
	view.Press(x, y)
	view.Move(x+20, y+4)
	view.Move(-12, list.Y+list.H/2)
	view.Release(-12, list.Y+list.H/2)
	view.Frame()
	if gotOne, gotTwo := offlineMembership(t, store, "one.txt"), offlineMembership(t, store, "two.txt"); gotOne != beforeOne || gotTwo != beforeTwo || store.Revision() != revision {
		t.Fatalf("window-exterior drop changed membership: one=%+v two=%+v revision=%d", gotOne, gotTwo, store.Revision())
	}
}

func TestOfflineDragListSpaceDefaultsToUngrouped(t *testing.T) {
	t.Run("blank lower list with no ungrouped rows", func(t *testing.T) {
		v, store := offlineDragView(t, "grouped.txt")
		offlineGroup(t, store, "资料", "grouped.txt")
		view := folderTester(v, 600, 420)
		if view.HasText("未分组") {
			t.Fatalf("all-grouped list unexpectedly has an ungrouped heading: %v", view.Texts())
		}
		list := dragBounds(t, view, "共享文件列表")
		dragToPoint(t, view, "查看 grouped.txt 的详情", list.X+list.W/2, list.Y+list.H-4)
		requireOfflineUngrouped(t, store, "grouped.txt")
		if !view.HasText("未分组 · 1") || !view.HasText("撤销") {
			t.Fatalf("blank list drop did not reveal the ungrouped row or undo: %v", view.Texts())
		}
	})

	t.Run("inner side margin", func(t *testing.T) {
		v, store := offlineDragView(t, "grouped.txt")
		group := offlineGroup(t, store, "资料", "grouped.txt")
		view := folderTester(v, 600, 420)
		list := dragBounds(t, view, "共享文件列表")
		header := dragBounds(t, view, "分组 "+group.Name)
		dragToPoint(t, view, "查看 grouped.txt 的详情", list.X+components.ListInset/2, header.Y+header.H/2)
		requireOfflineUngrouped(t, store, "grouped.txt")
	})

	t.Run("group gap", func(t *testing.T) {
		v, store := offlineDragView(t, "first.txt", "second.txt")
		first := offlineGroup(t, store, "一组", "first.txt")
		second := offlineGroup(t, store, "二组", "second.txt")
		view := folderTester(v, 600, 420)
		list := dragBounds(t, view, "共享文件列表")
		firstHeader := dragBounds(t, view, "分组 "+first.Name)
		secondHeader := dragBounds(t, view, "分组 "+second.Name)
		gapY := secondHeader.Y - (firstHeader.Y - list.Y - components.ListInset) - 5
		dragToPoint(t, view, "查看 first.txt 的详情", list.X+list.W/2, gapY)
		requireOfflineUngrouped(t, store, "first.txt")
		if got := offlineMembership(t, store, "second.txt"); got.GroupID != second.ID {
			t.Fatalf("group gap drop changed the neighboring group member: %+v", got)
		}
	})

	t.Run("loose file card", func(t *testing.T) {
		v, store := offlineDragView(t, "grouped.txt", "loose.txt")
		offlineGroup(t, store, "资料", "grouped.txt")
		view := folderTester(v, 600, 420)
		x, y := dragSourcePoint(t, view, "查看 loose.txt 的详情")
		dragToPoint(t, view, "查看 grouped.txt 的详情", x, y)
		requireOfflineUngrouped(t, store, "grouped.txt")
		if got := offlineMembership(t, store, "loose.txt"); got != (history.Membership{}) {
			t.Fatalf("loose card target changed its own membership: %+v", got)
		}
	})

	t.Run("ungrouped heading", func(t *testing.T) {
		v, store := offlineDragView(t, "grouped.txt", "loose.txt")
		offlineGroup(t, store, "资料", "grouped.txt")
		view := folderTester(v, 600, 420)
		heading, ok := view.Find("未分组 · 1")
		if !ok {
			t.Fatal("missing ungrouped heading")
		}
		dragToPoint(t, view, "查看 grouped.txt 的详情", heading.X+heading.W/2, heading.Y+heading.H/2)
		requireOfflineUngrouped(t, store, "grouped.txt")
	})
}

func TestOfflineDragCommitsReleaseTargetAfterGroupHover(t *testing.T) {
	v, store := offlineDragView(t, "source.txt", "target.txt")
	offlineGroup(t, store, "源组", "source.txt")
	target := offlineGroup(t, store, "目标组", "target.txt")
	view := folderTester(v, 600, 420)
	groupTarget := dragBounds(t, view, "分组 "+target.Name)
	list := dragBounds(t, view, "共享文件列表")
	blankX, blankY := list.X+list.W/2, list.Y+list.H-4
	x, y := dragSourcePoint(t, view, "查看 source.txt 的详情")
	view.Press(x, y)
	view.Move(x+20, y+4)
	view.Move(groupTarget.X+groupTarget.W/2, groupTarget.Y+groupTarget.H/2)
	view.Frame()
	if !view.HasText("将 1 个文件移至「目标组」") {
		t.Fatalf("group hover did not show its move preview: %v", view.Texts())
	}
	view.Move(blankX, blankY)
	view.Frame()
	if !view.HasText("移出 1 个文件") {
		t.Fatalf("list fallback did not replace the group preview: %v", view.Texts())
	}
	view.Release(blankX, blankY)
	view.Frame()
	requireOfflineUngrouped(t, store, "source.txt")
	if got := offlineMembership(t, store, "target.txt"); got.GroupID != target.ID {
		t.Fatalf("release target changed the previously hovered group member: %+v", got)
	}
}

func TestOfflineSelectionDragIncludesCollapsedRowsAndSkipsNoops(t *testing.T) {
	v, store := offlineDragView(t, "hidden.txt", "noop.txt", "move.txt")
	source := offlineGroup(t, store, "源组", "hidden.txt")
	target := offlineGroup(t, store, "目标组", "noop.txt")
	view := folderTester(v, 640, 520)

	if err := view.Click("选择"); err != nil {
		t.Fatal(err)
	}
	// An unchecked row is never a drag source in selection mode.
	before := store.Revision()
	dragLabel(t, view, "切换选择 move.txt", "分组 "+target.Name)
	if store.Revision() != before || offlineMembership(t, store, "move.txt") != (history.Membership{}) {
		t.Fatal("an unchecked row started a selection drag")
	}

	if err := view.Click("选择 hidden.txt"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("分组 " + source.Name); err != nil {
		t.Fatal(err)
	}
	if heading, ok := view.Access("分组 " + source.Name); !ok || heading.Expanded {
		t.Fatalf("source group did not collapse after selecting its hidden row: %+v", heading)
	}
	if err := view.Click("选择 noop.txt"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("选择 move.txt"); err != nil {
		t.Fatal(err)
	}
	noOpBefore := offlineMembership(t, store, "noop.txt")

	dragLabel(t, view, "切换选择 move.txt", "分组 "+target.Name)
	if got := offlineMembership(t, store, "hidden.txt"); got.GroupID != target.ID {
		t.Fatalf("selected hidden row was not moved: %+v", got)
	}
	if got := offlineMembership(t, store, "move.txt"); got.GroupID != target.ID {
		t.Fatalf("selected visible row was not moved: %+v", got)
	}
	if got := offlineMembership(t, store, "noop.txt"); got != noOpBefore {
		t.Fatalf("already-target member was rewritten: before=%+v after=%+v", noOpBefore, got)
	}
}

func TestDragHighlightsWholeGroupAndClearsOnLeaving(t *testing.T) {
	v, store := offlineDragView(t, "source", "first", "last")
	offlineGroup(t, store, "目标", "first", "last")
	view := folderTester(v, 532, 460)
	for _, theme := range []*ui.Theme{components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme())} {
		view.SetDark(theme.Dark)
		header := dragBounds(t, view, "分组 目标")
		first := dragBounds(t, view, "查看 first 的详情")
		last := dragBounds(t, view, "查看 last 的详情")
		loose := dragBounds(t, view, "查看 source 的详情")
		// Sample the left inset shared by the header and both member shells.
		check := func(highlighted bool) {
			t.Helper()
			image := view.Image()
			for _, rect := range []ui.Rect{header, first, last} {
				pixel := image.RGBAAt(components.ListInset+4, int(rect.Y+rect.H/2))
				base := ui.RGB(pixel.R, pixel.G, pixel.B) == theme.SurfaceHover
				if base == highlighted {
					t.Fatalf("wrong highlight at y=%g (highlighted=%v, dark=%v): %v", rect.Y, highlighted, theme.Dark, pixel)
				}
			}
		}
		check(false)
		x, y := dragSourcePoint(t, view, "查看 source 的详情")
		view.Press(x, y)
		view.Move(last.X+10, last.Y+last.H/2)
		check(true)
		if got := dragBounds(t, view, "分组 目标"); got != header {
			t.Fatalf("hover shifted the group: %v to %v", header, got)
		}
		view.Move(loose.X, loose.Y)
		check(false)
		view.Release(loose.X, loose.Y)
		if view.HasText("撤销") || v.drawer.open {
			t.Fatal("returning to a loose card triggered a move or a click")
		}
	}
}

func TestDragScrollsPastOriginAndUsesReleaseTarget(t *testing.T) {
	names := make([]string, 18)
	for i := range names {
		names[i] = fmt.Sprintf("f-%02d", i)
	}
	v, store := offlineDragView(t, names...)
	offlineGroup(t, store, "A", names[:1]...)
	offlineGroup(t, store, "B", names[1:]...)
	target := offlineGroup(t, store, "C")
	view := folderTester(v, 532, 300)
	srcX, srcY := dragSourcePoint(t, view, "查看 f-00 的详情")
	list := dragBounds(t, view, "共享文件列表")
	view.Press(srcX, srcY)
	view.Move(srcX+25, list.Y+list.H-3)
	view.Advance(4 * time.Second)
	dst := dragBounds(t, view, "分组 C")
	if item, ok := view.Access("查看 f-00 的详情"); ok && !item.Offscreen {
		t.Fatal("source still visible after edge scrolling")
	}
	view.Move(dst.X+10, dst.Y+10)
	view.Release(dst.X+10, dst.Y+10)
	view.Frame()
	if got := offlineMembership(t, store, "f-00"); got.GroupID != target.ID {
		t.Fatalf("lost source or used earlier hover target: %+v", got)
	}
	if !view.HasText("撤销") {
		t.Fatalf("missing undo action: %v", view.Texts())
	}
	view.Move(0, 0)
	view.Advance(9 * time.Second)
	if view.HasText("撤销") {
		t.Fatal("undo action outlived its timeout")
	}
}

func TestDragBlockedWhileModalOpens(t *testing.T) {
	v, store := offlineDragView(t, "file")
	offlineGroup(t, store, "目标")
	blocked := false
	view := ui.NewTester(func(c *ui.Context) {
		files := v.Files()
		v.List(c, files, blocked)
		v.Dialogs(c, files)
	}, 532, 420)
	dst := dragBounds(t, view, "分组 目标")
	srcX, srcY := dragSourcePoint(t, view, "查看 file 的详情")
	view.Press(srcX, srcY)
	view.Move(dst.X+10, dst.Y+10)
	blocked = true
	view.Frame()
	view.Release(dst.X+10, dst.Y+10)
	blocked = false
	view.Frame()
	if got := offlineMembership(t, store, "file"); got.GroupID != "" || view.HasText("撤销") {
		t.Fatalf("drag committed through an overlay: %+v", got)
	}
	clickGroupControl(t, view, "查看 file 的详情")
	if !v.drawer.open {
		t.Fatal("click no longer opens details")
	}
}

func TestFilenamePressMoveDoesNotDragAndClickStillOpensDetails(t *testing.T) {
	t.Run("press-move is not a drag", func(t *testing.T) {
		v, store := offlineDragView(t, "file")
		offlineGroup(t, store, "目标")
		view := folderTester(v, 532, 420)
		title := dragBounds(t, view, "查看 file 的详情")
		name, ok := view.Find("file")
		if !ok || name.X < title.X || name.X+name.W > title.X+title.W {
			t.Fatalf("filename is not inside its title control: title=%v name=%v", title, name)
		}
		target := dragBounds(t, view, "分组 目标")
		before := store.Revision()
		dragTo(view, name.X+name.W/2, name.Y+name.H/2, target)
		if store.Revision() != before || v.drawer.open || view.HasText("撤销") || offlineMembership(t, store, "file") != (history.Membership{}) {
			t.Fatalf("filename press-move started a drag or opened details: revision=%d texts=%v", store.Revision(), view.Texts())
		}
	})

	t.Run("click opens details", func(t *testing.T) {
		v, store := offlineDragView(t, "file")
		offlineGroup(t, store, "目标")
		view := folderTester(v, 532, 420)
		if err := view.Click("查看 file 的详情"); err != nil {
			t.Fatal(err)
		}
		if !v.drawer.open {
			t.Fatalf("filename click did not open details: drawer=%v", v.drawer.open)
		}
	})
}

func TestFilenameClickStillTogglesSelection(t *testing.T) {
	v, store := offlineDragView(t, "file")
	offlineGroup(t, store, "目标")
	view := folderTester(v, 532, 420)
	clickGroupControl(t, view, "选择")
	if err := view.Click("切换选择 file"); err != nil {
		t.Fatal(err)
	}
	if len(v.selected) != 1 || !view.HasText("已选 1 项") || offlineMembership(t, store, "file") != (history.Membership{}) {
		t.Fatalf("filename click did not toggle the selected row: selected=%v texts=%v", v.selected, view.Texts())
	}
	revision := store.Revision()
	dragControl(t, view, "切换选择 file", "分组 目标")
	if store.Revision() != revision || len(v.selected) != 1 || view.HasText("撤销") || offlineMembership(t, store, "file") != (history.Membership{}) {
		t.Fatalf("checked filename press-move started a drag or changed selection: selected=%v texts=%v", v.selected, view.Texts())
	}
}

func TestBlankTitleWhitespaceStartsDrag(t *testing.T) {
	v, store := offlineDragView(t, "short.txt")
	target := offlineGroup(t, store, "目标")
	view := folderTester(v, 532, 420)
	title := dragBounds(t, view, "查看 short.txt 的详情")
	name, ok := view.Find("short.txt")
	if !ok || name.X != title.X || name.W != title.W {
		t.Fatalf("the title should fit the name: title=%v name=%v", title, name)
	}
	destination := dragBounds(t, view, "分组 "+target.Name)
	dragTo(view, title.X+title.W+20, title.Y+title.H/2, destination)
	if got := offlineMembership(t, store, "short.txt"); got.GroupID != target.ID || !view.HasText("撤销") {
		t.Fatalf("blank title whitespace did not start a drag: membership=%+v texts=%v", got, view.Texts())
	}
}

func TestFileCardControlsDoNotStartDrag(t *testing.T) {
	v, store := offlineDragView(t, "file")
	offlineGroup(t, store, "目标")
	view := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		files := v.Files()
		for i := range files {
			files[i].Source = share.SourceStatus{Kind: share.SourceMissing}
		}
		v.List(c, files, false)
		v.Dialogs(c, files)
	}, 532, 460)
	controls := []string{
		"查看 file 的源文件问题",
		"file 的更多操作",
		"从列表删除 file",
	}
	for _, control := range controls {
		dragControl(t, view, control, "分组 目标")
		if v.drawer.open || v.removal.open || v.groupEdit.open || view.HasText("撤销") || offlineMembership(t, store, "file") != (history.Membership{}) {
			t.Fatalf("control %q started a drag or action: drawer=%v removal=%v group=%v texts=%v", control, v.drawer.open, v.removal.open, v.groupEdit.open, view.Texts())
		}
	}

	clickGroupControl(t, view, "选择")
	if err := view.Click("选择 file"); err != nil {
		t.Fatal(err)
	}
	dragControl(t, view, "选择 file", "分组 目标")
	if v.drawer.open || v.removal.open || v.groupEdit.open || view.HasText("撤销") || len(v.selected) != 1 || offlineMembership(t, store, "file") != (history.Membership{}) {
		t.Fatal("selection checkbox started a drag or action")
	}
}
