package sharing

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func selectImportGroup(t *testing.T, view *ui.Tester, name string) {
	t.Helper()
	for _, control := range []struct {
		role  ui.Role
		label string
	}{{ui.RoleMenuButton, "目标分组"}, {ui.RoleMenuItemRadio, name}} {
		item, ok := view.AccessByRole(control.role, control.label)
		if !ok || item.Offscreen || item.Disabled {
			t.Fatalf("unavailable %s: %v", control.label, view.Texts())
		}
		view.ClickAt(item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2)
	}
}

func TestPickedFilesShareInGroupWithIndependentLimits(t *testing.T) {
	v, _ := liveGroup(t)
	group, err := v.History.CreateGroup("交付", nil)
	if err != nil {
		t.Fatal(err)
	}
	dir := folderWithFiles(t, "one", "two")
	one, two := filepath.Join(dir, "one"), filepath.Join(dir, "two")
	v.sharePaths([]string{one, one, two}, history.Group{})
	view := folderTester(v, 532, 420)
	selectImportGroup(t, view, group.Name)
	if !view.HasText("第 1 / 2 个文件") || !view.HasText("加入后，持有分组链接的人将能下载其中 1 个文件。") {
		t.Fatalf("missing group access notice: %v", view.Texts())
	}
	clickGroupControl(t, view, "下载次数")
	view.Type("2")
	clickGroupControl(t, view, "确认共享")
	finishSharing(t, view, v.Panel)
	first, ok := v.History.Lookup(one)
	if !ok || !first.Link.Enabled || first.File.Limits.MaxRequests != 2 || first.Membership.GroupID != group.ID {
		t.Fatalf("first file: %+v", first)
	}
	if _, ok := v.History.Lookup(two); ok || !v.form.open || v.form.target != group || v.form.maxRequests != "" {
		t.Fatalf("second file must wait for fresh settings with the same destination: %v", view.Texts())
	}
	clickGroupControl(t, view, "有效期（小时）")
	view.Type("36")
	clickGroupControl(t, view, "确认共享")
	finishSharing(t, view, v.Panel)
	second, ok := v.History.Lookup(two)
	if !ok || v.form.open || second.File.Limits != (history.ShareLimits{LifetimeHours: 36}) || second.Membership.GroupID != group.ID {
		t.Fatalf("second file: %+v", second)
	}
	page := v.Server().Links(share.GroupLinkPath(group))[0].URL
	res, err := http.Get(page + "/files/" + first.Membership.EntryKey)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	if err != nil || res.StatusCode != http.StatusOK || string(data) != "one" {
		t.Fatalf("downloaded original: %d %q, %v", res.StatusCode, data, err)
	}
}

func TestGroupDropMovesExistingFilesWithoutSharingAgain(t *testing.T) {
	v, files := liveGroup(t)
	if err := v.Server().Revoke(files[1].ID); err != nil {
		t.Fatal(err)
	}
	target, err := v.History.CreateGroup("接收组", nil)
	if err != nil {
		t.Fatal(err)
	}
	before := v.History.Files()
	view := folderTester(v, 532, 420)
	b := dragBounds(t, view, "分组 "+target.Name)
	if !view.DropFiles(b.X+5, b.Y+5, files[0].Path, files[1].Path) {
		t.Fatal("native drop was rejected")
	}
	for i := range files {
		notice := view.HasText("加入后，持有分组链接的人将能下载其中 1 个文件。")
		if notice != (i == 0) || view.HasText("确认共享") || view.HasText("下载次数") || !view.HasText("确认移动") {
			t.Fatalf("wrong controls for saved file %d: %v", i, view.Texts())
		}
		clickGroupControl(t, view, "确认移动")
		finishSharing(t, view, v.Panel)
	}
	after := v.History.Files()
	for i, row := range after {
		if row.Membership.GroupID != target.ID || row.Membership.EntryKey == before[i].Membership.EntryKey {
			t.Fatalf("membership was not replaced: %+v", row.Membership)
		}
		after[i].Membership = before[i].Membership
	}
	if !slices.Equal(before, after) || v.busy() {
		t.Fatalf("move changed sharing, version or history: %+v", after)
	}

	rev := v.History.Revision()
	v.sharePaths([]string{files[1].Path}, target)
	view.Frame()
	clickGroupControl(t, view, "完成")
	finishSharing(t, view, v.Panel)
	if v.History.Revision() != rev || v.form.open {
		t.Fatal("dropping an existing member rewrote its record")
	}
}

