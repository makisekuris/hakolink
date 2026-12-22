package sharing

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func externalDropAt(t *testing.T, view *ui.Tester, label string, paths ...string) bool {
	t.Helper()
	b := dragBounds(t, view, label)
	return view.DropFiles(b.X+b.W/2, b.Y+b.H/2, paths...)
}

func externalDropAtText(t *testing.T, view *ui.Tester, text string, paths ...string) bool {
	t.Helper()
	b, ok := view.Find(text)
	if !ok {
		t.Fatalf("external drop text %q unavailable: %v", text, view.Texts())
	}
	return view.DropFiles(b.X+b.W/2, b.Y+b.H/2, paths...)
}

func freshDropPath(t *testing.T, name string) string {
	t.Helper()
	return filepath.Join(t.TempDir(), name)
}

func assertFreshShareForm(t *testing.T, view *ui.Tester, v View, target history.Group, path string) {
	t.Helper()
	if !v.form.open || v.form.target != target || !slices.Equal(v.form.files, []string{path}) {
		t.Fatalf("share form target/files: target=%+v files=%v, want %+v/%q", v.form.target, v.form.files, target, path)
	}
	confirm, hasConfirm := view.AccessByRole(ui.RoleButton, "确认共享")
	cancel, hasCancel := view.AccessByRole(ui.RoleButton, "取消添加")
	if !hasConfirm || !hasCancel || confirm.Disabled || confirm.Offscreen || cancel.Offscreen {
		t.Fatalf("fresh loose-file actions unavailable: confirm=%+v cancel=%+v texts=%v", confirm, cancel, view.Texts())
	}
}

func assertFolderTarget(t *testing.T, v View, target history.Group) {
	t.Helper()
	if v.folder == nil || v.folder.target != target {
		var got history.Group
		if v.folder != nil {
			got = v.folder.target
		}
		t.Fatalf("folder target=%+v, want %+v", got, target)
	}
}

