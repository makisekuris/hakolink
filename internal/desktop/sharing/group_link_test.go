package sharing

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/lan"
	"hakolink/internal/networkview"
	"hakolink/internal/share"
)

func TestPreviewGroupLinkUsesShareAddressOrder(t *testing.T) {
	link := func(network lan.Address) share.Link {
		return share.Link{Network: network, URL: "http://" + network.Prefix.Addr().String() + ":7355/g/example"}
	}
	local := link(lan.Loopback())
	wifi := link(lan.Address{Interface: "en0", Prefix: netip.MustParsePrefix("192.168.1.2/24")})
	tunnel := link(lan.Address{Interface: "utun2", Prefix: netip.MustParsePrefix("10.0.0.2/32"), PointToPoint: true})
	for _, tc := range []struct {
		name       string
		visibility networkview.Visibility
		links      []share.Link
		want       string
	}{
		{"prefer LAN", nil, []share.Link{local, tunnel, wifi}, wifi.URL},
		{"respect settings", networkview.Visibility{"en0": false, "utun2": true}, []share.Link{wifi, tunnel, local}, tunnel.URL},
		{"skip visible loopback", networkview.Visibility{"127.0.0.1": true}, []share.Link{local, wifi}, wifi.URL},
		{"other address only", nil, []share.Link{local, tunnel}, tunnel.URL},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := View{Visibility: tc.visibility, Report: func(title, detail string) { t.Fatalf("%s %s", title, detail) }}
			tester := ui.NewTester(func(c *ui.Context) {
				ui.Button(c, "预览").OnClick(func() { v.previewGroupLink(c, tc.links) })
			}, 320, 180)
			clickGroupControl(t, tester, "预览")
			if got := tester.OpenedURLs(); !slices.Equal(got, []string{tc.want}) {
				t.Fatalf("opened %v, want %s", got, tc.want)
			}
		})
	}
}

func TestGroupLinkFollowsMemberSwitches(t *testing.T) {
	v, _ := liveGroup(t)
	var path, title, previewIssue string
	v.Report = func(name, detail string) {
		if name != "无法预览分组" {
			t.Fatalf("%s %s", name, detail)
		}
		previewIssue = detail
	}
	v.ShowLinks = func(p, name string) { path, title = p, name }
	tester := formTester(v, 532, 540)
	click := func(label string) { t.Helper(); clickGroupControl(t, tester, label) }
	const badgeLabel = "共享分组 资料"
	const copyLink = "分享 / 复制 资料 的分组链接"
	group := v.History.Catalog().Groups[0]
	wantPath := share.GroupLinkPath(group)
	links := v.Server().Links(wantPath)
	if len(links) != 1 {
		t.Fatalf("expected a loopback URL, got %v", links)
	}
	url := links[0].URL
	check := func(status string) {
		t.Helper()
		enabled := status != "未共享"
		badge, ok := tester.AccessByRole(ui.RoleMenuButton, badgeLabel)
		_, hasShare := tester.AccessByRole(ui.RoleButton, copyLink)
		if !ok || badge.Disabled || !strings.HasPrefix(badge.Description, status) || hasShare != enabled ||
			(len(v.Server().Links(wantPath)) > 0) != enabled {
			t.Fatalf("group link enabled=%v: %+v, %v", enabled, badge, tester.Texts())
		}
		resp, err := http.Head(url)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		want := http.StatusNotFound
		if enabled {
			want = http.StatusOK
		}
		if resp.StatusCode != want {
			t.Fatalf("group status %q, copied URL returned %d, want %d", status, resp.StatusCode, want)
		}
	}
	before := v.History.Files()
	check("全部共享")
	if _, ok := tester.AccessByRole(ui.RoleSwitch, "分组链接 资料"); ok || slices.Contains(tester.Texts(), "分组链接") {
		t.Fatal("separate group link controls still present")
	}
	click("资料 的更多操作")
	click("预览分组链接")
	if got := tester.OpenedURLs(); len(got) != 0 || !strings.Contains(previewIssue, "局域网地址") {
		t.Fatalf("preview with only loopback opened %v and reported %q", got, previewIssue)
	}
	click("分组 资料")
	click(copyLink)
	if path != wantPath || title != "资料 的分组链接" || !slices.Equal(before, v.History.Files()) {
		t.Fatalf("share dialog received %q, %q or modified members", path, title)
	}
	click("分组 资料")
	click("共享 a.txt")
	check("部分共享")
	click("资料 的更多操作")
	if _, ok := tester.AccessByRole(ui.RoleMenuItem, "全部共享"); ok {
		t.Fatal("sharing actions duplicated in the group management menu")
	}
	tester.Key(0, ui.KeyEscape)
	click("共享 b.txt")
	check("未共享")
	click("资料 的更多操作")
	if _, ok := tester.Access("预览分组链接"); ok {
		t.Fatal("inactive group has preview")
	}
	tester.Key(0, ui.KeyEscape)
	click("共享 a.txt")
	finishSharing(t, tester, v.Panel)
	check("部分共享")
	click("选择")
	if _, ok := tester.Access(copyLink); ok {
		t.Fatal("selection mode exposed the share button")
	}
	click("取消")
	check("部分共享")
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
	const later = "所选文件可下载时，会自动出现在分组页面上。"
	click("收件人 的更多操作")
	click("加入文件")
	click("选取 a.txt")
	if !tester.HasText(one) {
		t.Fatal("missing warning that the first active file will open the group")
	}
	click("选取 a.txt")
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
	if len(v.Server().Links(files[1].LinkPath)) != 0 || len(v.Server().Links(share.GroupLinkPath(target))) != 0 {
		t.Fatal("assigning a closed file enabled the direct or group link")
	}
	click("共享分组 收件人")
	// The other group's badge has the same text as the menu action.
	on, ok := tester.AccessByRole(ui.RoleMenuItem, "全部共享")
	if !ok || on.Disabled {
		t.Fatalf("group menu unavailable: %+v, %v", on, tester.Texts())
	}
	tester.ClickAt(on.Bounds.X+on.Bounds.W/2, on.Bounds.Y+on.Bounds.H/2)
	finishSharing(t, tester, v.Panel)
	if len(v.Server().Links(files[1].LinkPath)) != 1 || len(v.Server().Links(share.GroupLinkPath(target))) != 1 {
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
