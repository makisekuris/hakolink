package desktop

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestEmptyGroupLinkCopyAndQR(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.CreateGroup("资料", nil); err != nil {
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
	a := &application{server: server, history: store}
	view := ui.NewTester(a.view, minWindowWidth, minWindowHeight)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatalf("%v, visible text %v", err, view.Texts())
		}
	}
	click("分组链接 资料")
	click("分享 / 复制 资料 的分组链接")
	group := store.Catalog().Groups[0]
	url := server.Links(share.GroupLinkPath(group))[0].URL
	if !view.HasText("资料 的分组链接") || !view.HasText(url) {
		t.Fatalf("missing group address: %v", view.Texts())
	}
	click("复制 127.0.0.1 的链接")
	if view.Clipboard() != url {
		t.Fatalf("copied %q, want %q", view.Clipboard(), url)
	}
	click("二维码 127.0.0.1")
	visibleBounds(t, view, ui.RoleImage, "链接二维码")
}
