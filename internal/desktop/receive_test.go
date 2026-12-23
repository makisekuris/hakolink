package desktop

import (
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/locales"
	"hakolink/internal/desktop/settings"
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
		history: store, settings: settings.Panel{Directory: dir, Downloads: dir},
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
	if v.HasText("新建接收会话") || len(server.ReceiveSnapshot()) != 0 {
		t.Fatal("cancelling created a session")
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("preview should leave the missing Downloads folder alone: %v", err)
	}
	click("添加接收链接")
	const mebibyte = 1 << 20
	size, ok := v.AccessByRole(ui.RoleTextField, "单文件上限（MiB）")
	mib, err := strconv.ParseInt(size.Value, 10, 64)
	if !ok || err != nil || mib <= 0 || mib > share.ReceiveDefaultMaxBytes/mebibyte {
		t.Fatalf("invalid capacity preview: %+v", size)
	}
	defaultBytes := mib * mebibyte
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
	if !v.HasText(locales.Minute(first.ExpiresAt.Local())+" 到期") || v.HasText("选择文件夹…") {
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
	if !v.HasText("新建接收会话") || !v.HasText("接收码已使用") || len(server.ReceiveSnapshot()) != 1 {
		t.Fatalf("duplicate key did not stay in the form with a conflict: %v", v.Texts())
	}
	click("接收码")
	v.Key(ui.Cmd, ui.KeyA)
	v.Key(0, ui.KeyBackspace)
	if field, ok := v.AccessByRole(ui.RoleTextField, "接收码"); !ok || field.Value != "" || v.HasText("接收码已使用") {
		t.Fatalf("clearing the key did not dismiss its conflict: %v", v.Texts())
	}
	edit("有效期（分钟）", "7")
	edit("单文件上限（MiB）", "0")
	if confirm, ok := v.AccessByRole(ui.RoleButton, "确认开启"); !ok || !confirm.Disabled ||
		!v.HasText("新建接收会话") || len(server.ReceiveSnapshot()) != 1 || !v.HasText("单文件上限必须是") {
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
	if list, ok := v.AccessByRole(ui.RoleList, "接收会话"); !ok || a.links.open || list.SetSize != 3 || !v.HasText("上次服务已停止") {
		t.Fatalf("stopping the server did not archive all sessions: %+v %v", list, v.Texts())
	}
	// Let the link dialog notifications clear the bottom of the list.
	v.Advance(6 * time.Second)
	v.Scroll(80, 260, 0, 1300)
	click("report.txt")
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
	if list, ok := v.AccessByRole(ui.RoleList, "接收会话"); !ok || list.SetSize != 3 || len(a.server.ReceiveSnapshot()) != 1 || v.HasText("接收会话 4") ||
		!v.HasText("接收会话 5") || !v.HasText("接收会话 2") {
		t.Fatalf("deleting an archived entry changed other sessions or names: %v", v.Texts())
	}
}

func TestReceiveDirectoryError(t *testing.T) {
	// An explicitly chosen directory may have been removed since selection.
	path := filepath.Join(t.TempDir(), "removed")
	a := &application{server: &share.Server{}, tab: 1, settings: settings.Panel{Directory: path}}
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
