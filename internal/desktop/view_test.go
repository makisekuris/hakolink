package desktop

import (
	"errors"
	"math"
	"net/netip"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/buildinfo"
	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/settings"
	"hakolink/internal/desktop/uitest"
	"hakolink/internal/history"
	"hakolink/internal/lan"
	"hakolink/internal/share"
	"hakolink/internal/transferfmt"
)

func TestBrandHeadingAtMinimumSize(t *testing.T) {
	a := &application{startErr: errors.New("service unavailable")}
	view := ui.NewTester(a.view, 550, 420)
	for _, dark := range []bool{false, true} {
		view.SetDark(dark)
		theme := components.Theme(ui.LightTheme())
		wordmark := ui.Hex("#525252")
		if dark {
			theme = components.Theme(ui.DarkTheme())
			wordmark = ui.Hex("#E5E5E5")
		}
		heading, ok := view.AccessByRole(ui.RoleHeading, appName)
		// Check the painted edge, including the SVG's transparent margin.
		left := heading.Bounds
		left.W = 2
		if !ok || !uitest.ContainsInk(view, left, ui.Hex("#9F6844")) ||
			!uitest.ContainsInk(view, heading.Bounds, wordmark) || !uitest.ContainsInk(view, heading.Bounds, theme.Background) {
			t.Fatalf("dark=%v: missing theme-matched brand artwork in heading %+v", dark, heading)
		}
		failed, ok := view.AccessByRole(ui.RoleStatus, "启动失败")
		if !ok || !uitest.ContainsInk(view, failed.Bounds, theme.TextMuted) {
			t.Fatalf("dark=%v: failed listener text missing: %+v", dark, failed)
		}
		right := heading.Bounds.X + heading.Bounds.W
		for _, name := range []string{"启动失败", "重试", "设置"} {
			item, ok := view.Access(name)
			if !ok || item.Offscreen || item.Bounds.W <= 0 || item.Bounds.X < right {
				t.Fatalf("dark=%v: %q does not fit after x=%g: %+v", dark, name, right, item)
			}
			right = item.Bounds.X + item.Bounds.W
		}
		button, ok := view.AccessByRole(ui.RoleButton, "设置")
		corner := ui.Rect{X: button.Bounds.X + 1, Y: button.Bounds.Y + 1, W: 1, H: 1}
		if !ok || !button.Focusable || button.Bounds.W != button.Bounds.H ||
			!uitest.ContainsInk(view, button.Bounds, theme.Text) || !uitest.ContainsInk(view, corner, theme.Background) ||
			!uitest.ContainsInk(view, ui.Rect{X: 275, Y: 4, W: 1, H: 1}, theme.Background) {
			t.Fatalf("dark=%v: settings icon or header background missing: %+v", dark, button)
		}
	}
}

