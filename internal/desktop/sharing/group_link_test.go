package sharing

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

func TestGroupLinkControlsAreIndependentOfFileSharing(t *testing.T) {
	v, files := liveGroup(t)
	var path, title string
	v.ShowLinks = func(p, name string) { path, title = p, name }
	tester := formTester(v, 532, 540)
	click := func(label string) { t.Helper(); clickGroupControl(t, tester, label) }
	const toggle = "分组链接 资料"
	const preview = "预览 资料 的分组链接"
	const copyLink = "分享 / 复制 资料 的分组链接"
	check := func(enabled bool) {
		t.Helper()
		sw, ok := tester.AccessByRole(ui.RoleSwitch, toggle)
		_, hasPreview := tester.Access(preview)
		_, hasShare := tester.Access(copyLink)
		if !ok || sw.Disabled || !sw.Focusable || sw.Checked != enabled || hasPreview != enabled || hasShare != enabled {
			t.Fatalf("group link enabled=%v: %+v, %v", enabled, sw, tester.Texts())
		}
	}
	before := v.History.Files()
	check(false)
	click(toggle)
	check(true)
	group := v.History.Catalog().Groups[0]
	link := v.Server().Links(share.GroupLinkPath(group))[0]
	click(preview)
	if got := tester.OpenedURLs(); !slices.Equal(got, []string{link.URL}) {
		t.Fatalf("preview opened %v", got)
	}
	click(copyLink)
	if path != share.GroupLinkPath(group) || title != "资料 的分组链接" {
		t.Fatalf("share dialog received %q, %q", path, title)
	}
	click("分组 资料")
	click(toggle)
	check(false)
	if !slices.Equal(before, v.History.Files()) || len(v.Server().Links(files[0].LinkPath)) != 1 ||
		len(v.Server().Links(path)) != 0 || !tester.HasText("重新打开后，原链接仍然有效") {
		t.Fatalf("closing the group link changed files or left the page open: %v", tester.Texts())
	}
	click(toggle)
	click("共享分组 资料")
	click("全部关闭")
	finishBatch(t, tester, v.Panel)
	check(true)
	if !tester.HasText("未共享") || len(v.Server().Links(path)) != 1 || len(v.Server().Links(files[0].LinkPath)) != 0 {
		t.Fatalf("closing files changed the group link: %v", tester.Texts())
	}
	click("选择")
	if _, ok := tester.Access(toggle); ok {
		t.Fatal("selection mode exposed group publication controls")
	}
	click("取消")
	check(true)
	v.Server = func() *share.Server { return nil }
	stopped := formTester(v, 532, 420)
	if sw, ok := stopped.AccessByRole(ui.RoleSwitch, toggle); !ok || !sw.Disabled || !sw.Checked || stopped.HasText("预览") {
		t.Fatalf("stopped service: %+v, %v", sw, stopped.Texts())
	}
}

func TestGroupLinkNoticeForAddAndMove(t *testing.T) {
	v, files := liveGroup(t)
	target, err := v.History.CreateGroup("收件人", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Server().Revoke(files[1].ID); err != nil {
		t.Fatal(err)
	}
	tester := formTester(v, 532, 540)
	click := func(label string) { t.Helper(); clickGroupControl(t, tester, label) }
	const one = "加入后，持有分组链接的人将能下载其中 1 个文件。"
	const later = "分组链接已打开，所选文件在可下载时会出现在列表中。"
	click("加入文件到 收件人")
	click("选取 a.txt")
	if tester.HasText(one) || tester.HasText(later) {
		t.Fatal("closed group displayed an access warning")
	}
	click("取消")
	click("分组链接 收件人")
	click("加入文件到 收件人")
	click("选取 b.txt")
	if !tester.HasText(later) {
		t.Fatalf("missing notice for inactive file: %v", tester.Texts())
	}
	click("选取 a.txt")
	if !tester.HasText(one) {
		t.Fatalf("inactive file included in access count: %v", tester.Texts())
	}
	click("选取 a.txt")
	click("确认加入")
	if len(v.Server().Links(files[1].LinkPath)) != 0 {
		t.Fatal("assigning a closed file to an open group enabled its direct link")
	}
	// Both files will be selected, but b.txt is already in the destination.
	click("共享分组 收件人")
	on, ok := tester.AccessByRole(ui.RoleMenuItem, "全部共享")
	if !ok || on.Disabled {
		t.Fatalf("group menu unavailable: %+v, %v", on, tester.Texts())
	}
	// The other group's badge also displays 全部共享.
	tester.ClickAt(on.Bounds.X+on.Bounds.W/2, on.Bounds.Y+on.Bounds.H/2)
	finishBatch(t, tester, v.Panel)
	if len(v.Server().Links(files[1].LinkPath)) != 1 {
		t.Fatalf("reopening a member did not restore its direct link: %v", tester.Texts())
	}
	click("选择")
	click("全选文件")
	click("加入分组")
	click("收件人")
	if !tester.HasText(one) {
		t.Fatalf("missing move notice: %v", tester.Texts())
	}
	click("确认移动")
	for _, row := range v.History.Files() {
		if row.Membership.GroupID != target.ID {
			t.Fatal("move required another confirmation")
		}
	}
}
