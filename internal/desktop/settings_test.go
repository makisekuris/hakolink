package desktop

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/settings"
	"hakolink/internal/desktop/uitest"
	"hakolink/internal/history"
	"hakolink/internal/lan"
	"hakolink/internal/share"
)

func TestSettingsReleaseFooter(t *testing.T) {
	a := &application{settings: settings.Panel{Open: true}}
	view := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		a.settingsPanel(c)
	}, 550, 420)
	title, hasTitle := view.AccessByRole(ui.RoleHeading, "设置")
	logo, hasLogo := view.AccessByRole(ui.RoleLink, "打开 HakoLink 的 GitHub 仓库")
	if !hasTitle || !hasLogo || logo.Bounds.X <= title.Bounds.X+title.Bounds.W ||
		math.Abs(float64(logo.Bounds.H-title.Bounds.H)) > 1 ||
		math.Abs(float64(logo.Bounds.Y-title.Bounds.Y)) > 1 {
		t.Fatalf("settings title and logo are not aligned: title %v, logo %v", title.Bounds, logo.Bounds)
	}
	version := "v" + buildinfo.Version()
	before, hasVersion := view.Find(version)
	if !hasVersion || !view.HasText("当前为最新版本") {
		t.Fatalf("missing current version: %v", view.Texts())
	}
	a.release = releaseStatus{checking: true}
	view.Frame()
	if !view.HasText("正在检查版本…") || view.HasText("当前为最新版本") {
		t.Fatalf("checking status: %v", view.Texts())
	}
	a.release = releaseStatus{err: errors.New("offline")}
	view.Frame()
	if !view.HasText("无法检查版本") || view.HasText("当前为最新版本") {
		t.Fatalf("offline status: %v", view.Texts())
	}
	a.release = releaseStatus{update: buildinfo.Update{Version: "v12.34.56", URL: "https://example.com/release"}}
	view.Frame()
	after, hasVersion := view.Find(version)
	badge, hasBadge := view.AccessByRole(ui.RoleButton, "可更新 v12.34.56")
	cancel, hasCancel := view.AccessByRole(ui.RoleButton, "取消")
	colors := components.ButtonColors(components.Theme(ui.LightTheme()), components.Warning)
	if !hasVersion || !hasBadge || !hasCancel || !badge.Focusable || before.W != after.W ||
		after.X+after.W > badge.Bounds.X || badge.Bounds.X+badge.Bounds.W > cancel.Bounds.X ||
		math.Abs(float64(badge.Bounds.Y+badge.Bounds.H/2-cancel.Bounds.Y-cancel.Bounds.H/2)) > 1 ||
		!uitest.ContainsInk(view, badge.Bounds, colors.Fill) {
		t.Fatalf("update footer layout: version %v, update %v, cancel %v", after, badge.Bounds, cancel.Bounds)
	}
	x, y := badge.Bounds.X+badge.Bounds.W/2, badge.Bounds.Y+badge.Bounds.H/2
	view.Move(x, y)
	if view.Cursor() != ui.CursorPointer || !uitest.ContainsInk(view, badge.Bounds, colors.Hover) {
		t.Fatal("version badge did not show hover feedback")
	}
	view.Press(x, y)
	if !uitest.ContainsInk(view, badge.Bounds, colors.Pressed) {
		t.Fatal("version badge did not show pressed feedback")
	}
	view.Release(x, y)
	if got := view.OpenedURLs(); len(got) != 1 || got[0] != a.release.update.URL || !a.settings.Open {
		t.Fatalf("release-page click opened %v, settings open %t", got, a.settings.Open)
	}
	view.Key(0, ui.KeyEnter)
	if got := view.OpenedURLs(); len(got) != 2 || got[1] != a.release.update.URL {
		t.Fatalf("keyboard activation opened %v", got)
	}
}