func TestGroupFileFailureCanSkipOrChooseAnotherDestination(t *testing.T) {
	v, _ := liveGroup(t)
	group := v.History.Catalog().Groups[0]
	root := folderWithFiles(t, "first", "last")
	first, missing, last := filepath.Join(root, "first"), filepath.Join(root, "missing"), filepath.Join(root, "last")
	v.sharePaths([]string{first, missing, last}, group)
	view := folderTester(v, 532, 420)
	confirm := func() {
		t.Helper()
		clickGroupControl(t, view, "确认共享")
		finishSharing(t, view, v.Panel)
	}
	confirm()
	confirm()
	if !strings.Contains(v.form.issue, missing) || v.form.index != 1 {
		t.Fatalf("failure did not identify the current path: %v", view.Texts())
	}
	if _, ok := v.History.Lookup(missing); ok {
		t.Fatal("missing file published")
	}
	clickGroupControl(t, view, "跳过当前")
	if err := v.History.DissolveGroup(group.ID); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	confirm()
	if _, ok := v.History.Lookup(last); ok || v.form.issue == "" {
		t.Fatal("a deleted destination caused a partial publication")
	}
	selectImportGroup(t, view, "不指定分组")
	confirm()
	for _, path := range []string{first, last} {
		if row, ok := v.History.Lookup(path); !ok || !row.Link.Enabled || row.Membership.GroupID != "" {
			t.Fatalf("unexpected retained or retried share at %q: %+v", path, row)
		}
	}
}

func TestGroupFileReplacementNeedsExplicitRegularSharing(t *testing.T) {
	v, files := liveGroup(t)
	target, err := v.History.CreateGroup("目标", nil)
	if err != nil {
		t.Fatal(err)
	}
	path := files[0].Path
	before, _ := v.History.Lookup(path)
	v.sharePaths([]string{path}, target)
	view := folderTester(v, 532, 420)
	if err := os.WriteFile(path, []byte("a different version"), 0600); err != nil {
		t.Fatal(err)
	}
	clickGroupControl(t, view, "确认移动")
	finishSharing(t, view, v.Panel)
	if row, _ := v.History.Lookup(path); row != before || v.form.issue == "" {
		t.Fatalf("replacement silently moved or republished: %+v", row)
	}
	selectImportGroup(t, view, "资料")
	clickGroupControl(t, view, "完成")
	finishSharing(t, view, v.Panel)
	if row, _ := v.History.Lookup(path); row != before || !v.form.open || v.form.issue == "" {
		t.Fatalf("replacement was mistaken for an unchanged member: %+v", row)
	}
	selectImportGroup(t, view, "不指定分组")
	clickGroupControl(t, view, "确认共享")
	finishSharing(t, view, v.Panel)
	if row, _ := v.History.Lookup(path); row.Link.ID == before.Link.ID || row.Membership.GroupID != "" || !row.Link.Enabled {
		t.Fatalf("regular sharing did not create an independent new version: %+v", row)
	}
}