func TestListenerHeaderLayoutAtMinimumSize(t *testing.T) {
	a := &application{server: &share.Server{}, networkIssue: errors.New("interface unavailable")}
	view := ui.NewTester(a.view, 550, 420)
	for _, theme := range []*ui.Theme{components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme())} {
		view.SetDark(theme.Dark)
		status, ok := view.AccessByRole(ui.RoleStatus, "Listen on: 0")
		if !ok || !uitest.ContainsInk(view, status.Bounds, theme.Background) || !uitest.ContainsInk(view, status.Bounds, theme.TextMuted) {
			t.Fatalf("dark=%v: expected plain listener text: %+v", theme.Dark, status)
		}
		divider, ok := view.AccessByRole(ui.RoleSeparator, "")
		if !ok || !uitest.ContainsInk(view, divider.Bounds, theme.Border) {
			t.Fatalf("dark=%v: missing header divider: %+v", theme.Dark, divider)
		}
	}
	for _, bar := range []ui.TitleBar{
		{},                                   // Full screen or no window buttons.
		{Height: 28, Left: 72, Bottom: 20},   // macOS traffic lights.
		{Height: 32, Right: 138, Bottom: 32}, // Windows caption buttons.
		{Height: 48, Left: 48, Right: 96, Bottom: 48}, // GTK buttons on both sides.
	} {
		view.SetTitleBar(bar)
		heading, hasHeading := view.AccessByRole(ui.RoleHeading, appName)
		version, hasVersion := view.Find("v" + buildinfo.Version())
		status, hasStatus := view.AccessByRole(ui.RoleStatus, "Listen on: 0")
		note, hasNote := view.Find("(部分网络不可用)")
		settings, hasSettings := view.AccessByRole(ui.RoleButton, "设置")
		divider, hasDivider := view.AccessByRole(ui.RoleSeparator, "")
		tab, hasTab := view.AccessByRole(ui.RoleTab, "共享文件")
		if !hasHeading || !hasVersion || !hasStatus || !hasNote || !hasSettings || !hasDivider || !hasTab {
			t.Fatalf("title bar %+v: missing header controls: %v", bar, view.Texts())
		}
		brand, listener, button := heading.Bounds, status.Bounds, settings.Bounds
		versionGap := version.X - (brand.X + brand.W)
		noteGap := note.X - (listener.X + listener.W)
		settingsGap := button.X - (note.X + note.W)
		listenerCenter := listener.Y + listener.H/2
		settingsCenter := button.Y + button.H/2
		if brand.X != 32 || button.X+button.W != 550-32 || min(brand.Y, version.Y, listener.Y, button.Y) < bar.Bottom ||
			listener.X <= version.X+version.W || math.Abs(float64(versionGap-10)) > .5 ||
			math.Abs(float64(noteGap-10)) > .5 || math.Abs(float64(settingsGap-10)) > .5 ||
			math.Abs(float64(listenerCenter-settingsCenter)) > .5 ||
			math.Abs(float64(brand.Y+brand.H/2-settingsCenter)) > .5 ||
			math.Abs(float64(version.Y-listener.Y)) > .5 || math.Abs(float64(version.H-listener.H)) > .5 {
			t.Fatalf("title bar %+v: heading %v, version %v, listener %v, network note %v, settings %v", bar, brand, version, listener, note, button)
		}
		line := divider.Bounds
		if line.X != brand.X || line.X+line.W != button.X+button.W ||
			line.Y <= max(brand.Y+brand.H, button.Y+button.H) || line.Y+line.H >= tab.Bounds.Y {
			t.Fatalf("title bar %+v: divider %v between header %v, %v and tabs %v", bar, line, brand, button, tab.Bounds)
		}
	}
	view.Key(0, ui.KeyTab)
	if !view.Focused("设置") {
		t.Fatal("the settings button did not take keyboard focus")
	}
	view.Key(0, ui.KeyEnter)
	if !a.settings.Open {
		t.Fatal("the settings button did not open the dialog with Enter")
	}
}

func TestMainWindowReleaseBadge(t *testing.T) {
	const label = "可更新 v0.1.0-alpha.2"
	const releaseURL = buildinfo.RepositoryURL + "/releases/tag/v0.1.0-alpha.2"
	a := &application{server: &share.Server{}, networkIssue: errors.New("interface unavailable")}
	view := ui.NewTester(a.view, 550, 420)
	for _, status := range []releaseStatus{{checking: true}, {}, {err: errors.New("offline")}} {
		a.release = status
		view.Frame()
		if view.HasText("可更新") {
			t.Fatalf("unexpected update badge: %v", view.Texts())
		}
	}

	a.release = releaseStatus{update: buildinfo.Update{Version: "v0.1.0-alpha.2", URL: releaseURL}}
	for _, theme := range []*ui.Theme{components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme())} {
		view.SetDark(theme.Dark)
		version, hasVersion := view.Find("v" + buildinfo.Version())
		badge, hasBadge := view.AccessByRole(ui.RoleButton, label)
		listener, hasListener := view.AccessByRole(ui.RoleStatus, "Listen on: 0")
		settings, hasSettings := view.AccessByRole(ui.RoleButton, "设置")
		_, hasTooltip := view.AccessByRole(ui.RoleTooltip, "")
		if !hasVersion || !hasBadge || !hasListener || !hasSettings || !badge.Focusable ||
			!slices.Contains(view.Texts(), "可更新") || hasTooltip ||
			badge.Bounds.X < version.X+version.W || badge.Bounds.X+badge.Bounds.W > listener.Bounds.X ||
			settings.Bounds.X+settings.Bounds.W > 550-32 ||
			math.Abs(float64(badge.Bounds.Y+badge.Bounds.H/2-settings.Bounds.Y-settings.Bounds.H/2)) > .5 ||
			math.Abs(float64(version.Y-listener.Bounds.Y)) > .5 {
			t.Fatalf("dark=%v: header version %v, update %v, listener %v, settings %v", theme.Dark, version, badge.Bounds, listener.Bounds, settings.Bounds)
		}
		assertTransferButtonColors(t, view, badge.Bounds, components.ButtonColors(theme, components.Outline))
		if !uitest.ContainsInk(view, badge.Bounds, theme.Warning) {
			t.Fatalf("dark=%v: missing amber update shield", theme.Dark)
		}
	}

	badge, _ := view.AccessByRole(ui.RoleButton, label)
	x, y := badge.Bounds.X+badge.Bounds.W/2, badge.Bounds.Y+badge.Bounds.H/2
	view.Move(x, y)
	view.Advance(time.Second)
	if _, ok := view.AccessByRole(ui.RoleTooltip, label); !ok {
		t.Fatalf("missing full release version on hover: %v", view.Texts())
	}
	view.Press(x, y)
	view.Release(x, y)
	view.Key(0, ui.KeyEnter)
	if urls := view.OpenedURLs(); !slices.Equal(urls, []string{releaseURL, releaseURL}) {
		t.Fatalf("mouse and keyboard activation opened %v", urls)
	}
}

