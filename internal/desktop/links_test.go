package desktop

import (
	"net/netip"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/lan"
	"hakolink/internal/share"
)

func TestNetworkLinkChoicesAtMinimumSize(t *testing.T) {
	const path = "/r/M8kQ"
	a := &application{links: linkDialog{open: true, path: path, title: "接收链接 · M8kQ"}}
	addresses := []lan.Address{
		{Prefix: netip.MustParsePrefix("192.168.42.77/24"), Interface: "en0", Label: "Wi-Fi"},
		{Prefix: netip.MustParsePrefix("10.18.43.5/20"), Interface: "en5", Label: "有线网络"},
		{Prefix: netip.MustParsePrefix("172.20.10.3/28"), Interface: "bridge0", Label: "bridge0"},
		{Prefix: netip.MustParsePrefix("10.91.0.5/30"), Interface: "utun2", Label: "utun2"},
		{Prefix: netip.MustParsePrefix("10.0.1.2/16"), Interface: "eth1", Label: "eth1"},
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
	for _, want := range []string{"Wi-Fi · en0", "有线网络 · en5", "bridge0", "192.168.42.0/24", "10.18.32.0/20", "172.20.10.0/28"} {
		if !v.HasText(want) {
			t.Fatalf("missing network information %q: %v", want, v.Texts())
		}
	}
	scroll, ok := v.AccessByRole(ui.RoleScroll, "")
	if !ok {
		t.Fatal("missing scrollable list of network links")
	}
	for i, link := range links {
		if i == 3 {
			v.Scroll(275, 230, 0, 1000)
		}
		name := "复制 " + link.Network.Prefix.Addr().String() + " 的链接"
		item, ok := v.AccessByRole(ui.RoleButton, name)
		if !ok || !item.Focusable || item.Offscreen || item.Bounds.H < 20 ||
			item.Bounds.X != scroll.Bounds.X || item.Bounds.W != scroll.Bounds.W {
			t.Fatalf("%q must fill the scroll viewport at minimum size: item %v, viewport %v", name, item.Bounds, scroll.Bounds)
		}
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
	v.Key(0, ui.KeyEscape)
	if a.links.open {
		t.Fatal("Escape did not dismiss the link dialog")
	}
}
