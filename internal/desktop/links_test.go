package desktop

import (
	"net/netip"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/lan"
	"hakolink/internal/networkview"
	"hakolink/internal/share"
)

func TestNetworkLinkChoicesAtMinimumSize(t *testing.T) {
	const path = "/r/M8kQ"
	a := &application{links: linkDialog{open: true, path: path, title: "接收链接 · M8kQ"}}
	addresses := []lan.Address{
		{Prefix: netip.MustParsePrefix("192.168.42.77/24"), Interface: "en0", Label: "Wi-Fi"},
		{Prefix: netip.MustParsePrefix("10.18.43.5/20"), Interface: "en5", Label: "有线网络"},
		{Prefix: netip.MustParsePrefix("10.0.1.2/16"), Interface: "eth1", Label: "eth1"},
		{Prefix: netip.MustParsePrefix("172.20.10.3/28"), Interface: "bridge0", Label: "bridge0"},
		{Prefix: netip.MustParsePrefix("10.91.0.5/30"), Interface: "utun2", Label: "utun2"},
		lan.Loopback(),
	}
	var links []share.Link
	for _, address := range addresses {
		links = append(links, share.Link{Network: address, URL: "http://" + address.Prefix.Addr().String() + ":8080" + path})
	}
	v := ui.NewTester(func(c *ui.Context) {
		if a.links.open {
			a.shareLinks(c, func(request string) []share.Link {
				if path != request {
					t.Fatalf("dialog requested %q, want %q", request, path)
				}
				return links
			})
		}
	}, 550, 420)
	const reveal = "其他地址（3）"
	for _, link := range links[:3] {
		if !v.HasText(link.Network.DisplayName()) || !v.HasText(link.URL) {
			t.Fatalf("missing LAN link %s: %v", link.URL, v.Texts())
		}
	}
	for _, link := range links[3:] {
		_, button := v.AccessByRole(ui.RoleButton, "复制 "+link.Network.Prefix.Addr().String()+" 的链接")
		if button || v.HasText(link.Network.DisplayName()) || v.HasText(link.URL) {
			t.Fatalf("collapsed network still visible: %v", v.Texts())
		}
	}
	if disclosure, ok := v.AccessByRole(ui.RoleDisclosure, reveal); !ok || !disclosure.Focusable || disclosure.Expanded {
		t.Fatalf("missing accessible control for additional addresses: %+v", disclosure)
	}
	if err := v.Click(reveal); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Wi-Fi · en0", "有线网络 · en5", "bridge0", "192.168.42.0/24", "10.18.32.0/20", "172.20.10.0/28"} {
		if !v.HasText(want) {
			t.Fatalf("missing network information %q: %v", want, v.Texts())
		}
	}
	scroll := visibleBounds(t, v, ui.RoleScroll, "")
	title := visibleBounds(t, v, ui.RoleHeading, a.links.title)
	closeButton := visibleBounds(t, v, ui.RoleButton, "关闭分享窗口")
	checkAlignment(t, "link list left edge", title.X, scroll.X)
	checkAlignment(t, "link dialog header", title.Y+title.H/2, closeButton.Y+closeButton.H/2)
	for i, link := range links {
		if i == 3 {
			v.Scroll(275, 230, 0, 1000)
		}
		name := "复制 " + link.Network.Prefix.Addr().String() + " 的链接"
		item, ok := v.AccessByRole(ui.RoleButton, name)
		if !ok || !item.Focusable || item.Offscreen || item.Bounds.H < 20 || item.Bounds.X != scroll.X {
			t.Fatalf("invalid network link %q at minimum size: item %v, viewport %v", name, item.Bounds, scroll)
		}
		checkAlignment(t, "link right edge", closeButton.X+closeButton.W, item.Bounds.X+item.Bounds.W)
		if err := v.Click(link.URL); err != nil {
			t.Fatal(err)
		}
		if got := v.Clipboard(); got != link.URL {
			t.Fatalf("copied %q from row %d, want %q", got, i, link.URL)
		}
	}
	if !v.HasText("仅本机") || !v.HasText("127.0.0.0/8") {
		t.Fatalf("loopback scope missing: %v", v.Texts())
	}
	if err := v.Click("收起其他地址"); err != nil {
		t.Fatal(err)
	}
	if v.HasText("bridge0") || !v.HasText(reveal) {
		t.Fatalf("did not collapse the additional addresses: %v", v.Texts())
	}
	visibleBounds(t, v, ui.RoleButton, "复制 192.168.42.77 的链接")
	v.Key(0, ui.KeyEscape)
	if a.links.open {
		t.Fatal("Escape did not dismiss the link dialog")
	}

	wifi, tunnel := links[0], links[4]
	a.settings.Visibility = networkview.Visibility{wifi.Network.Interface: false, tunnel.Network.Interface: true}
	a.links.open = true
	v.Frame()
	if v.HasText(wifi.URL) || !v.HasText(tunnel.URL) {
		t.Fatalf("dialog ignored interface preferences: %v", v.Texts())
	}
	if err := v.Click(tunnel.URL); err != nil || v.Clipboard() != tunnel.URL {
		t.Fatalf("copying the preferred tunnel link: clipboard %q, error %v", v.Clipboard(), err)
	}
}
