package settings

import (
	"fmt"
	"maps"
	"net/netip"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/lan"
	"hakolink/internal/networkview"
)

func TestManageNetworkVisibility(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() {
		if err := preferences.Delete(preferencesKey); err != nil {
			t.Error(err)
		}
		mygo.App.SetPath(mygo.PathUserData, "")
	})
	// Older preferences have no visibility overrides.
	dir := t.TempDir()
	if err := preferences.Set(preferencesKey, transferPreferences{Port: 8000, Directory: dir}); err != nil {
		t.Fatal(err)
	}
	addresses := []lan.Address{
		{Prefix: netip.MustParsePrefix("10.0.0.4/32"), Interface: "utun2"},
		{Prefix: netip.MustParsePrefix("192.168.1.2/24"), Interface: "en0", Label: "Wi-Fi"},
		lan.Loopback(),
	}
	v := View{Panel: &Panel{}, Version: func(*ui.Context) {}}
	v.LoadPreferences()
	v.Show()
	view := ui.NewTester(func(c *ui.Context) {
		if v.Open {
			ui.Modal(c.Key("settings"), &v.Open, func() {
				v.runningService(c, addresses)
				v.footer(c)
			}).Width(570).Label("设置")
			v.addressDialog(c)
		}
	}, 600, 420)
	click := func(label string) {
		t.Helper()
		if err := view.Click(label); err != nil {
			t.Fatalf("click %q: %v, controls %v", label, err, view.Texts())
		}
	}
	const manage = "管理地址…"
	const wifi = "默认显示 Wi-Fi · en0"
	const vpn = "默认显示 utun2"
	if _, ok := view.AccessByRole(ui.RoleCheckBox, wifi); ok {
		t.Fatal("the settings dialog should only preview addresses")
	}
	if !view.HasText("192.168.1.2") || view.HasText("10.0.0.4") || view.HasText("仅本机") {
		t.Fatalf("default addresses: %v", view.Texts())
	}
	click(manage)
	if _, ok := view.AccessByRole(ui.RoleDialog, "管理地址"); !ok {
		t.Fatalf("address picker did not open a separate dialog: %v", view.Texts())
	}
	if _, ok := view.AccessByRole(ui.RoleButton, "保存设置"); ok {
		t.Fatal("parent settings controls were accessible through the address picker")
	}
	for name, checked := range map[string]bool{"Wi-Fi · en0": true, "utun2": false, "仅本机": false} {
		box, ok := view.AccessByRole(ui.RoleCheckBox, "默认显示 "+name)
		if !ok || !box.Focusable || box.Checked != checked {
			t.Fatalf("default selection for %s: %+v", name, box)
		}
	}
	click(vpn)
	view.Key(0, ui.KeyEscape)
	if !v.Open || !view.Focused(manage) || view.HasText("10.0.0.4") {
		t.Fatalf("Escape should return to the unchanged settings dialog: %v", view.Texts())
	}
	view.Key(0, ui.KeyEnter)
	click(vpn)
	click(wifi)
	click("确定")
	if !view.HasText("10.0.0.4") || view.HasText("192.168.1.2") || !view.HasText(manage) || len(v.Visibility) != 0 {
		t.Fatalf("preview changed saved settings or showed incorrect addresses: %v, %v", v.Visibility, view.Texts())
	}
	click(manage)
	click(wifi)
	click("取消")
	if !v.Open || !view.HasText("10.0.0.4") || view.HasText("192.168.1.2") {
		t.Fatalf("cancel in the child dialog lost the previous selection: %v", view.Texts())
	}
	click("保存设置")
	v.Panel = &Panel{}
	v.LoadPreferences()
	want := networkview.Visibility{"utun2": true, "en0": false}
	if v.Port != 8000 || v.Directory != dir || !maps.Equal(v.Visibility, want) {
		t.Fatalf("reloaded settings: %+v", v.Panel)
	}
	addresses[0].Prefix = netip.MustParsePrefix("10.2.3.4/32")
	v.Show()
	view.Frame()
	if !view.HasText("10.2.3.4") || view.HasText("192.168.1.2") {
		t.Fatalf("saved selection did not follow the interface: %v", view.Texts())
	}
	click(manage)
	click(vpn)
	click("确定")
	if !view.HasText("仅本机") || view.HasText("10.2.3.4") {
		t.Fatalf("empty selection should still show the local address: %v", view.Texts())
	}
	click("取消")
	v.Show()
	view.Frame()
	if !maps.Equal(v.Visibility, want) || !view.HasText("10.2.3.4") || view.HasText("仅本机") {
		t.Fatalf("cancel changed address preferences: %v, %v", v.Visibility, view.Texts())
	}
}

func TestAddressDialogScroll(t *testing.T) {
	v := View{Panel: &Panel{}, Version: func(*ui.Context) {}}
	v.Show()
	picker := &v.form.picker
	picker.open = true
	picker.visibility = networkview.Visibility{}
	for i := range 24 {
		picker.addresses = append(picker.addresses, lan.Address{
			Interface: fmt.Sprintf("utun%d", i),
			Prefix:    netip.MustParsePrefix(fmt.Sprintf("10.0.0.%d/32", i+1)),
		})
	}
	view := ui.NewTester(v.Dialog, 600, 420)
	done, ok := view.AccessByRole(ui.RoleButton, "确定")
	if !ok || done.Offscreen {
		t.Fatal("the address dialog actions should remain visible")
	}
	view.Scroll(300, 210, 0, 2000)
	if after, ok := view.AccessByRole(ui.RoleButton, "确定"); !ok || after.Bounds != done.Bounds {
		t.Fatal("scrolling moved the address dialog actions")
	}
	if err := view.Click("默认显示 utun23"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("确定"); err != nil {
		t.Fatal(err)
	}
	if !v.Open || !v.form.visibility["utun23"] || len(v.Visibility) != 0 {
		t.Fatalf("confirming a scrolled selection should only update the draft: %+v", v.form)
	}
}