func blankLiveView(t *testing.T) View {
	t.Helper()
	v, _ := liveGroup(t)
	catalog := v.History.Catalog()
	if len(catalog.Groups) != 1 {
		t.Fatalf("liveGroup setup has unexpected groups: %+v", catalog.Groups)
	}
	if err := v.Server().RemoveGroup(catalog.Groups[0], catalog.Files); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestExternalDragHighlightsExpandedGroupAndClearsOnLeave(t *testing.T) {
	v, _ := liveGroup(t)
	view := folderTester(v, 532, 460)

	for _, dark := range []bool{false, true} {
		view.SetDark(dark)
		view.Move(0, 0)
		header := dragBounds(t, view, "分组 资料")
		first := dragBounds(t, view, "查看 a.txt 的详情")
		last := dragBounds(t, view, "查看 b.txt 的详情")
		member := first
		sample := func() [3]ui.Color {
			image := view.Image()
			var pixels [3]ui.Color
			for i, rect := range []ui.Rect{header, first, last} {
				pixel := image.RGBAAt(components.ListInset+4, int(rect.Y+rect.H/2))
				pixels[i] = ui.RGB(pixel.R, pixel.G, pixel.B)
			}
			return pixels
		}
		base := sample()
		checkChanged := func(before, after [3]ui.Color) {
			t.Helper()
			for i := range before {
				if before[i] == after[i] {
					t.Fatalf("external tint did not change shell %d (dark=%v, pixel=%v)", i, dark, after[i])
				}
			}
		}
		if !view.DragFiles(member.X+member.W/2, member.Y+member.H/2) {
			t.Fatal("expanded group member did not accept an external file drag")
		}
		checkChanged(base, sample())
		if !view.HasText("＋ 添加到「资料」") || view.HasText("＋ 添加共享文件") {
			t.Fatalf("group hover: %v", view.Texts())
		}
		if !view.DragFiles(2, member.Y) || !view.HasText("＋ 添加共享文件") || view.HasText("＋ 添加到「资料」") {
			t.Fatalf("leaving the group did not restore the panel hint: %v", view.Texts())
		}
		view.DragFilesOut()
		view.Move(0, 0)
		if restored := sample(); restored != base {
			t.Fatalf("external tint did not clear (dark=%v, got=%v want=%v)", dark, restored, base)
		}
	}
}

func TestExternalDropExpandedHeaderAndMemberCarryGroupTarget(t *testing.T) {
	v, _ := liveGroup(t)
	target := v.History.Catalog().Groups[0]
	view := folderTester(v, 532, 460)

	loose := freshDropPath(t, "member-target.txt")
	if !externalDropAt(t, view, "查看 a.txt 的详情", loose) {
		t.Fatal("external loose-file drop on an expanded member was refused")
	}
	assertFreshShareForm(t, view, v, target, loose)
	clickGroupControl(t, view, "取消添加")

	root := folderWithFiles(t, "header-target.txt")
	if !externalDropAt(t, view, "分组 资料", root) {
		t.Fatal("external folder drop on an expanded header was refused")
	}
	waitForFolder(t, view, v.Panel)
	assertFolderTarget(t, v, target)
	clickGroupControl(t, view, "取消")
}

func TestExternalDropFoldedAndEmptyGroupsCarryGroupTarget(t *testing.T) {
	t.Run("folded", func(t *testing.T) {
		v, _ := liveGroup(t)
		target := v.History.Catalog().Groups[0]
		view := folderTester(v, 532, 460)
		clickGroupControl(t, view, "分组 资料")
		if header, ok := view.Access("分组 资料"); !ok || header.Expanded {
			t.Fatalf("group did not fold: %+v", header)
		}
		root := folderWithFiles(t, "folded.txt")
		if !externalDropAt(t, view, "分组 资料", root) {
			t.Fatal("folded group header refused an external folder drop")
		}
		waitForFolder(t, view, v.Panel)
		assertFolderTarget(t, v, target)
		clickGroupControl(t, view, "取消")
	})

	t.Run("empty", func(t *testing.T) {
		v, _ := liveGroup(t)
		target, err := v.History.CreateGroup("空组", nil)
		if err != nil {
			t.Fatal(err)
		}
		view := folderTester(v, 532, 460)
		loose := freshDropPath(t, "empty-target.txt")
		if !externalDropAt(t, view, "分组 空组", loose) {
			t.Fatal("empty group header refused an external loose-file drop")
		}
		assertFreshShareForm(t, view, v, target, loose)
		clickGroupControl(t, view, "取消添加")
	})
}

func TestExternalDropBlankAndUngroupedRegionDefaultToNoGroup(t *testing.T) {
	t.Run("blank panel", func(t *testing.T) {
		v := blankLiveView(t)
		view := folderTester(v, 532, 420)
		loose := freshDropPath(t, "blank.txt")
		if !view.DropFiles(250, 200, loose) {
			t.Fatal("blank sharing panel refused an external loose-file drop")
		}
		assertFreshShareForm(t, view, v, history.Group{}, loose)
		clickGroupControl(t, view, "取消添加")

		root := folderWithFiles(t, "blank-folder.txt")
		if !view.DropFiles(250, 200, root) {
			t.Fatal("blank sharing panel refused an external folder drop")
		}
		waitForFolder(t, view, v.Panel)
		assertFolderTarget(t, v, history.Group{})
		clickGroupControl(t, view, "取消")
	})

	t.Run("ungrouped region", func(t *testing.T) {
		v, _ := liveGroup(t)
		path := freshDropPath(t, "existing-loose.txt")
		if err := os.WriteFile(path, []byte("existing"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := v.Server().Share(path); err != nil {
			t.Fatal(err)
		}
		view := folderTester(v, 532, 460)
		loose := freshDropPath(t, "ungrouped.txt")
		if !externalDropAtText(t, view, "未分组 · 1", loose) {
			t.Fatal("ungrouped heading refused an external loose-file drop")
		}
		assertFreshShareForm(t, view, v, history.Group{}, loose)
		clickGroupControl(t, view, "取消添加")

		root := folderWithFiles(t, "ungrouped-folder.txt")
		if !externalDropAtText(t, view, "未分组 · 1", root) {
			t.Fatal("ungrouped heading refused an external folder drop")
		}
		waitForFolder(t, view, v.Panel)
		assertFolderTarget(t, v, history.Group{})
		clickGroupControl(t, view, "取消")
	})
}

func TestExternalDropSelectionModalAndOfflineGating(t *testing.T) {
	t.Run("selection", func(t *testing.T) {
		v, _ := liveGroup(t)
		view := folderTester(v, 532, 420)
		clickGroupControl(t, view, "选择")
		if view.DropFiles(250, 200, freshDropPath(t, "selection.txt")) {
			t.Fatal("selection mode accepted an external loose-file drop")
		}
		if v.form.open || v.folder != nil || v.selected == nil {
			t.Fatalf("selection gating changed panel state: form=%+v folder=%v selected=%v", v.form, v.folder, v.selected)
		}
	})

	t.Run("modal", func(t *testing.T) {
		v, _ := liveGroup(t)
		view := folderTester(v, 532, 420)
		first := freshDropPath(t, "first.txt")
		if !view.DropFiles(250, 200, first) || !v.form.open {
			t.Fatal("initial loose-file drop did not open the share form")
		}
		if view.DropFiles(250, 200, freshDropPath(t, "second.txt")) {
			t.Fatal("share form allowed a second external drop behind the modal")
		}
		if !slices.Equal(v.form.files, []string{first}) {
			t.Fatalf("blocked drop changed form files: %v", v.form.files)
		}
		clickGroupControl(t, view, "取消添加")
	})

	t.Run("offline", func(t *testing.T) {
		v, _ := liveGroup(t)
		v.Server = func() *share.Server { return nil }
		view := folderTester(v, 532, 420)
		if view.DropFiles(250, 200, freshDropPath(t, "offline.txt")) {
			t.Fatal("stopped service accepted an external loose-file drop")
		}
		if v.form.open || v.folder != nil {
			t.Fatalf("offline drop changed panel state: form=%+v folder=%v", v.form, v.folder)
		}
	})
}

func TestExternalMixedFoldersAndLooseFilesKeepExplicitTarget(t *testing.T) {
	v, _ := liveGroup(t)
	target, err := v.History.CreateGroup("目标", nil)
	if err != nil {
		t.Fatal(err)
	}
	view := folderTester(v, 532, 420)
	targetArea := dragBounds(t, view, "分组 目标")
	x, y := targetArea.X+targetArea.W/2, targetArea.Y+targetArea.H/2
	first := folderWithFiles(t, "first.txt")
	second := folderWithFiles(t, "second.txt")
	loose := freshDropPath(t, "loose.txt")
	if err := os.WriteFile(loose, []byte("loose"), 0600); err != nil {
		t.Fatal(err)
	}
	paths := []string{loose, first, second, first, loose}
	if !view.DropFiles(x, y, paths...) {
		t.Fatal("mixed external drop on a group was refused")
	}
	waitForFolder(t, view, v.Panel)
	assertFolderTarget(t, v, target)
	selectImportGroup(t, view, "新建分组")
	assertFolderTarget(t, v, history.Group{})
	clickGroupControl(t, view, "确认导入")
	waitForFolder(t, view, v.Panel)
	assertFolderTarget(t, v, target)
	clickGroupControl(t, view, "确认导入")
	waitForFolder(t, view, v.Panel)
	if !v.form.open || v.form.target != target || !slices.Equal(v.form.files, []string{loose}) {
		t.Fatalf("loose remainder lost explicit target: form=%+v texts=%v", v.form, view.Texts())
	}
	assertFreshShareForm(t, view, v, target, loose)
	clickGroupControl(t, view, "确认共享")
	finishSharing(t, view, v.Panel)
	firstRow, ok := v.History.Lookup(filepath.Join(first, "first.txt"))
	if !ok || firstRow.Membership.GroupID == "" || firstRow.Membership.GroupID == target.ID {
		t.Fatalf("first folder did not use its override: %+v", firstRow.Membership)
	}
	for _, path := range []string{filepath.Join(second, "second.txt"), loose} {
		row, ok := v.History.Lookup(path)
		if !ok || row.Membership.GroupID != target.ID {
			t.Fatalf("unexpected destination for %q: %+v", path, row.Membership)
		}
	}
}
