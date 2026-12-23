package receive

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/desktop/locales"
	"hakolink/internal/share"
)

func TestReceiveFileDisclosureAndSpeed(t *testing.T) {
	panel := &Panel{}
	now := time.Now()
	file := share.ReceivedFile{ID: 1, Name: strings.Repeat("旅行照片", 8) + ".jpg", Directory: t.TempDir(), SavedName: "照片 (1).jpg",
		StartedAt: now, IP: "192.0.2.4", Bytes: 512, Total: 2048, Status: share.ReceiveActive}
	session := []share.ReceiveSession{{Files: []share.ReceivedFile{file}}}
	panel.rates.sample(nil, session, now)
	session[0].Files[0].Bytes = 1536
	panel.rates.sample(nil, session, now.Add(time.Second))
	view := View{Panel: panel, Server: func() *share.Server { return nil }}
	v := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		ui.Column(c).Fill().Children(func() { view.fileRow(c, session[0].Files[0], true) })
	}, 450, 180)
	for _, text := range []string{"75%", "1.5 KiB / 2.0 KiB", "1.0 KiB/s"} {
		if !v.HasText(text) {
			t.Fatalf("missing %q", text)
		}
	}
	name, ok := v.AccessByRole(ui.RoleDisclosure, file.Name)
	percent, hasPercent := v.Find("75%")
	if !ok || !hasPercent || percent.Y >= name.Bounds.Y+name.Bounds.H {
		t.Fatalf("filename and progress occupy separate lines: %v, %v", name.Bounds, percent)
	}
	if v.HasText(file.IP) {
		t.Fatal("peer visible while collapsed")
	}
	if err := v.Click(file.Name); err != nil {
		t.Fatal(err)
	}
	if !v.HasText(file.IP) || !v.HasText(locales.LocalDateTime(now)) {
		t.Fatalf("missing peer metadata: %v", v.Texts())
	}
	session[0].Files[0].Status = share.ReceiveSaved
	v.Frame()
	link, ok := v.AccessByRole(ui.RoleLink, "打开文件位置")
	if !ok || link.Description != filepath.Join(file.Directory, file.SavedName) || v.HasText("KiB/s") {
		t.Fatalf("saved file location or measurements: %+v, %v", link, v.Texts())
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
			Status: share.ReceiveFailed, Err: errors.New("磁盘空间不足")},
	}
	panel := &Panel{}
	session := share.ReceiveSession{Status: share.ReceiveRevoked, Files: files, MaxBytes: 12 * mebibyte, ExpiresAt: start}
	live := false
	server := &share.Server{}
	view := View{Panel: panel, Server: func() *share.Server { return server }}
	v := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		ui.Column(c).Fill().Gap(8).Children(func() {
			view.sessionCard(c, session, 1, live)
		})
	}, 550, 600)
	for _, want := range []string{"照片.jpg", "文档.pdf", "接收失败", "已保存", "已关闭", "上次服务已停止"} {
		if !v.HasText(want) {
			t.Fatalf("missing %q: %v", want, v.Texts())
		}
	}
	const switchName = "接收会话 1 · 接收链接"
	const shareName = "分享 / 复制 接收会话 1 的链接"
	const renewName = "续期，接收会话 1"
	for _, dark := range []bool{false, true} {
		v.SetDark(dark)
		toggle, ok := v.AccessByRole(ui.RoleSwitch, switchName)
		_, hasShare := v.Access(shareName)
		_, hasRenew := v.Access(renewName)
		remove, hasRemove := v.AccessByRole(ui.RoleButton, "从列表删除 接收会话 1")
		if !ok || !toggle.Disabled || toggle.Checked || hasShare || hasRenew || !hasRemove || remove.Disabled {
			t.Fatalf("dark=%v: archived session controls: %v", dark, v.Texts())
		}
	}
	live, session.Status = true, share.ReceiveExpired
	v.Frame()
	if _, ok := v.AccessByRole(ui.RoleMenuButton, renewName); !ok || !v.HasText("已过期") || !v.HasText("仍在接收") {
		t.Fatalf("missing renewal or draining transfer: %v", v.Texts())
	}
	if _, ok := v.Access(switchName); ok {
		t.Fatal("expired link retained its switch")
	}
	known, hasKnown := v.AccessByRole(ui.RoleProgress, "照片.jpg 的接收进度")
	unknown, hasUnknown := v.AccessByRole(ui.RoleProgress, "文档.pdf 的接收进度")
	if !hasKnown || known.Now != .75 || !hasUnknown || unknown.Now >= 0 {
		t.Fatalf("incorrect progress bars: known %+v, unknown %+v", known, unknown)
	}
	files[0].Status, files[1].Status = share.ReceiveSaved, share.ReceiveSaved
	v.Frame()
	if _, ok := v.AccessByRole(ui.RoleProgress, "文档.pdf 的接收进度"); ok || v.HasText("仍在接收") || !v.HasText("已过期") {
		t.Fatalf("expired link stayed active after completion: %v", v.Texts())
	}
}
