package settings

import (
	"errors"
	"net/netip"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/lan"
	"hakolink/internal/share"
)

func TestSettingsScrollKeepsFooterVisible(t *testing.T) {
	const lastSetting = "启动失败：无法绑定端口"
	v := View{
		Panel:             &Panel{Port: share.DefaultPort},
		StartErr:          errors.New("无法绑定端口"),
		NotificationIssue: strings.Repeat("系统通知当前不可用。", 35),
		Version:           func(c *ui.Context) { ui.Text(c, "v0.1.0") },
	}
	v.Show()
	v.form.issue = "无法保存设置：" + strings.Repeat("目标目录不可写。", 20)
	view := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		v.Dialog(c)
	}, 550, 420)

	bounds := func(role ui.Role, label string) ui.Rect {
		t.Helper()
		item, ok := view.AccessByRole(role, label)
		if !ok || item.Offscreen {
			t.Fatalf("%q is not visible: %v", label, view.Texts())
		}
		return item.Bounds
	}
	dialog := bounds(ui.RoleDialog, "设置")
	title := bounds(ui.RoleHeading, "设置")
	port := bounds(ui.RoleTextField, "首选 HTTP 端口")
	cancel := bounds(ui.RoleButton, "取消")
	save := bounds(ui.RoleButton, "保存设置")
	if cancel.Y+cancel.H > dialog.Y+dialog.H || save.Y+save.H > dialog.Y+dialog.H {
		t.Fatalf("footer extends outside the dialog: dialog %v, cancel %v, save %v", dialog, cancel, save)
	}

	view.Scroll(dialog.X+dialog.W/2, title.Y+title.H+50, 0, 2000)
	if got, ok := view.AccessByRole(ui.RoleTextField, "首选 HTTP 端口"); ok && !got.Offscreen && got.Bounds == port {
		t.Fatal("settings content did not scroll")
	}
	if got := bounds(ui.RoleAlert, lastSetting); got.Y+got.H >= cancel.Y {
		t.Fatalf("last setting extends into the footer: setting %v, footer %v", got, cancel)
	}
	if got := bounds(ui.RoleHeading, "设置"); got != title {
		t.Fatalf("the title moved on scroll: %v to %v", title, got)
	}
	if got := bounds(ui.RoleButton, "取消"); got != cancel {
		t.Fatalf("cancel moved on scroll: %v to %v", cancel, got)
	}
	if got := bounds(ui.RoleButton, "保存设置"); got != save {
		t.Fatalf("save moved on scroll: %v to %v", save, got)
	}
	if err := view.Click("取消"); err != nil {
		t.Fatal(err)
	}
	if v.Open {
		t.Fatal("cancel did not dismiss settings after scrolling")
	}
}

func TestServiceAddressesAlignIPColumn(t *testing.T) {
	addresses := []lan.Address{
		{Prefix: netip.MustParsePrefix("192.168.100.231/24"), Interface: "en0", Label: "Wi-Fi"},
		{Prefix: netip.MustParsePrefix("10.0.0.2/24"), Interface: "en9", Label: "有线网络"},
		lan.Loopback(),
	}
	view := ui.NewTester(func(c *ui.Context) {
		ui.Row(c).Fill().Padding(12).Children(func() { serviceAddresses(c, addresses) })
	}, 325, 120)
	for _, address := range addresses {
		name, hasName := view.Find(address.DisplayName())
		ip, hasIP := view.Find(address.Prefix.Addr().String())
		if !hasName || !hasIP || name.X <= 12 || name.X+name.W >= ip.X || ip.X+ip.W != 325-12 {
			t.Errorf("network row %q: name %v, IP %v", address.DisplayName(), name, ip)
		}
	}
}
