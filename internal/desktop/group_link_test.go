package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestLongGroupHeaderLinkCopyAndQR(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	server, err := share.Start(nil, 0, store)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	dir := t.TempDir()
	for i := range 20 {
		path := filepath.Join(dir, fmt.Sprintf("%02d.txt", i))
		if err := os.WriteFile(path, []byte("example"), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := server.Share(path); err != nil {
			t.Fatal(err)
		}
	}
	group, err := store.CreateGroup("资料", store.Files())
	if err != nil {
		t.Fatal(err)
	}
	a := &application{server: server, history: store}
	view := ui.NewTester(a.view, minWindowWidth, minWindowHeight)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatalf("%v, visible text %v", err, view.Texts())
		}
	}
	for _, dark := range []bool{false, true} {
		view.SetDark(dark)
		icon := visibleBounds(t, view, ui.RoleButton, "分享 / 复制 资料 的分组链接")
		badge := visibleBounds(t, view, ui.RoleMenuButton, "共享分组 资料")
		more := visibleBounds(t, view, ui.RoleMenuButton, "资料 的更多操作")
		fileIcon := visibleBounds(t, view, ui.RoleButton, "分享 / 复制 00.txt 的链接")
		fileSwitch := visibleBounds(t, view, ui.RoleSwitch, "共享 00.txt")
		remove := visibleBounds(t, view, ui.RoleButton, "从列表删除 00.txt")
		if icon.X+icon.W >= badge.X || icon.Y != badge.Y || icon.H != badge.H || icon.Y+icon.H >= fileIcon.Y ||
			icon.W != fileIcon.W || icon.H != fileIcon.H || badge.X-icon.X != fileSwitch.X-fileIcon.X {
			t.Fatalf("header actions %v %v do not line up with first file %v %v", icon, badge, fileIcon, fileSwitch)
		}
		if more.X+more.W != remove.X+remove.W {
			t.Fatalf("group menu %v should end at the same edge as file actions %v", more, remove)
		}
	}
	click("分享 / 复制 资料 的分组链接")
	links := server.Links(share.GroupLinkPath(group))
	if len(links) != 1 {
		t.Fatalf("expected a loopback URL for the active group, got %v", links)
	}
	url := links[0].URL
	if !view.HasText("资料 的分组链接") || !view.HasText(url) {
		t.Fatalf("missing group address: %v", view.Texts())
	}
	click("复制 127.0.0.1 的链接")
	if view.Clipboard() != url {
		t.Fatalf("copied %q, want %q", view.Clipboard(), url)
	}
	click("二维码 127.0.0.1")
	visibleBounds(t, view, ui.RoleImage, "链接二维码")
	for _, result := range server.SetGroupSharing(group.ID, false, store.Files()) {
		if result.Err != nil {
			t.Fatal(result.Err)
		}
	}
	view.Frame()
	if a.links.open || view.HasText(url) {
		t.Fatal("the address dialog still offers a link to a closed group")
	}
}
