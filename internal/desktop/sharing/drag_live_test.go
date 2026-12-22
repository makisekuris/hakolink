package sharing

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestDragFromLiveShareControlsDoesNotMoveFile(t *testing.T) {
	v, _ := liveGroup(t)
	if _, err := v.History.CreateGroup("目标", nil); err != nil {
		t.Fatal(err)
	}
	view := folderTester(v, 532, 420)
	before := v.History.Files()
	for _, label := range []string{"分享 / 复制 a.txt 的链接", "共享 a.txt"} {
		dragControl(t, view, label, "分组 目标")
		if v.groupEdit.open || !slices.Equal(v.History.Files(), before) {
			t.Fatalf("dragging %q moved or changed a share: %v", label, view.Texts())
		}
	}
}

func TestDragLiveMemberConfirmsMoveAndUndoWithoutRestoringOldURLs(t *testing.T) {
	v, files := liveGroup(t)
	server := v.Server()
	if err := server.Revoke(files[1].ID); err != nil {
		t.Fatal(err)
	}
	source := v.History.Catalog().Groups[0]
	target, err := v.History.CreateGroup("目标", nil)
	if err != nil {
		t.Fatal(err)
	}
	before := v.History.Files()
	index := slices.IndexFunc(before, func(row history.Summary) bool { return row.File.Path == files[0].Path })
	page := server.Links(share.GroupLinkPath(source))[0].URL
	direct := server.Links(files[0].LinkPath)[0].URL
	original := page + "/files/" + before[index].Membership.EntryKey
	checkURL := func(url string, status int) {
		t.Helper()
		res, err := http.Head(url)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != status {
			t.Fatalf("HEAD %s returned %d, want %d", url, res.StatusCode, status)
		}
	}
	checkURL(original, http.StatusOK)
	view := folderTester(v, 532, 420)
	drop := func() {
		t.Helper()
		dragLabel(t, view, "查看 a.txt 的详情", "分组 目标")
		text := strings.Join(view.Texts(), " ")
		if !view.Focused("取消") || !view.HasText("确认移动") || !strings.Contains(text, "下载其中 1 个文件") ||
			!strings.Contains(text, "原分组") || !strings.Contains(text, "原链接") ||
			!slices.Equal(before, v.History.Files()) {
			t.Fatalf("move needs confirmation before changing access: %v", text)
		}
	}
	drop()
	view.Key(0, ui.KeyEnter)
	if v.groupEdit.open || !slices.Equal(before, v.History.Files()) {
		t.Fatal("Enter must cancel a move with access changes")
	}
	drop()
	clickGroupControl(t, view, "确认移动")
	moved := v.History.Files()[index]
	if moved.Membership.GroupID != target.ID || moved.Membership.EntryKey == before[index].Membership.EntryKey {
		t.Fatalf("invalid destination membership: %+v", moved.Membership)
	}
	checkURL(original, http.StatusNotFound)
	checkURL(page, http.StatusNotFound)
	checkURL(direct, http.StatusOK)
	second := server.Links(share.GroupLinkPath(target))[0].URL + "/files/" + moved.Membership.EntryKey
	checkURL(second, http.StatusOK)

	clickGroupControl(t, view, "撤销")
	if !view.Focused("取消") || !view.HasText("确认撤销") || v.History.Files()[index] != moved {
		t.Fatalf("undo must confirm restoring the original group's access: %v", view.Texts())
	}
	clickGroupControl(t, view, "确认撤销")
	restored := v.History.Files()
	checkURL(original, http.StatusNotFound)
	checkURL(second, http.StatusNotFound)
	checkURL(page+"/files/"+restored[index].Membership.EntryKey, http.StatusOK)
	checkURL(direct, http.StatusOK)
	restored[index].Membership.EntryKey = before[index].Membership.EntryKey
	if !slices.Equal(before, restored) {
		t.Fatalf("unexpected changes to file generations, links or history: %+v", restored)
	}
}

func TestDragSelectionCountsOnlyChangesAndRejectsStaleDestination(t *testing.T) {
	v, files := liveGroup(t)
	b, _ := v.History.Lookup(files[1].Path)
	target, err := v.History.CreateGroup("目标", []history.Summary{b})
	if err != nil {
		t.Fatal(err)
	}
	view := folderTester(v, 640, 480)
	clickGroupControl(t, view, "选择")
	clickGroupControl(t, view, "全选文件")
	before := v.History.Files()
	dragLabel(t, view, "切换选择 a.txt", "分组 目标")
	if !view.HasText("将 1 个文件移至「目标」") || !strings.Contains(strings.Join(view.Texts(), " "), "下载其中 1 个文件") {
		t.Fatalf("already grouped members counted twice: %v", view.Texts())
	}
	clickGroupControl(t, view, "取消")
	if len(v.selected) != 2 || !slices.Equal(v.History.Files(), before) {
		t.Fatal("cancelling lost the selection or changed membership")
	}
	dragLabel(t, view, "切换选择 a.txt", "分组 目标")
	if err := v.History.RenameGroup(target.ID, "另一个名称"); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	clickGroupControl(t, view, "确认移动")
	if v.groupEdit.issue == "" || !v.groupEdit.open || len(v.selected) != 2 || !slices.Equal(v.History.Files(), before) {
		t.Fatalf("stale destination was not rejected: %v", view.Texts())
	}
}

func TestDragWaitingAndOfflineSharesRequireConfirmation(t *testing.T) {
	v, _ := liveGroup(t)
	if _, err := v.History.CreateGroup("目标", nil); err != nil {
		t.Fatal(err)
	}
	for _, offline := range []bool{false, true} {
		if offline {
			v.Server = func() *share.Server { return nil }
		}
		view := ui.NewTester(func(c *ui.Context) {
			c.SetTheme(components.Theme(c.Theme()))
			files := v.Files()
			files[0].Source.Kind = share.SourceWaiting
			v.List(c, files, false)
			v.Dialogs(c, files)
		}, 532, 420)
		dragLabel(t, view, "查看 a.txt 的详情", "分组 目标")
		text := strings.Join(view.Texts(), " ")
		if !view.HasText("确认移动") || !strings.Contains(text, "恢复共享后") || strings.Contains(text, "下载其中") {
			t.Fatalf("unexpected availability warning (offline=%v): %s", offline, text)
		}
		view.Key(0, ui.KeyEscape)
	}
}

func TestExternalDropOverGroupOnlyPrefillsDestination(t *testing.T) {
	v, files := liveGroup(t)
	view := folderTester(v, 532, 420)
	before := v.History.Files()
	target := v.History.Catalog().Groups[0]
	group := dragBounds(t, view, "分组 资料")
	x, y := group.X+group.W/2, group.Y+group.H/2
	if !view.DropFiles(x, y, files[0].Path) || !v.form.open || v.form.target != target || !view.HasText("完成") {
		t.Fatalf("existing member did not use the duplicate preview: %v", view.Texts())
	}
	clickGroupControl(t, view, "取消添加")
	dir := t.TempDir()
	if !view.DropFiles(x, y, dir) || v.folder == nil {
		t.Fatalf("external folder did not open import preview: %v", view.Texts())
	}
	waitForFolder(t, view, v.Panel)
	if v.folder.target != target || !slices.Equal(before, v.History.Files()) {
		t.Fatal("folder preview lost the target or changed membership")
	}
}