func TestAutomaticServiceAndSavedPreferences(t *testing.T) {
	prefsDir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, prefsDir)
	t.Cleanup(func() {
		if err := preferences.Delete("transfers"); err != nil {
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
	a := &application{history: store, addresses: discover, settings: settings.Panel{Directory: downloads, Downloads: downloads}}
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
	if a.settings.Port != share.DefaultPort || original == nil || original.Port() == 0 || len(original.ReceiveSnapshot()) != 0 {
		t.Fatalf("initial startup should enable sharing without publishing receive: port %d, server %v", a.settings.Port, original)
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
	if !view.HasText("暂停共享下载") || !view.HasText("结束接收链接") || !view.HasText("沿用原共享链接") {
		t.Fatalf("service stop explanation is unclear: %v", view.Texts())
	}
	if _, err := os.Stat(prefsFile); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("opening settings wrote preferences: %v", err)
	}
	a.settings.PickDirectory = func(initial string, done func(string, error)) {
		if initial != downloads {
			t.Fatalf("folder picker started at %q, want %q", initial, downloads)
		}
		done(nextDir, nil)
	}
	if err := view.Click("首选 HTTP 端口"); err != nil {
		t.Fatal(err)
	}
	view.Key(ui.Cmd, ui.KeyA)
	view.Type(strconv.Itoa(int(port)))
	if err := view.Click("选择文件夹…"); err != nil {
		t.Fatal(err)
	}
	if err := view.Click("保存设置"); err != nil {
		t.Fatal(err)
	}
	if a.settings.Open || a.server != original || len(original.Links(published.LinkPath)) == 0 ||
		a.server.ReceiveSnapshot()[0].LinkPath != inbox.LinkPath || a.server.ReceiveSnapshot()[0].Directory != downloads {
		t.Fatalf("saving settings changed a running service or active link: %v", view.Texts())
	}
	data, err := os.ReadFile(prefsFile)
	if err != nil {
		t.Fatal(err)
	}
	var disk struct {
		Transfers struct {
			Port      uint16 `json:"preferredPort"`
			Directory string `json:"receiveDirectory"`
		} `json:"transfers"`
	}
	if err := json.Unmarshal(data, &disk); err != nil || disk.Transfers.Port != port || disk.Transfers.Directory != nextDir {
		t.Fatalf("saved preferences %s: %v", data, err)
	}
	if err := a.closeServer(); err != nil {
		t.Fatal(err)
	}
	view.Frame()
	if discoveries != 1 || a.server != nil {
		t.Fatal("a frame restarted a manually stopped service")
	}

	next := &application{history: store, addresses: discover, settings: settings.Panel{Directory: downloads, Downloads: downloads}}
	next.windowReady(func() {})
	t.Cleanup(func() {
		if err := next.closeServer(); err != nil {
			t.Error(err)
		}
	})
	if next.server == nil || next.settings.Port != port || next.server.Port() == port || next.settings.Directory != nextDir {
		t.Fatalf("new launch failed to preserve preferences through a port conflict: %+v", next)
	}
	restored := next.server.Snapshot()
	if len(restored) != 1 || restored[0].ID != published.ID || restored[0].LinkPath != published.LinkPath ||
		!restored[0].SharedAt.Equal(published.SharedAt) {
		t.Fatalf("stopping the service did not preserve the shared link: %+v", restored)
	}
	nextView := ui.NewTester(next.view, 550, 420)
	openReceive(nextView)
	if got := next.server.ReceiveSnapshot()[0].Directory; got != nextDir {
		t.Fatalf("new receive link saved to %q, want %q", got, nextDir)
	}
	if err := nextView.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if field, ok := nextView.AccessByRole(ui.RoleTextField, "首选 HTTP 端口"); !ok || field.Value != strconv.Itoa(int(port)) || !nextView.HasText("当前端口 "+strconv.Itoa(int(next.server.Port()))) {
		t.Fatalf("settings did not distinguish preferred and assigned ports: %v", nextView.Texts())
	}
}

func TestStartupFailureCanRetry(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	discoveries := 0
	a := &application{history: store, settings: settings.Panel{Port: share.DefaultPort}, addresses: func() ([]lan.Address, error) {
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
