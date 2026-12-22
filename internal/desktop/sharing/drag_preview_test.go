package sharing

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFileDragPreviewStartsAfterThresholdAndClosesOnEscape(t *testing.T) {
	const name = "春季项目的文档与活动图片备份-2026-final.zip"
	for _, reduced := range []bool{false, true} {
		v, store := offlineDragView(t, name)
		offlineGroup(t, store, "项目资料")
		view := folderTester(v, 532, 400)
		view.SetPreferences(ui.Preferences{ReduceMotion: reduced})
		x, y := dragSourcePoint(t, view, "查看 "+name+" 的详情")
		copies := func() int {
			n := 0
			for _, text := range view.Texts() {
				if text == name {
					n++
				}
			}
			return n
		}
		view.Move(x, y)
		if view.Cursor() != ui.CursorGrab {
			t.Fatal("the file summary does not advertise dragging")
		}
		view.Press(x, y)
		for _, offset := range []ui.Point{{X: 9}, {X: -7, Y: 7}, {Y: -9}} {
			view.Move(x+offset.X, y+offset.Y)
			if copies() != 1 || view.HasText("Esc 取消") || view.Cursor() != ui.CursorGrab {
				t.Fatalf("pointer jitter at %v started a drag", offset)
			}
		}
		// A 6 by 8 diagonal reaches the 10 DIP threshold exactly.
		view.Move(x+6, y+8)
		if copies() != 2 || !view.HasText("Esc 取消") || view.Cursor() != ui.CursorGrabbing {
			t.Fatalf("missing file preview or cancel hint: %v", view.Texts())
		}
		if view.FramePending() == reduced {
			t.Fatalf("unexpected lift animation with ReduceMotion=%v", reduced)
		}
		view.Advance(200 * time.Millisecond)
		if view.FramePending() {
			t.Fatal("the preview kept animating while the pointer was still")
		}
		view.Move(x, y)
		if copies() != 2 || !view.HasText("Esc 取消") {
			t.Fatal("returning to the press point deactivated the drag")
		}
		view.Key(0, ui.KeyEscape)
		if copies() != 1 || view.HasText("Esc 取消") {
			t.Fatal("Escape left the preview or the drag toolbar visible")
		}
		view.Release(x, y)
		if v.drawer.open || view.HasText("撤销") {
			t.Fatal("canceling the preview opened details or committed a move")
		}
	}
}

func TestSelectionDragThresholdOnRelease(t *testing.T) {
	v, store := offlineDragView(t, "member.txt", "loose.txt")
	group := offlineGroup(t, store, "目标", "member.txt")
	view := folderTester(v, 532, 420)
	for _, label := range []string{"选择", "选择 member.txt", "选择 loose.txt"} {
		clickGroupControl(t, view, label)
	}
	x, y := dragSourcePoint(t, view, "切换选择 member.txt")
	// The starting card is itself a valid destination for the other file.
	before := store.Revision()
	view.Press(x, y)
	view.Move(x+9, y)
	view.Release(x+9, y)
	if len(v.selected) != 2 || store.Revision() != before || view.HasText("撤销") {
		t.Fatal("releasing below the threshold moved another selected file")
	}
	// A quick gesture may deliver the first significant move with the release.
	view.Press(x, y)
	view.Release(x+10, y)
	if got := offlineMembership(t, store, "loose.txt"); got.GroupID != group.ID {
		t.Fatal("a release at the threshold missed the destination")
	}
}

func TestFilePressNearEdgeDoesNotScrollBeforeThreshold(t *testing.T) {
	v, store := offlineDragView(t, "member.txt", "loose.txt")
	offlineGroup(t, store, "目标", "member.txt")
	view := folderTester(v, 532, 164)
	const title = "查看 member.txt 的详情"
	before := dragBounds(t, view, title)
	x, y := dragSourcePoint(t, view, title)
	view.Press(x, y)
	view.Move(x+9, y)
	view.Advance(250 * time.Millisecond)
	if after := dragBounds(t, view, title); after != before {
		t.Fatalf("the list scrolled during a pending press: %v to %v", before, after)
	}
	view.Release(x+9, y)
}

