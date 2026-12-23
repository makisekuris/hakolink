package settings

import (
	"errors"
	"net/netip"
	"path/filepath"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/lan"
	"hakolink/internal/share"
)

func TestOpenDataDirectoryUsesAppPathAndPreservesDraft(t *testing.T) {
	dataDir := t.TempDir()
	receiveDir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dataDir)
	t.Cleanup(func() { mygo.App.SetPath(mygo.PathUserData, "") })

	var opened, issueTitle, issueDetail string
	var openErr error
	v := View{
		Panel: &Panel{Port: share.DefaultPort, Directory: receiveDir},
		OpenFolder: func(path string) error {
			opened = path
			return openErr
		},
		Report:  func(title, detail string) { issueTitle, issueDetail = title, detail },
		Version: func(*ui.Context) {},
	}
	v.Show()
	v.form.port = "8123"
	draft := filepath.Join(receiveDir, "draft")
	v.form.directory = draft
	view := ui.NewTester(v.Dialog, 600, 420)

	body, ok := view.AccessByRole(ui.RoleScroll, "")
	if !ok {
		t.Fatal("settings body is not scrollable")
	}
	view.Scroll(body.Bounds.X+body.Bounds.W/2, body.Bounds.Y+body.Bounds.H/2, 0, 1000)
	button, ok := view.AccessByRole(ui.RoleButton, "打开数据目录")
	if !ok || button.Offscreen || !button.Focusable || opened != "" {
		t.Fatalf("data directory button: %+v, opened %q before activation", button, opened)
	}
	if err := view.Click("打开数据目录"); err != nil {
		t.Fatal(err)
	}
	if opened != dataDir || issueTitle != "" || issueDetail != "" {
		t.Fatalf("opened %q, draft directory %q, issue %q %q", opened, v.form.directory, issueTitle, issueDetail)
	}
	if !v.Open || v.form.port != "8123" || v.form.directory != draft {
		t.Fatalf("opening data directory changed Settings draft: open=%t, port=%q, directory=%q", v.Open, v.form.port, v.form.directory)
	}

	openErr = errors.New("存储卷已断开")
	view.Key(0, ui.KeyEnter)
	if issueTitle != "无法打开数据目录" || issueDetail != openErr.Error() || !v.Open {
		t.Fatalf("keyboard open failure: title %q, detail %q, dialog open %t", issueTitle, issueDetail, v.Open)
	}
}

func TestSettingsScrollKeepsFooterVisible(t *testing.T) {
	const lastSetting = "启动失败：无法绑定端口"
	v := View{
		Panel:             &Panel{Port: share.DefaultPort},
		StartErr:          errors.New("无法绑定端口"),
		NotificationIssue: strings.Repeat("系统通知当前不可用。", 35),
		Version:           func(c *ui.Context) { ui.Text(c, "v0.1.0") },
	}
	v.Show()
	v.form.issue = func() string { return "无法保存设置：" + strings.Repeat("目标目录不可写。", 20) }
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
		name, hasName := view.Find(locales.NetworkName(address))
		ip, hasIP := view.Find(address.Prefix.Addr().String())
		if !hasName || !hasIP || name.X <= 12 || name.X+name.W >= ip.X || ip.X+ip.W != 325-12 {
			t.Errorf("network row %q: name %v, IP %v", locales.NetworkName(address), name, ip)
		}
	}
}
