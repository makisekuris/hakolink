package desktop

import (
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/lan"
	"hakolink/internal/share"
)

func TestReceiveLinkControlsAtMinimumSize(t *testing.T) {
	const firstSwitch = "接收会话 1 · 接收链接"
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "Downloads")
	a := &application{
		history: store, receive: receiveControls{directory: dir, downloads: dir},
		addresses: func() ([]lan.Address, error) { return nil, nil },
	}
	v := ui.NewTester(a.view, 550, 420)
	click := func(label string) {
		t.Helper()
		if err := v.Click(label); err != nil {
			t.Fatal(err)
		}
	}
	edit := func(label, value string) {
		t.Helper()
		click(label)
		v.Key(ui.Cmd, ui.KeyA)
		v.Type(value)
	}
	click("接收文件")
	if open, ok := v.AccessByRole(ui.RoleButton, "添加接收链接"); !ok || !open.Disabled || v.HasText("选择文件夹…") {
		t.Fatalf("offline receive controls: %v", v.Texts())
	}

	a.start(func() {})
	server := a.server
	if server == nil {
		t.Fatal(a.startErr)
	}
	t.Cleanup(func() {
		if err := a.closeServer(); err != nil {
			t.Error(err)
		}
	})
	v.Frame()
	if len(server.ReceiveSnapshot()) != 0 || !v.HasText("链接未开启") {
		t.Fatalf("starting the service should leave receipt closed: %v", v.Texts())
	}
	v.Key(0, ui.KeyTab)
	if !v.Focused("添加接收链接") {
		t.Fatal("Tab from the receive tab did not focus its action")
	}
	v.Key(0, ui.KeyEnter)
	if _, ok := v.AccessByRole(ui.RoleDialog, "新建接收会话"); !ok || len(server.ReceiveSnapshot()) != 0 {
		t.Fatalf("opening the form published a link or hid the form: %v", v.Texts())
	}
	if field, ok := v.AccessByRole(ui.RoleTextField, "接收码"); !ok || field.Offscreen || field.Value != "" ||
		!strings.Contains(field.Description, "4 位英文字母或数字") || !strings.Contains(field.Description, "留空随机生成") {
		t.Fatalf("receive key at minimum size: %+v", field)
	}
	if !v.HasText("磁盘可用 ") || !v.HasText("总容量 ") || !v.HasText("按上级文件夹估算") || v.HasText(share.ReceiveNoExpiryNotice) {
		t.Fatalf("default form does not identify the space estimate: %v", v.Texts())
	}
	click("取消")
	if a.receive.form.open || len(server.ReceiveSnapshot()) != 0 {
		t.Fatal("cancelling created a session")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("preview should leave the missing Downloads folder alone: %v", err)
	}
	click("添加接收链接")
	defaultBytes := min(a.receive.form.space.MaxFileBytes(), share.ReceiveDefaultMaxBytes) / mebibyte * mebibyte
	before := time.Now()
	click("确认开启")
	first := server.ReceiveSnapshot()[0]
	if first.Status != share.ReceiveOpen || first.Directory != dir || first.MaxBytes != defaultBytes ||
		first.ExpiresAt.Before(before.Add(share.ReceiveLinkLifetime)) || first.ExpiresAt.After(time.Now().Add(share.ReceiveLinkLifetime)) {
		t.Fatalf("first session did not use the defaults: %+v", first)
	}
	url := server.Links(first.LinkPath)[0].URL
	if !v.HasText("接收会话 1 的链接") || !v.HasText("仅本机") || !v.HasText(url) {
		t.Fatalf("new session did not open its copy dialog: %v", v.Texts())
	}
	click("复制 127.0.0.1 的链接")
	if got := v.Clipboard(); got != url {
		t.Fatalf("copied %q, want %q", got, url)
	}
	click("关闭分享窗口")
	button, ok := v.AccessByRole(ui.RoleSwitch, firstSwitch)
	copyButton, hasCopy := v.AccessByRole(ui.RoleButton, "分享 / 复制 接收会话 1 的链接")
	removeButton, hasRemove := v.AccessByRole(ui.RoleButton, "从列表删除 接收会话 1")
	if !ok || !button.Checked || button.Disabled || !v.HasText("接收中") || !hasCopy || !hasRemove ||
		button.Bounds.X < copyButton.Bounds.X+copyButton.Bounds.W || removeButton.Bounds.X < button.Bounds.X+button.Bounds.W {
		t.Fatalf("open link controls at minimum width: copy %+v, switch %+v, remove %+v", copyButton, button, removeButton)
	}
	if !v.HasText(receiveLocalMinute(first.ExpiresAt, time.Now())+" 到期") || v.HasText("选择文件夹…") {
		t.Fatalf("missing deadline or misplaced folder settings: %v", v.Texts())
	}
	click("添加接收链接")
	firstKey := strings.TrimPrefix(first.LinkPath, "/r/")
	edit("接收码", firstKey+" ")
	keyField, hasKey := v.AccessByRole(ui.RoleTextField, "接收码")
	confirm, hasConfirm := v.AccessByRole(ui.RoleButton, "确认开启")
	if !hasKey || !keyField.Invalid || len(keyField.ErrorMessage) == 0 || !hasConfirm || !confirm.Disabled {
		t.Fatalf("key with trailing whitespace: field %+v, confirm %+v", keyField, confirm)
	}
	edit("接收码", firstKey)
	click("确认开启")
	if !a.receive.form.open || !v.HasText("接收码已使用") || len(server.ReceiveSnapshot()) != 1 {
		t.Fatalf("duplicate key did not stay in the form with a conflict: %v", v.Texts())
	}
	click("接收码")
	v.Key(ui.Cmd, ui.KeyA)
	v.Key(0, ui.KeyBackspace)
	if a.receive.form.key != "" || v.HasText("接收码已使用") {
		t.Fatalf("clearing the key did not dismiss its conflict: %v", v.Texts())
	}
	edit("有效期（分钟）", "7")
	edit("单文件上限（MiB）", "0")
	if confirm, ok := v.AccessByRole(ui.RoleButton, "确认开启"); !ok || !confirm.Disabled ||
		!a.receive.form.open || len(server.ReceiveSnapshot()) != 1 || !v.HasText("单文件上限必须是") {
		t.Fatalf("invalid limit did not stay in the form: %v", v.Texts())
	}
	edit("单文件上限（MiB）", "12")
	before = time.Now()
	click("确认开启")
	sessions := server.ReceiveSnapshot()
	if len(sessions) != 2 || sessions[0].Status != share.ReceiveOpen || sessions[1].Status != share.ReceiveOpen ||
		sessions[0].LinkPath == first.LinkPath || sessions[1].LinkPath != first.LinkPath || sessions[0].MaxBytes != 12*mebibyte ||
		sessions[0].ExpiresAt.Before(before.Add(7*time.Minute)) || sessions[0].ExpiresAt.After(time.Now().Add(7*time.Minute)) {
		t.Fatalf("custom session did not open alongside the first: %+v", sessions)
	}
	secondURL := server.Links(sessions[0].LinkPath)[0].URL
	click("复制 127.0.0.1 的链接")
	if v.Clipboard() != secondURL || !v.HasText("接收会话 2 的链接") {
		t.Fatalf("new session shared the wrong link: %v", v.Texts())
	}
	click("关闭分享窗口")
	click("分享 / 复制 接收会话 1 的链接")
	click("复制 127.0.0.1 的链接")
	if got := v.Clipboard(); got != url {
		t.Fatalf("first card copied %q after creating the second session", got)
	}
	click("关闭分享窗口")
	resp, err := http.Post(url+"?name=report.txt", "application/octet-stream", strings.NewReader("report"))
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload returned %s", resp.Status)
	}
	v.Frame()
	click(firstSwitch)
	sessions = server.ReceiveSnapshot()
	closed, ok := v.AccessByRole(ui.RoleSwitch, firstSwitch)
	_, hasCopy = v.AccessByRole(ui.RoleButton, "分享 / 复制 接收会话 1 的链接")
	if !ok || closed.Checked || closed.Disabled || !v.HasText("已关闭") || hasCopy || closed.Bounds.X != button.Bounds.X {
		t.Fatalf("closed link controls: %+v, copy %v", closed, hasCopy)
	}
	if sessions[1].Status != share.ReceiveRevoked || sessions[0].Status != share.ReceiveOpen || len(sessions[1].Files) != 1 ||
		len(sessions[0].Files) != 0 || !v.HasText("已保存") {
		t.Fatalf("closing one link changed the other or lost its record: %+v, %v", sessions, v.Texts())
	}
	v.Key(0, ui.KeySpace)
	sessions = server.ReceiveSnapshot()
	reopened, ok := v.AccessByRole(ui.RoleSwitch, firstSwitch)
	if !ok || !reopened.Checked || sessions[1].Status != share.ReceiveOpen || sessions[1].LinkPath != first.LinkPath ||
		!sessions[1].ExpiresAt.Equal(first.ExpiresAt) || len(sessions[1].Files) != 1 {
		t.Fatalf("reopening replaced the link, deadline or records: %+v, %+v", reopened, sessions[1])
	}
	click("分享 / 复制 接收会话 1 的链接")
	if !v.HasText(url) {
		t.Fatalf("reopened session did not show its original URL: %v", v.Texts())
	}
	click("关闭分享窗口")
	click(firstSwitch)
	click("添加接收链接")
	edit("有效期（分钟）", "0")
	click("不失效")
	if toggle, ok := v.AccessByRole(ui.RoleSwitch, "不失效"); !ok || !toggle.Checked || !toggle.Focused {
		t.Fatalf("clicking the lifetime caption did not check and focus its switch: %+v", toggle)
	}
	if field, ok := v.AccessByRole(ui.RoleTextField, "有效期（分钟）"); !ok || !field.Disabled ||
		!v.HasText(share.ReceiveNoExpiryNotice) || v.HasText("请输入有效的正整数分钟数") {
		t.Fatalf("unlimited lifetime does not explain the risk or ignore minutes: %v", v.Texts())
	}
	click("确认开启")
	click("关闭分享窗口")
	sessions = server.ReceiveSnapshot()
	if !sessions[0].ExpiresAt.IsZero() || sessions[0].Status != share.ReceiveOpen || !v.HasText("不失效") {
		t.Fatalf("unlimited lifetime was not retained: %+v, %v", sessions[0], v.Texts())
	}
	click("接收会话 3 · 接收链接")
	sessions = server.ReceiveSnapshot()
	if sessions[0].Status != share.ReceiveRevoked || sessions[1].Status != share.ReceiveOpen || !v.HasText("原设为不失效") {
		t.Fatalf("closing the unlimited session affected another link: %+v, %v", sessions, v.Texts())
	}
	click("接收会话 3 · 接收链接")
	click("从列表删除 接收会话 3")
	if dialog, ok := v.AccessByRole(ui.RoleAlertDialog, "从列表删除接收会话？"); !ok ||
		!v.HasText("接收会话 3") || !v.Focused("取消") || !strings.Contains(dialog.Description, "已保存") {
		t.Fatalf("removal confirmation does not identify the session and consequences: %+v", dialog)
	}
	v.Key(0, ui.KeyEnter)
	if remaining := server.ReceiveSnapshot(); len(remaining) != 3 || remaining[0].LinkPath != sessions[0].LinkPath ||
		remaining[0].Status != share.ReceiveOpen {
		t.Fatalf("cancelling changed the open session: %+v", remaining)
	}
	click("接收会话 3 · 接收链接")
	click("从列表删除 接收会话 3")
	click("确认删除")
	remaining := server.ReceiveSnapshot()
	if len(remaining) != 2 || remaining[0].LinkPath != sessions[1].LinkPath || remaining[1].LinkPath != first.LinkPath ||
		v.HasText("接收会话 3") || !v.HasText("接收会话 2") {
		t.Fatalf("deleting the closed session changed other links or names: %+v, %v", remaining, v.Texts())
	}
	click("分享 / 复制 接收会话 2 的链接")
	server.CloseReceive(remaining[0].LinkPath)
	v.Frame()
	if a.links.open || v.HasText("复制 127.0.0.1 的链接") {
		t.Fatalf("closed receive link is still actionable: %v", v.Texts())
	}
	click("添加接收链接")
	click("确认开启")
	if err := a.closeServer(); err != nil {
		t.Fatal(err)
	}
	v.Frame()
	if a.links.open || len(a.receive.previous) != 3 || a.receive.previous[0].Status != share.ReceiveRevoked {
		t.Fatalf("stopping the server did not archive all sessions: %+v", a.receive.previous)
	}
	v.Scroll(275, 320, 0, 1300)
	if !v.HasText(filepath.Join(dir, "report.txt")) {
		t.Fatalf("stopping the server lost the destination: %v", v.Texts())
	}
	click("共享文件")
	if pick, ok := v.AccessByRole(ui.RoleButton, "添加共享"); !ok || !pick.Disabled {
		t.Fatalf("cannot return to sharing: %v", v.Texts())
	}
	a.start(func() {})
	v.Frame()
	click("接收文件")
	click("添加接收链接")
	click("确认开启")
	click("关闭分享窗口")
	if !v.HasText("接收会话 5") || !v.HasText("接收会话 4") || len(a.server.ReceiveSnapshot()) != 1 {
		t.Fatalf("new server failed to retain the previous sessions: %v", v.Texts())
	}
	archived, ok := v.AccessByRole(ui.RoleSwitch, "接收会话 4 · 接收链接")
	if !ok || !archived.Disabled || archived.Checked {
		t.Fatalf("archived link can be reopened after restart: %+v", archived)
	}
	click("从列表删除 接收会话 4")
	click("确认删除")
	if len(a.receive.previous) != 2 || len(a.server.ReceiveSnapshot()) != 1 || v.HasText("接收会话 4") ||
		!v.HasText("接收会话 5") || !v.HasText("接收会话 2") {
		t.Fatalf("deleting an archived entry changed other sessions or names: %v", v.Texts())
	}
}