func TestSettingsAtMinimumSize(t *testing.T) {
	dir := t.TempDir()
	a := &application{settings: settings.Panel{Port: share.DefaultPort, Directory: dir}}
	view := ui.NewTester(a.view, 550, 420)
	click := func(name string) {
		t.Helper()
		if err := view.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	if view.HasText("首选 HTTP 端口") || view.HasText("选择文件夹…") || view.HasText(dir) {
		t.Fatalf("home exposes configuration: %v", view.Texts())
	}
	click("设置")
	if _, ok := view.AccessByRole(ui.RoleDialog, "设置"); !ok || !view.HasText(dir) {
		t.Fatalf("missing settings dialog: %v", view.Texts())
	}
	logo, ok := view.AccessByRole(ui.RoleLink, "打开 HakoLink 的 GitHub 仓库")
	if !ok || !logo.Focusable || logo.Offscreen {
		t.Fatalf("settings logo is not accessible as a link: %+v", logo)
	}
	view.Move(logo.Bounds.X+logo.Bounds.W/2, logo.Bounds.Y+logo.Bounds.H/2)
	if view.Cursor() != ui.CursorPointer || !uitest.ContainsInk(view, logo.Bounds, components.Theme(ui.LightTheme()).SurfaceHover) {
		t.Fatal("settings logo did not show hover feedback")
	}
	click(logo.Name)
	view.Key(0, ui.KeyEnter)
	const repositoryURL = "https://github.com/makisekuris/hakolink"
	if urls := view.OpenedURLs(); !slices.Equal(urls, []string{repositoryURL, repositoryURL}) || !a.settings.Open {
		t.Fatalf("mouse and keyboard activation opened %v, settings open %t", urls, a.settings.Open)
	}
	click("首选 HTTP 端口")
	view.Key(ui.Cmd, ui.KeyA)
	view.Type("65536")
	click("保存设置")
	if !a.settings.Open || a.settings.Port != share.DefaultPort || !view.HasText("首选端口必须是 1 到 65535 之间的整数。") {
		t.Fatalf("invalid port accepted or not explained: %v", view.Texts())
	}
	click("取消")
	click("设置")
	if field, ok := view.AccessByRole(ui.RoleTextField, "首选 HTTP 端口"); !ok || field.Value != strconv.Itoa(int(share.DefaultPort)) || view.HasText("首选端口必须") {
		t.Fatalf("settings did not discard invalid edit: %v", view.Texts())
	}
	click("保存设置")
	stopped, ok := view.AccessByRole(ui.RoleStatus, "网络服务未启动")
	if a.settings.Open || a.server != nil || !ok || !uitest.ContainsInk(view, stopped.Bounds, components.Theme(ui.LightTheme()).TextMuted) {
		t.Fatalf("unchanged settings affected the service: %v", view.Texts())
	}
}

func TestQueueAcceptsFileDrags(t *testing.T) {
	var files []share.Share
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	a := &application{history: store}
	view := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Padding(22, 24).Children(func() {
			a.sharingView().List(c, files, false)
		})
	}, 550, 420)
	check := func(x, y float32, want bool) {
		t.Helper()
		if got := view.DragFiles(x, y); got != want {
			t.Fatalf("queue accepts drag at (%g, %g): got %t, want %t", x, y, got, want)
		}
		view.DragFilesOut()
	}
	check(275, 200, false)
	a.server = &share.Server{}
	view.Frame()
	check(275, 200, true)
	check(8, 200, false)
	if !view.DropFiles(275, 200, "/tmp/first.txt") {
		t.Fatal("queue rejected a drop")
	}
	if add, ok := view.AccessByRole(ui.RoleButton, "添加共享"); !ok || !add.Disabled {
		t.Fatalf("queue allowed a second picker during a selection: %+v", add)
	}
	check(275, 200, false)
	a.sharing.ServerStopped()
	files = []share.Share{{File: history.File{Path: "/tmp/图纸.pdf", Name: "图纸.pdf"}}}
	view.Frame()
	name, ok := view.Find("图纸.pdf")
	if !ok {
		t.Fatalf("missing file card: %v", view.Texts())
	}
	check(name.X+name.W/2, name.Y+name.H/2, true)
}