func TestSelectionDragOutOfGroupsSkipsLooseFilesAndUndoesTogether(t *testing.T) {
	v, store := offlineDragView(t, "a.txt", "b.txt", "loose.txt")
	a := offlineGroup(t, store, "A", "a.txt")
	b := offlineGroup(t, store, "B", "b.txt")
	view := folderTester(v, 600, 560)
	for _, label := range []string{"选择", "选择 a.txt", "选择 b.txt", "分组 B", "选择 loose.txt"} {
		clickGroupControl(t, view, label)
	}
	before := store.Revision()
	x, y := dragSourcePoint(t, view, "切换选择 a.txt")
	loose := dragBounds(t, view, "切换选择 loose.txt")
	view.Press(x, y)
	view.Move(loose.X+5, loose.Y+5)
	if !view.HasText("移出 2 个文件") || store.Revision() != before {
		t.Fatalf("preview should count only grouped files: %v", view.Texts())
	}
	view.Release(loose.X+5, loose.Y+5)
	view.Frame()
	if store.Revision() != before+1 || v.selected != nil || !view.HasText("未分组 · 3") {
		t.Fatalf("expected a single ungroup operation: %v", view.Texts())
	}
	clickGroupControl(t, view, "撤销")
	if offlineMembership(t, store, "a.txt").GroupID != a.ID ||
		offlineMembership(t, store, "b.txt").GroupID != b.ID ||
		offlineMembership(t, store, "loose.txt").GroupID != "" || !v.collapsed[b.ID] {
		t.Fatalf("undo lost the original memberships or fold state: %v", view.Texts())
	}
}

func TestSelectionPreviewTracksPointerWithoutInterceptingDrop(t *testing.T) {
	v, store := offlineDragView(t, "one.txt", "two.txt")
	target := offlineGroup(t, store, "目标")
	// A real window has tabs and a header above the sharing panel.
	view := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(52, 16, 0).Children(func() {
			files := v.Files()
			v.List(c, files, false)
		})
	}, 532, 460)
	view.SetDark(true)
	for _, label := range []string{"选择", "选择 one.txt", "选择 two.txt"} {
		clickGroupControl(t, view, label)
	}
	x, y := dragSourcePoint(t, view, "切换选择 one.txt")
	view.Press(x, y)
	view.Move(120, 165)
	view.Advance(150 * time.Millisecond)
	preview := func() ui.Rect {
		t.Helper()
		b, ok := view.Find("2 个文件")
		if !ok || b.W == 0 || b.H == 0 {
			t.Fatalf("missing selection count: %v", view.Texts())
		}
		return b
	}
	first := preview()
	view.Move(202, 209)
	if next := preview(); next.X-first.X != 82 || next.Y-first.Y != 44 {
		t.Fatalf("selection count lagged behind the pointer: %v to %v", first, next)
	}
	view.Move(94, 10)
	if top := preview(); top.X <= 94 || top.Y <= 10 || top.Y >= 52 {
		t.Fatalf("preview did not follow the pointer above the sharing panel: %v", top)
	}
	view.Move(530, 456)
	if edge := preview(); edge.X+edge.W > 532 || edge.Y+edge.H > 456 {
		t.Fatalf("preview ran off the window: %v", edge)
	}
	header := dragBounds(t, view, "分组 目标")
	// Move directly into the previous preview's text, still inside the group.
	view.Move(header.X, header.Y-4)
	b := preview()
	x, y = b.X+b.W/2, b.Y+b.H/2
	view.Move(x, y)
	view.Release(x, y)
	view.Frame()
	for _, name := range []string{"one.txt", "two.txt"} {
		if offlineMembership(t, store, name).GroupID != target.ID {
			t.Fatalf("the overlay intercepted the move of %s", name)
		}
	}
	if _, ok := view.Find("2 个文件"); ok {
		t.Fatal("a released preview remained visible")
	}
}
