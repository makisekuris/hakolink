package sharing

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func folderTester(v View, width, height int) *ui.Tester {
	return ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		files := v.Files()
		v.List(c, files, false)
		v.Dialogs(c, files)
	}, width, height)
}

func waitForFolder(t *testing.T, tester *ui.Tester, p *Panel) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for p.folder != nil && (p.folder.scan != nil || p.folder.commit != nil) {
		if time.Now().After(deadline) {
			t.Fatalf("folder action did not finish: %v", tester.Texts())
		}
		tester.Frame()
		time.Sleep(time.Millisecond)
	}
	tester.Frame()
}

func folderWithFiles(t *testing.T, files ...string) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "交付")
	for _, f := range files {
		path := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(f), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestFolderDropAndConfirmFlatSelection(t *testing.T) {
	v, _ := liveGroup(t)
	root := folderWithFiles(t, "a.txt", "sub/a.txt", ".hidden")
	tester := folderTester(v, 532, 420)
	click := func(label string) {
		t.Helper()
		clickGroupControl(t, tester, label)
		waitForFolder(t, tester, v.Panel)
	}
	if !tester.DropFiles(250, 200, root) {
		t.Fatal("folder drop refused")
	}
	waitForFolder(t, tester, v.Panel)
	d := v.folder
	if d == nil || len(d.rows) != 2 || d.name != "交付" || !d.options.Recursive || d.options.IncludeHidden || d.target.ID != "" {
		t.Fatalf("initial preview: %v", tester.Texts())
	}
	click("包含子文件夹")
	if len(d.rows) != 1 {
		t.Fatalf("didn't exclude subfolders: %v", tester.Texts())
	}
	click("包含子文件夹")
	click("包含隐藏文件")
	if len(d.rows) != 3 {
		t.Fatalf("hidden file not found: %v", tester.Texts())
	}
	click("查看清单")
	click("导入 .hidden")
	click("返回配置")
	click("包含隐藏文件")
	click("包含隐藏文件")
	if d.counts.chosen != 2 {
		t.Fatal("hiding and showing an excluded file selected it again")
	}
	if len(v.History.Files()) != 2 || len(v.History.Catalog().Groups) != 1 {
		t.Fatal("preview published files")
	}
	click("下载次数")
	tester.Type("0")
	if button, ok := tester.AccessByRole(ui.RoleButton, "确认导入"); !ok || !button.Disabled {
		t.Fatalf("zero limit should block import: %+v", button)
	}
	tester.Key(ui.Cmd, ui.KeyA)
	tester.Type("2")
	click("确认导入")
	catalog := v.History.Catalog()
	if v.busy() || len(catalog.Groups) != 2 || len(catalog.Files) != 4 || !tester.HasText("交付") {
		t.Fatalf("imported wrong group: %v", tester.Texts())
	}
	var target history.Group
	for _, g := range catalog.Groups {
		if g.Name == "交付" {
			target = g
		}
	}
	if target.ID == "" || len(v.Server().Links(share.GroupLinkPath(target))) != 1 {
		t.Fatalf("new group link: %+v", target)
	}
	for _, name := range []string{"a.txt", "sub/a.txt"} {
		row, ok := v.History.Lookup(filepath.Join(root, name))
		if !ok || row.Membership.GroupID != target.ID || row.File.Limits.MaxRequests != 2 || !row.Link.Enabled {
			t.Fatalf("file %q: %+v", name, row)
		}
	}
}

func TestFolderImportOpensEmptyGroupAndOptInMove(t *testing.T) {
	v, files := liveGroup(t)
	g, err := v.History.CreateGroup("公开资料", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(v.Server().Links(share.GroupLinkPath(g))) != 0 {
		t.Fatal("empty group is accessible before import")
	}
	root := filepath.Dir(files[0].Path)
	if err := os.WriteFile(filepath.Join(root, "new.txt"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	tester := folderTester(v, 600, 420)
	click := func(label string) {
		t.Helper()
		clickGroupControl(t, tester, label)
		waitForFolder(t, tester, v.Panel)
	}
	click("添加共享方式")
	if _, ok := tester.AccessByRole(ui.RoleMenuItem, "从文件夹导入"); !ok {
		t.Fatalf("add menu missing: %v", tester.Texts())
	}
	tester.Key(0, ui.KeyEscape)
	click("公开资料 的更多操作")
	click("加入文件")
	if _, ok := tester.AccessByRole(ui.RoleButton, "从文件夹导入"); !ok {
		t.Fatalf("add to group missing: %v", tester.Texts())
	}
	click("取消")
	if !tester.DropFiles(250, 180, root) {
		t.Fatal("drop refused")
	}
	waitForFolder(t, tester, v.Panel)
	// Both the group header and the menu show the destination name.
	for _, control := range []struct {
		role  ui.Role
		label string
	}{{ui.RoleMenuButton, "目标分组"}, {ui.RoleMenuItemRadio, "公开资料"}} {
		item, ok := tester.AccessByRole(control.role, control.label)
		if !ok || item.Offscreen {
			t.Fatalf("missing %s: %v", control.label, tester.Texts())
		}
		tester.ClickAt(item.Bounds.X+item.Bounds.W/2, item.Bounds.Y+item.Bounds.H/2)
	}
	if v.folder.target != g || !tester.HasText("加入后，持有分组链接的人将能下载其中 1 个文件。") {
		t.Fatalf("wrong warning for preselected files: %v", tester.Texts())
	}
	// The warning reduces the scrollable space, but the checklist must stay
	// fully visible in the same footer as the confirmation button.
	checklist, ok := tester.AccessByRole(ui.RoleButton, "查看清单")
	confirm, hasConfirm := tester.AccessByRole(ui.RoleButton, "确认导入")
	heading, hasHeading := tester.AccessByRole(ui.RoleHeading, "从文件夹导入")
	if !ok || !hasConfirm || !hasHeading || checklist.Offscreen || checklist.Bounds.X != heading.Bounds.X ||
		checklist.Bounds.Y != confirm.Bounds.Y || checklist.Bounds.H != confirm.Bounds.H {
		t.Fatalf("misaligned footer: checklist %v, confirm %v, heading %v", checklist.Bounds, confirm.Bounds, heading.Bounds)
	}
	body, ok := tester.AccessByRole(ui.RoleScroll, "")
	if !ok || body.Offscreen {
		t.Fatal("missing folder settings scroll area")
	}
	b := body.Bounds
	tester.Scroll(b.X+b.W/2, b.Y+b.H/2, 0, 600)
	if after, ok := tester.AccessByRole(ui.RoleButton, "查看清单"); !ok || after.Bounds != checklist.Bounds {
		t.Fatalf("scrolling moved the checklist button from %v to %v", checklist.Bounds, after.Bounds)
	}
	click("查看清单")
	click("导入 a.txt")
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if !tester.HasText("加入后，持有分组链接的人将能下载其中 2 个文件。") {
		t.Fatalf("missing notice after explicit move: %v", tester.Texts())
	}
	click("确认导入")
	if len(v.Server().Links(share.GroupLinkPath(g))) != 1 {
		t.Fatal("group is inaccessible after import")
	}
	moved, ok := v.History.Lookup(files[0].Path)
	if !ok || moved.Membership.GroupID != g.ID || moved.Link.ID != files[0].ID || moved.File.Limits != files[0].Limits {
		t.Fatalf("existing item was republished: %+v", moved)
	}
	v.startFolder(root, g, nil, func() {})
	waitForFolder(t, tester, v.Panel)
	if confirm, ok := tester.Access("确认导入"); !ok || !confirm.Disabled {
		t.Fatalf("duplicate import allowed: %v", tester.Texts())
	}
	click("取消")
}

func TestFolderCancelAndServiceStop(t *testing.T) {
	v, _ := liveGroup(t)
	root := folderWithFiles(t, "a.txt")
	tester := folderTester(v, 532, 420)
	before := v.History.Revision()
	if !tester.DropFiles(240, 150, root) {
		t.Fatal("drop refused")
	}
	waitForFolder(t, tester, v.Panel)
	tester.Key(0, ui.KeyEscape)
	tester.Frame()
	if v.busy() || v.History.Revision() != before {
		t.Fatal("Escape published files or left the list blocked")
	}
	v.startFolder(root, history.Group{}, nil, func() {})
	pending := v.folder.scan
	v.ServerStopped()
	<-pending
	tester.Frame()
	if v.busy() || v.History.Revision() != before {
		t.Fatal("old scan changed next service")
	}
}

func TestFolderImportReportsSkippedFilesAndOnlyPublishesValidRows(t *testing.T) {
	v, _ := liveGroup(t)
	root := folderWithFiles(t, "ready.txt", "updated.txt", "gone.txt")
	updated := filepath.Join(root, "updated.txt")
	prior, err := v.Server().Share(updated)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(updated, []byte("a different file"), 0600); err != nil {
		t.Fatal(err)
	}
	tester := folderTester(v, 532, 420)
	v.startFolder(root, history.Group{}, nil, func() {})
	waitForFolder(t, tester, v.Panel)
	if d := v.folder; len(d.issues) != 1 || d.issues[0].Path != updated || d.counts.chosen != 2 {
		t.Fatalf("changed version not flagged: %v", tester.Texts())
	}
	if err := os.Remove(filepath.Join(root, "gone.txt")); err != nil {
		t.Fatal(err)
	}
	clickGroupControl(t, tester, "确认导入")
	waitForFolder(t, tester, v.Panel)
	if !tester.HasText("已导入 1 个文件，跳过 2 个文件或目录。") || !tester.HasText("gone.txt") || !tester.HasText("updated.txt") {
		t.Fatalf("partial result: %v", tester.Texts())
	}
	clickGroupControl(t, tester, "完成")
	original, _ := v.History.Lookup(updated)
	if original.Link.ID != prior.ID || original.Membership.GroupID != "" || len(v.History.Files()) != 4 || v.busy() {
		t.Fatalf("changed file imported or replaced: %+v", original)
	}
}

func TestFolderImportMixedDropKeepsLooseFilesSeparate(t *testing.T) {
	v, _ := liveGroup(t)
	root := folderWithFiles(t, "first")
	second := folderWithFiles(t, "second")
	loose := filepath.Join(t.TempDir(), "loose.txt")
	tester := folderTester(v, 532, 420)
	if !tester.DropFiles(240, 160, loose, root, second, root) {
		t.Fatal("mixed drop refused")
	}
	for _, name := range []string{"交付", "交付 (2)"} {
		waitForFolder(t, tester, v.Panel)
		if v.folder == nil || v.folder.name != name || v.form.open {
			t.Fatalf("expected folder %q, got %v", name, tester.Texts())
		}
		clickGroupControl(t, tester, "确认导入")
	}
	waitForFolder(t, tester, v.Panel)
	if !v.form.open || len(v.form.files) != 1 || v.form.files[0] != loose || len(v.History.Catalog().Groups) != 3 {
		t.Fatalf("mixed selection lost or grouped a loose file: %v", tester.Texts())
	}
}
