package desktop

import (
	"net/netip"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/uitest"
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
		_, row := v.AccessByRole(ui.RoleGroup, link.Network.DisplayName())
		if row || v.HasText(link.Network.DisplayName()) || v.HasText(link.URL) {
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
		item, ok := v.AccessByRole(ui.RoleGroup, link.Network.DisplayName())
		if !ok || item.Offscreen || item.Bounds.H < 20 || item.Bounds.X != scroll.X {
			t.Fatalf("invalid network link row %q at minimum size: item %v, viewport %v", name, item.Bounds, scroll)
		}
		if button, ok := v.AccessByRole(ui.RoleButton, name); !ok || !button.Focusable {
			t.Fatalf("missing network copy button %q: %+v", name, button)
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
	if err := v.Click("二维码 10.91.0.5"); err != nil {
		t.Fatal(err)
	}
	visibleBounds(t, v, ui.RoleImage, "链接二维码")
	if err := v.Click("收起其他地址"); err != nil {
		t.Fatal(err)
	}
	if _, visible := v.AccessByRole(ui.RoleImage, "链接二维码"); visible || v.HasText("bridge0") || !v.HasText(reveal) {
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

func TestNetworkLinkCopyTargets(t *testing.T) {
	const url = "http://192.168.42.77:7355/s/ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	link := share.Link{Network: lan.Address{Prefix: netip.MustParsePrefix("192.168.42.77/24"), Interface: "en0", Label: "Wi-Fi"}, URL: url}
	a := &application{links: linkDialog{open: true, path: "/s/ABCDEFGHIJKLMNOPQRSTUVWXYZ", title: "项目资料.zip"}}
	v := ui.NewTester(func(c *ui.Context) {
		a.shareLinks(c, func(string) []share.Link { return []share.Link{link} })
	}, 550, 420)

	row := visibleBounds(t, v, ui.RoleGroup, link.Network.DisplayName())
	button := visibleBounds(t, v, ui.RoleButton, url)
	copyButton := visibleBounds(t, v, ui.RoleButton, "复制 192.168.42.77 的链接")
	if button.X < row.X || button.X+button.W > row.X+row.W || button.Y < copyButton.Y+copyButton.H {
		t.Fatalf("URL button %v must fit in row %v below the copy action %v", button, row, copyButton)
	}
	v.SetClipboard("unchanged")
	v.ClickAt(row.X+2, row.Y+row.H/2)
	v.ClickAt(row.X+20, copyButton.Y+copyButton.H/2)
	if got := v.Clipboard(); got != "unchanged" {
		t.Fatalf("clicking the row padding or network name copied %q", got)
	}
	for _, target := range []struct {
		name string
		x, y float32
	}{
		{"copy icon", button.X + 7, button.Y + button.H/2},
		{"URL", button.X + button.W/2, button.Y + button.H/2},
		{"copy text", copyButton.X + copyButton.W/2, copyButton.Y + copyButton.H/2},
	} {
		v.SetClipboard("unchanged")
		v.ClickAt(target.x, target.y)
		if got := v.Clipboard(); got != url {
			t.Fatalf("clicking %s copied %q, want %q", target.name, got, url)
		}
	}
}

func TestNetworkLinkQRPresentation(t *testing.T) {
	const name = "外地项目拍摄照片和视频素材整理归档-旅行计划-打印版.tar.gz"
	const path = "/s/QWERTYUIOPASDFGHJKLZXCVBNM"
	link := share.Link{
		Network: lan.Address{Prefix: netip.MustParsePrefix("192.168.42.77/24"), Interface: "en0"},
		URL:     "http://192.168.42.77:7355" + path,
	}
	a := &application{links: linkDialog{open: true, path: path, title: name}}
	v := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		a.shareLinks(c, func(string) []share.Link { return []share.Link{link} })
	}, 550, 420)
	if err := v.Click("二维码 192.168.42.77"); err != nil {
		t.Fatal(err)
	}
	for _, dark := range []bool{false, true} {
		v.SetDark(dark)
		code := visibleBounds(t, v, ui.RoleImage, "链接二维码")
		title := visibleBounds(t, v, ui.RoleText, name)
		hint := visibleBounds(t, v, ui.RoleText, "扫码设备应处于同一WIFI网络下")
		if title.W > code.W || title.Y < code.Y+code.H || title.Y+title.H > hint.Y {
			t.Fatalf("filename %v should fit between the QR code %v and hint %v", title, code, hint)
		}
		center := ui.Rect{X: code.X + code.W/2 - 12, Y: code.Y + code.H/2 - 12, W: 24, H: 24}
		if !uitest.ContainsInk(v, center, ui.Hex("#9f6844")) || !uitest.ContainsInk(v, code, ui.Hex("#404040")) {
			t.Fatalf("missing center logo or gray code in dark mode %t", dark)
		}
		if dark && (!uitest.ContainsInk(v, code, ui.Hex("#ffffff")) || !uitest.ContainsInk(v, title, ui.Hex("#000000"))) {
			t.Fatal("dark preview should keep a white QR background and black title background")
		}
	}
}

func TestNetworkLinkQRCodeHoverPinAndReenter(t *testing.T) {
	const path = "/r/qr42"
	links := []share.Link{
		{Network: lan.Address{Prefix: netip.MustParsePrefix("192.168.42.77/24"), Interface: "en0"}, URL: "http://192.168.42.77:8080" + path},
		{Network: lan.Address{Prefix: netip.MustParsePrefix("10.18.43.5/20"), Interface: "en5"}, URL: "http://10.18.43.5:8080" + path},
	}
	a := &application{links: linkDialog{open: true, path: path, title: "接收链接 · qr42"}}
	v := ui.NewTester(func(c *ui.Context) {
		if a.links.open {
			a.shareLinks(c, func(string) []share.Link { return links })
		}
	}, 550, 420)
	v.SetClipboard("unchanged")
	first, second := links[0], links[1]
	qrButton := func(link share.Link) ui.AccessInfo {
		t.Helper()
		button, ok := v.AccessByRole(ui.RoleButton, "二维码 "+link.Network.Prefix.Addr().String())
		if !ok || !button.Focusable || button.Offscreen {
			t.Fatalf("missing QR button for %s: %+v", link.URL, button)
		}
		return button
	}
	check := func(wantURL string) {
		t.Helper()
		preview, visible := v.AccessByRole(ui.RoleImage, "链接二维码")
		if visible != (wantURL != "") || visible && (preview.Description != wantURL || preview.Offscreen) {
			t.Fatalf("QR preview: %+v, want %q", preview, wantURL)
		}
		subtitle, found := v.Find("扫码设备应处于同一WIFI网络下")
		if found != visible || found && subtitle.Y < preview.Bounds.Y+preview.Bounds.H {
			t.Fatalf("expected the Wi-Fi hint below the QR code: subtitle %v, preview %v", subtitle, preview.Bounds)
		}
		if _, found := v.AccessByRole(ui.RoleText, a.links.title); found != visible {
			t.Fatalf("receive session title visibility should follow the preview: %v", v.Texts())
		}
		for _, link := range links {
			button := qrButton(link)
			if button.Expanded != (link.URL == wantURL) {
				t.Fatalf("%s expanded=%v, expected preview for %q", link.URL, button.Expanded, wantURL)
			}
			if button.Expanded && (preview.Bounds.X+preview.Bounds.W >= button.Bounds.X || preview.Bounds.W != preview.Bounds.H) {
				t.Fatalf("expected a square QR code to the left of %v, got %v", button.Bounds, preview.Bounds)
			}
		}
	}
	hover := func(link share.Link) {
		b := qrButton(link).Bounds
		v.Move(b.X+b.W/2, b.Y+b.H/2)
	}
	click := func(link share.Link) {
		t.Helper()
		if err := v.Click(qrButton(link).Name); err != nil {
			t.Fatal(err)
		}
	}
	check("")
	hover(first)
	check(first.URL)
	v.Move(1, 1)
	check("")
	hover(second)
	check(second.URL)
	click(second)
	v.Move(1, 1)
	check(second.URL)
	click(first)
	check(first.URL)
	click(first)
	check("")
	// A new frame under a stationary pointer must not reopen the preview.
	v.Frame()
	check("")
	v.Move(1, 1)
	hover(first)
	check(first.URL)
	v.Move(1, 1)
	check("")
	if v.Clipboard() != "unchanged" {
		t.Fatal("using the QR controls copied a link")
	}

	click(second)
	links = links[:1]
	v.Frame()
	check("")
	hover(first)
	check(first.URL)
	links = nil
	v.Frame()
	check("")
	if a.links.open || a.toast != "链接已失效" {
		t.Fatalf("invalid link did not dismiss the dialog: open=%t toast=%q", a.links.open, a.toast)
	}
}