func TestReceiveDirectoryError(t *testing.T) {
	// An explicitly chosen directory may have been removed since selection.
	path := filepath.Join(t.TempDir(), "removed")
	a := &application{server: &share.Server{}, tab: 1, receive: receiveControls{directory: path}}
	view := ui.NewTester(a.view, 550, 420)
	if err := view.Click("添加接收链接"); err != nil {
		t.Fatal(err)
	}
	if confirm, ok := view.AccessByRole(ui.RoleButton, "确认开启"); !ok || !confirm.Disabled ||
		!view.HasText("无法读取接收目录的磁盘容量") || len(a.server.ReceiveSnapshot()) != 0 {
		t.Fatalf("destination error: %v", view.Texts())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a missing custom directory was recreated: %v", err)
	}
}

func TestReceiveFormLimits(t *testing.T) {
	f := receiveForm{space: share.ReceiveSpace{Available: 16 << 30, Total: 64 << 30}}
	for _, minutes := range []string{"0", "1.5", strconv.FormatInt(math.MaxInt64/int64(time.Minute)+1, 10)} {
		f.minutes = minutes
		if _, err := f.lifetime(); err == nil {
			t.Errorf("accepted invalid minutes %q", minutes)
		}
	}
	for _, size := range []string{"", "-1", "0.1", "16385", strconv.FormatInt(math.MaxInt64, 10)} {
		f.maxMiB = size
		if _, err := f.fileLimit(); err == nil {
			t.Errorf("accepted invalid limit %q", size)
		}
	}
	f.maxMiB = "16384"
	if size, err := f.fileLimit(); err != nil || size != 16<<30 {
		t.Fatalf("limit equal to available space: %d, %v", size, err)
	}
	f.space.Available = mebibyte - 1
	if _, err := f.fileLimit(); err == nil || !strings.Contains(err.Error(), "不足 1 MiB") {
		t.Fatalf("sub-MiB free space: %v", err)
	}
}