func TestRevokedFileKeepsActiveReaders(t *testing.T) {
	file := share.Share{
		File: history.File{Path: "/tmp/图纸.pdf", Name: "图纸.pdf", Size: 4096},
		ID:   "test", LinkPath: "/s/test",
		Completed: 2, BytesSent: 3584,
		Active: []share.Transfer{{
			IP: "192.168.100.211", BytesSent: 1536, TotalBytes: 2048, StartedAt: time.Unix(1, 0),
		}},
	}
	a := &application{server: &share.Server{}}
	network := lan.Address{Prefix: netip.MustParsePrefix("192.168.1.7/24"), Interface: "en0", Label: "Wi-Fi"}
	link := share.Link{Network: network, URL: "http://192.168.1.7:8080/s/test"}
	view := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		ui.Column(c).Fill().Padding(22, 24).Children(func() {
			a.sharingView().List(c, []share.Share{file}, false)
		})
		if a.links.open {
			a.shareLinks(c, func(path string) []share.Link {
				if path == file.LinkPath && !file.Revoked {
					return []share.Link{link}
				}
				return nil
			})
		}
	}, 550, 420)
	checkProgress := func() {
		t.Helper()
		if !view.HasText("请求中") || view.HasText(file.Active[0].IP) ||
			view.HasText("1.5 KiB / 2.0 KiB (75%)") ||
			view.HasText(file.Active[0].StartedAt.Local().Format("15:04:05 开始")) {
			t.Fatalf("active request details expanded the shared row: %v", view.Texts())
		}
		if _, hasBar := view.AccessByRole(ui.RoleProgress, file.Active[0].IP+" 的下载进度"); hasBar {
			t.Fatal("active request progress should stay in the file drawer")
		}
	}
	checkProgress()
	toggleName := "共享 " + file.Name
	toggle, ok := view.AccessByRole(ui.RoleSwitch, toggleName)
	if !ok || !toggle.Checked || toggle.Disabled || !view.HasText("共享中") {
		t.Fatalf("published file toggle: %+v", toggle)
	}
	name, named := view.Find(file.Name)
	action, ok := view.AccessByRole(ui.RoleButton, "分享 / 复制 图纸.pdf 的链接")
	remove, canRemove := view.AccessByRole(ui.RoleButton, "从列表删除 "+file.Name)
	title, hasTitle := view.AccessByRole(ui.RoleButton, "查看 "+file.Name+" 的详情")
	if !ok || !named || !canRemove || !hasTitle || name.W < 54 || action.Bounds.X < name.X+name.W ||
		toggle.Bounds.X < action.Bounds.X+action.Bounds.W || remove.Bounds.X < toggle.Bounds.X+toggle.Bounds.W ||
		action.Bounds.W != 32 || action.Bounds.H != action.Bounds.W ||
		remove.Bounds.W != action.Bounds.W ||
		remove.Bounds.H != action.Bounds.H || remove.Bounds.Y != action.Bounds.Y {
		t.Fatalf("shared file actions have incorrect order or dimensions: %v, %v, %v, %v", name, toggle.Bounds, action.Bounds, remove.Bounds)
	}
	themes := []*ui.Theme{components.Theme(ui.LightTheme()), components.Theme(ui.DarkTheme())}
	checkStatus := func(label string, ink ui.Color) {
		t.Helper()
		sizeText := transferfmt.ByteSize(uint64(file.Size))
		size, sized := view.Find(sizeText)
		state, found := view.AccessByRole(ui.RoleStatus, label)
		// Latin and CJK runs can have different ascents on the same baseline.
		sizeLine := ui.ShapeText(sizeText, ui.Font{Size: 13, Features: "tnum"}, 0).Lines()
		stateLine := ui.ShapeText(label, ui.Font{Size: 13, Weight: 600, Features: "tnum"}, 0).Lines()
		if !sized || !found || len(sizeLine) != 1 || len(stateLine) != 1 ||
			size.X+size.W+8 != state.Bounds.X ||
			size.Y+sizeLine[0].Baseline != state.Bounds.Y+stateLine[0].Baseline ||
			state.Bounds.X+state.Bounds.W > action.Bounds.X || !uitest.ContainsInk(view, state.Bounds, ink) {
			t.Fatalf("size %v and status %q at %v should share a baseline before the controls", size, label, state.Bounds)
		}
	}
	for _, theme := range themes {
		view.SetDark(theme.Dark)
		checkStatus("共享中", components.ButtonColors(theme, components.Success).Ink)
		assertTransferButtonColors(t, view, action.Bounds, components.ButtonColors(theme, components.Outline))
		assertTransferButtonColors(t, view, remove.Bounds, components.ButtonColors(theme, components.Destructive))
	}
	for _, button := range []ui.Rect{title.Bounds, toggle.Bounds, action.Bounds, remove.Bounds} {
		view.Move(button.X+button.W/2, button.Y+button.H/2)
		if view.Cursor() != ui.CursorPointer {
			t.Fatalf("button at %v does not show a pointer on hover", button)
		}
	}
	if err := view.Click(action.Name); err != nil {
		t.Fatal(err)
	}
	button, ok := view.AccessByRole(ui.RoleButton, "复制 192.168.1.7 的链接")
	_, hasHeading := view.AccessByRole(ui.RoleHeading, file.Name)
	if !ok || !button.Focusable || !view.HasText(link.URL) || !hasHeading || view.HasText("下载链接 ·") {
		t.Fatalf("sharing dialog lost its file heading, URL or accessible copy action: %v", view.Texts())
	}
	if err := view.Click(button.Name); err != nil {
		t.Fatal(err)
	}
	if got := view.Clipboard(); got != link.URL {
		t.Fatalf("copied %q, want %q", got, link.URL)
	}
	file.Revoked = true
	view.Frame()
	checkProgress()
	off, ok := view.AccessByRole(ui.RoleSwitch, toggleName)
	if !ok || off.Checked || off.Disabled || !view.HasText("未共享") || view.HasText("共享中") || off.Bounds != toggle.Bounds {
		t.Fatalf("revoked file toggle: %+v, previously %+v", off, toggle)
	}
	for _, theme := range themes {
		view.SetDark(theme.Dark)
		checkStatus("未共享", theme.TextMuted)
	}
	texts := view.Texts()
	_, hasCopy := view.AccessByRole(ui.RoleButton, action.Name)
	if a.links.open || hasCopy || slices.Contains(texts, link.URL) || slices.Contains(texts, "撤销") {
		t.Fatal("the revoked link still offers sharing actions")
	}
}

func assertTransferButtonColors(t *testing.T, view *ui.Tester, bounds ui.Rect, colors components.Palette) {
	t.Helper()
	// Exclude the rounded corners and the surface behind the button.
	content := ui.Rect{X: bounds.X + 5, Y: bounds.Y + 5, W: bounds.W - 10, H: bounds.H - 10}
	if !uitest.ContainsInk(view, content, colors.Fill) {
		t.Fatalf("button at %v is missing fill %v", bounds, colors.Fill)
	}
	if !uitest.ContainsInk(view, content, colors.Ink) {
		t.Fatalf("button at %v is missing text or icon color %v", bounds, colors.Ink)
	}
}
