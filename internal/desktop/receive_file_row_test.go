package desktop

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/share"
)

func TestReceiveFileDisclosureAndSpeed(t *testing.T) {
	a := &application{}
	now := time.Now()
	file := share.ReceivedFile{ID: 1, Name: strings.Repeat("旅行照片", 8) + ".jpg", Directory: t.TempDir(), SavedName: "照片 (1).jpg",
		StartedAt: now, IP: "192.0.2.4", Bytes: 512, Total: 2048, Status: share.ReceiveActive}
	session := []share.ReceiveSession{{Files: []share.ReceivedFile{file}}}
	a.receive.rates.sample(nil, session, now)
	session[0].Files[0].Bytes = 1536
	a.receive.rates.sample(nil, session, now.Add(time.Second))
	v := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Children(func() { a.receiveFileRow(c, session[0].Files[0], true) })
	}, 450, 180)
	for _, text := range []string{"75%", "1.5 KiB / 2.0 KiB", "1.0 KiB/s"} {
		if !v.HasText(text) {
			t.Fatalf("missing %q: %v", text, v.Texts())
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
	if !v.HasText(file.IP) || !v.HasText(localDateTime(now)) {
		t.Fatalf("missing peer metadata: %v", v.Texts())
	}
	session[0].Files[0].Status = share.ReceiveSaved
	v.Frame()
	link, ok := v.AccessByRole(ui.RoleLink, "打开文件位置")
	if !ok || link.Description != filepath.Join(file.Directory, file.SavedName) || v.HasText("KiB/s") {
		t.Fatalf("saved file location or measurements: %+v, %v", link, v.Texts())
	}
}