func TestReceiveFileProgressAndMetadata(t *testing.T) {
	start := time.Date(2026, 12, 6, 19, 30, 9, 0, time.Local)
	files := []share.ReceivedFile{
		{ID: 4, Name: "照片.jpg", IP: "192.168.1.9", StartedAt: start, Bytes: 1536, Total: 2048, Status: share.ReceiveActive},
		{ID: 3, Name: "文档.pdf", IP: "192.168.1.8", StartedAt: start, Bytes: 512, Total: -1, Status: share.ReceiveActive},
		{ID: 2, Name: "照片.jpg", SavedName: "照片 (1).jpg", Directory: "/Downloads", IP: "192.168.1.7",
			StartedAt: start, Bytes: 10, Total: 10, Status: share.ReceiveSaved},
		{ID: 1, Name: "中断.zip", IP: "192.168.1.6", StartedAt: start, Bytes: 0, Total: 9,
			Status: share.ReceiveFailed, Error: "磁盘空间不足"},
	}
	a := &application{server: &share.Server{}}
	session := share.ReceiveSession{Status: share.ReceiveRevoked, Files: files, MaxBytes: 12 * mebibyte, ExpiresAt: start}
	live := false
	v := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(desktopTheme(c.Theme()))
		ui.Column(c).Fill().Gap(8).Children(func() {
			a.receiveSessionCard(c, session, 1, live)
		})
	}, 550, 600)
	for _, want := range []string{
		"1.5 KiB / 2.0 KiB (75%)", "已接收 512 B", localDateTime(start), "192.168.1.9",
		"/Downloads/照片 (1).jpg", "接收失败", "磁盘空间不足",
		"接收中 (2/4)  已收 2.0 KiB  总量未知", "已关闭", "上次服务已停止",
	} {
		if !v.HasText(want) {
			t.Fatalf("missing %q: %v", want, v.Texts())
		}
	}
	assertEnded := func(label string) {
		t.Helper()
		for _, theme := range []*ui.Theme{desktopTheme(ui.LightTheme()), desktopTheme(ui.DarkTheme())} {
			v.SetDark(theme.Dark)
			button, ok := v.AccessByRole(ui.RoleSwitch, "接收会话 1 · 接收链接")
			_, hasCopy := v.AccessByRole(ui.RoleButton, "分享 / 复制 接收会话 1 的链接")
			remove, hasRemove := v.AccessByRole(ui.RoleButton, "从列表删除 接收会话 1")
			if !ok || !button.Disabled || button.Checked || !v.HasText(label) || hasCopy || !hasRemove || remove.Disabled {
				t.Fatalf("dark=%v: ended link %q: %+v", theme.Dark, label, button)
			}
		}
	}
	assertEnded("已关闭")
	known, hasKnown := v.AccessByRole(ui.RoleProgress, "照片.jpg 的接收进度")
	unknown, hasUnknown := v.AccessByRole(ui.RoleProgress, "文档.pdf 的接收进度")
	if !hasKnown || known.Now != .75 || !hasUnknown || unknown.Now >= 0 {
		t.Fatalf("incorrect progress bars: known %+v, unknown %+v", known, unknown)
	}
	live, session.Status = true, share.ReceiveExpired
	files[1].Total = 8 << 10
	v.Frame()
	if _, ok := v.AccessByRole(ui.RoleMenuButton, "续期，接收会话 1"); !ok || !v.HasText("已过期") {
		t.Fatalf("missing renewal for the expired link: %v", v.Texts())
	}
	if _, ok := v.Access("接收会话 1 · 接收链接"); ok {
		t.Fatal("expired link retained its switch")
	}
	if !v.HasText("接收中 (2/4)  20%  2.0 KiB / 10.0 KiB") {
		t.Fatalf("expired link did not retain its active progress: %v", v.Texts())
	}
	files[0].Status, files[1].Status = share.ReceiveSaved, share.ReceiveSaved
	v.Frame()
	if v.HasText("接收中") || !v.HasText("已过期") {
		t.Fatalf("expired link stayed active after completion: %v", v.Texts())
	}
}
