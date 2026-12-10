package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"lanshare/internal/history"
	"lanshare/internal/lan"
	"lanshare/internal/share"
)

func TestSettingsScrollKeepsFooterVisible(t *testing.T) {
	const lastSetting = "启动失败：无法绑定端口"
	a := &application{
		preferredPort: share.DefaultPort,
		startErr:      errors.New("无法绑定端口"),
		receive:       receiveControls{notificationIssue: strings.Repeat("系统通知当前不可用。", 35)},
	}
	a.openSettings()
	a.form.issue = "无法保存设置：" + strings.Repeat("目标目录不可写。", 20)
	view := ui.NewTester(a.view, 550, 420)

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
	if a.settingsOpen {
		t.Fatal("cancel did not dismiss settings after scrolling")
	}
}

func TestAutomaticServiceAndSavedPreferences(t *testing.T) {
	prefsDir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, prefsDir)
	t.Cleanup(func() {
		if err := preferences.Delete(preferencesKey); err != nil {
			t.Error(err)
		}
		mygo.App.SetPath(mygo.PathUserData, "")
	})
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	discoveries := 0
	discover := func() ([]lan.Address, error) {
		discoveries++
		return []lan.Address{lan.Loopback()}, nil
	}
	downloads := t.TempDir()
	a := &application{history: store, addresses: discover, receive: receiveControls{directory: downloads, downloads: downloads}}
	a.windowReady(func() {})
	t.Cleanup(func() {
		if err := a.closeServer(); err != nil {
			t.Error(err)
		}
	})
	prefsFile := filepath.Join(prefsDir, "preferences.json")
	if _, err := os.Stat(prefsFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("default startup wrote preferences: %v", err)
	}
	original := a.server
	if a.preferredPort != share.DefaultPort || original == nil || original.Port() == 0 || len(original.ReceiveSnapshot()) != 0 {
		t.Fatalf("initial startup should enable sharing without publishing receive: port %d, server %v", a.preferredPort, original)
	}
	view := ui.NewTester(a.view, 550, 420)
	view.Frame()
	view.Frame()
	if a.server != original || discoveries != 1 {
		t.Fatalf("a redraw restarted the service (%d discoveries)", discoveries)
	}

	file := filepath.Join(downloads, "notes.txt")
	if err := os.WriteFile(file, []byte("notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	published, err := a.server.Share(file)
	if err != nil {
		t.Fatal(err)
	}
	openReceive := func(view *ui.Tester) {
		t.Helper()
		for _, button := range []string{"接收文件", "添加接收链接", "确认开启", "关闭分享窗口"} {
			if err := view.Click(button); err != nil {
				t.Fatal(err)
			}
		}
	}
	openReceive(view)
	inbox := a.server.ReceiveSnapshot()[0]
	occupied, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { occupied.Close() })
	port := occupied.Addr().(*net.TCPAddr).AddrPort().Port()
	nextDir := t.TempDir()
	if err := view.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(prefsFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("opening settings wrote preferences: %v", err)
	}
	a.form.port, a.form.directory = strconv.Itoa(int(port)), nextDir
	view.Frame()
	if err := view.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	if a.settingsOpen || a.server != original || len(original.Links(published.LinkPath)) == 0 ||
		a.server.ReceiveSnapshot()[0].LinkPath != inbox.LinkPath || a.server.ReceiveSnapshot()[0].Directory != downloads {
		t.Fatalf("saving settings changed a running service or active link: %v", view.Texts())
	}
	data, err := os.ReadFile(prefsFile)
	if err != nil {
		t.Fatal(err)
	}
	var disk map[string]transferPreferences
	if err := json.Unmarshal(data, &disk); err != nil || disk[preferencesKey] != (transferPreferences{Port: port, Directory: nextDir}) {
		t.Fatalf("saved preferences %s: %v", data, err)
	}
	if err := a.closeServer(); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if discoveries != 1 || a.server != nil {
		t.Fatal("a frame restarted a manually stopped service")
	}

	next := &application{history: store, addresses: discover, receive: receiveControls{directory: downloads, downloads: downloads}}
	next.windowReady(func() {})
	t.Cleanup(func() {
		if err := next.closeServer(); err != nil {
			t.Error(err)
		}
	})
	if next.server == nil || next.preferredPort != port || next.server.Port() == port || next.receive.directory != nextDir {
		t.Fatalf("new launch failed to preserve preferences through a port conflict: %+v", next)
	}
	nextView := ui.NewTester(next.view, 550, 420)
	openReceive(nextView)
	if got := next.server.ReceiveSnapshot()[0].Directory; got != nextDir {
		t.Fatalf("new receive link saved to %q, want %q", got, nextDir)
	}
	if err := nextView.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if next.form.port != strconv.Itoa(int(port)) || !nextView.HasText("当前端口 "+strconv.Itoa(int(next.server.Port()))) {
		t.Fatalf("settings did not distinguish preferred and assigned ports: %v", nextView.Texts())
	}
}

func TestStartupFailureCanRetry(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	discoveries := 0
	a := &application{history: store, preferredPort: share.DefaultPort, addresses: func() ([]lan.Address, error) {
		discoveries++
		if discoveries == 1 {
			return []lan.Address{{}}, nil
		}
		return nil, errors.New("无法读取 en0")
	}}
	a.start(func() {})
	v := ui.NewTester(a.view, 550, 420)
	if a.server != nil || !v.HasText("启动失败") {
		t.Fatalf("failed startup: %v", v.Texts())
	}
	if err := v.Click("重试"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.closeServer(); err != nil {
			t.Error(err)
		}
	})
	if a.server == nil || discoveries != 2 || a.startErr != nil ||
		!v.HasText(fmt.Sprintf("Listen on: %d", a.server.Port())) || !v.HasText("(仅本机)") {
		t.Fatalf("retry should use the available loopback interface: %v", v.Texts())
	}
	if err := v.Click("设置"); err != nil {
		t.Fatal(err)
	}
	v.Scroll(275, 235, 0, 1000)
	if !v.HasText("无法读取 en0") {
		t.Fatalf("missing partial discovery result: %v", v.Texts())
	}
	if err := v.Click("停止服务"); err != nil {
		t.Fatal(err)
	}
	if a.server != nil || a.networkIssue != nil {
		t.Fatal("settings did not stop the active service")
	}
	if err := v.Click("启动服务"); err != nil {
		t.Fatal(err)
	}
	if a.server == nil || discoveries != 3 {
		t.Fatal("settings did not start the service with fresh addresses")
	}
}