// The same pointer positions have different meanings for OS paths and saved
// list rows. Exercise both sources in one view to catch leaked hover state.
func TestUnifiedGroupDropRules(t *testing.T) {
	v, files := liveGroup(t)
	b, _ := v.History.Lookup(files[1].Path)
	if err := v.History.MoveFiles([]history.Summary{b}, ""); err != nil {
		t.Fatal(err)
	}
	group, err := v.History.CreateGroup("A", nil)
	if err != nil {
		t.Fatal(err)
	}
	original, ok := v.History.Lookup(files[0].Path)
	if !ok {
		t.Fatal("missing original saved file")
	}
	view := folderTester(v, 532, 480)
	root := folderWithFiles(t, "outside.txt")
	header := dragBounds(t, view, "分组 A")
	next := dragBounds(t, view, "分组 资料")
	list := dragBounds(t, view, "共享文件列表")
	// The first header starts after the list inset. The second has a
	// ten-pixel top margin outside the group's shell.
	gap := next.Y - (header.Y - list.Y - components.ListInset) - 5
	heading, ok := view.Find("未分组 · 1")
	if !ok {
		t.Fatal("missing ungrouped heading")
	}
	type target struct {
		x, y  float32
		group history.Group
	}
	into := target{header.X + 5, header.Y + 5, group}
	margin := target{x: header.X + 5, y: gap}
	out := target{x: heading.X + 5, y: heading.Y + 5}
	for _, dest := range []target{into, margin, out} {
		for _, path := range []string{root, filepath.Join(root, "outside.txt")} {
			if !view.DragFiles(dest.x, dest.y) {
				t.Fatalf("unrecognized external target: %+v", dest)
			}
			hint := "＋ 添加共享文件"
			if dest.group.ID != "" {
				hint = "＋ 添加到「A」"
			}
			if !view.HasText(hint) || !view.DropFiles(dest.x, dest.y, path) {
				t.Fatalf("wrong hover or drop at %+v: %v", dest, view.Texts())
			}
			if path == root {
				waitForFolder(t, view, v.Panel)
				if v.folder == nil || v.folder.target != dest.group {
					t.Fatalf("wrong folder target at %+v: %v", dest, view.Texts())
				}
				clickGroupControl(t, view, "取消")
			} else {
				if !v.form.open || v.form.target != dest.group {
					t.Fatalf("wrong file target at %+v: %v", dest, view.Texts())
				}
				clickGroupControl(t, view, "取消添加")
			}
		}
	}
	internal := func(dest target) {
		t.Helper()
		x, y := dragSourcePoint(t, view, "查看 a.txt 的详情")
		dragPoint(view, x, y, dest.x, dest.y)
	}
	internalWithPreview := func(dest target, preview string) {
		t.Helper()
		x, y := dragSourcePoint(t, view, "查看 a.txt 的详情")
		view.Press(x, y)
		view.Move(x+20, y+4)
		view.Move(dest.x, dest.y)
		view.Frame()
		if !view.HasText(preview) {
			t.Fatalf("internal target %+v showed wrong preview: %v", dest, view.Texts())
		}
		view.Release(dest.x, dest.y)
		view.Frame()
	}
	internal(into)
	if !view.HasText("确认移动") || v.form.open || v.folder != nil {
		t.Fatalf("internal drag entered import flow: %v", view.Texts())
	}
	clickGroupControl(t, view, "取消")
	internalWithPreview(margin, "移出 1 个文件")
	row, _ := v.History.Lookup(files[0].Path)
	if row.Membership != (history.Membership{}) || !row.Link.Enabled || !view.HasText("撤销") {
		t.Fatalf("group gap did not remove membership: %+v, %v", row, view.Texts())
	}
	clickGroupControl(t, view, "撤销")
	if !view.HasText("确认撤销") {
		t.Fatal("restoring a gap removal should explain the original group access")
	}
	clickGroupControl(t, view, "确认撤销")
	restored, _ := v.History.Lookup(files[0].Path)
	if restored.Membership.GroupID != original.Membership.GroupID || restored.Membership.EntryKey == original.Membership.EntryKey {
		t.Fatalf("undo did not restore the original group after a gap drop: %+v", restored)
	}
	internal(out)
	row, _ = v.History.Lookup(files[0].Path)
	if row.Membership != (history.Membership{}) || !row.Link.Enabled || !view.HasText("撤销") {
		t.Fatalf("explicit removal must only change membership: %+v", row)
	}
	clickGroupControl(t, view, "撤销")
	if !view.HasText("确认撤销") {
		t.Fatal("restoring access to an original group should need confirmation")
	}
	clickGroupControl(t, view, "取消")
	if after, _ := v.History.Lookup(files[0].Path); after != row {
		t.Fatal("cancelling undo changed membership")
	}
}
