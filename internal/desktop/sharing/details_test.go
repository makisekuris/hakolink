package sharing

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/desktop/components"
	"hakolink/internal/downloadview"
	"hakolink/internal/history"
	"hakolink/internal/share"
)

func TestDrawerTextAlignment(t *testing.T) {
	name := strings.Repeat("项目资料", 10) + ".pdf"
	file := share.Share{File: history.File{Name: name, Path: "/归档/" + name}}
	v := View{Panel: &Panel{drawer: drawerState{path: file.Path, open: true}}}
	view := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		v.fileDrawer(c, []share.Share{file})
	}, 480, 500)
	view.Advance(2 * time.Second)
	heading, ok := view.AccessByRole(ui.RoleHeading, name)
	if !ok || heading.Offscreen {
		t.Fatalf("missing drawer heading: %+v", heading)
	}
	closeButton, ok := view.AccessByRole(ui.RoleButton, "关闭文件详情")
	if !ok || !closeButton.Focusable || closeButton.Bounds.W != closeButton.Bounds.H ||
		heading.Bounds.X+heading.Bounds.W > closeButton.Bounds.X || closeButton.Bounds.X+closeButton.Bounds.W > 480 {
		t.Fatalf("long title overlaps the close button: %+v, %+v", heading, closeButton)
	}
	if _, ok := view.Find("关闭"); ok {
		t.Fatal("the close button still displays text")
	}
	checkLeft := func(labels ...string) {
		t.Helper()
		for _, label := range labels {
			r, ok := view.Find(label)
			if !ok || r.X != heading.Bounds.X {
				t.Errorf("%q at %+v, want left edge %v", label, r, heading.Bounds.X)
			}
		}
	}
	checkLeft("打开文件路径", "连接记录", "暂无连接记录")
	file.Active = []share.Transfer{{DownloadID: "download", IP: "192.168.1.8"}}
	view.Frame()
	checkLeft("连接记录", file.Active[0].IP)
	if err := view.Click("详细信息"); err != nil {
		t.Fatal(err)
	}
	checkLeft("连接记录", "文件名", "复制文件名", "路径", "复制路径")
	tab, _ := view.Find("连接记录")
	for _, label := range []string{"复制文件名", "复制路径"} {
		value, _ := view.Find(label)
		if value.H < 2*tab.H || value.X+value.W > 480 {
			t.Errorf("%q did not wrap inside the drawer: %+v", label, value)
		}
	}
}

func TestDrawerHeaderActions(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "项目 资料")
	name := strings.Repeat("归档", 20) + ".zip"
	file := share.Share{File: history.File{Name: name, Path: filepath.Join(dir, name)}}
	var opened, issueTitle, issueDetail string
	var openErr error
	v := View{
		Panel:    &Panel{drawer: drawerState{path: file.Path, open: true}},
		CopyText: func(c *ui.Context, _ string, value string) { c.WriteClipboard(value) },
		OpenFolder: func(path string) error {
			opened = path
			return openErr
		},
		Report: func(title, detail string) { issueTitle, issueDetail = title, detail },
	}
	view := ui.NewTester(func(c *ui.Context) {
		v.fileDrawer(c, []share.Share{file})
	}, 480, 420)
	view.Advance(time.Second)
	folder, ok := view.AccessByRole(ui.RoleButton, "打开文件路径")
	if !ok || !folder.Focusable || folder.Description != dir || opened != "" {
		t.Fatalf("unexpected folder action: %+v, opened %q", folder, opened)
	}
	if err := view.Click("复制文件名 " + name); err != nil {
		t.Fatal(err)
	}
	if view.Clipboard() != name || opened != "" {
		t.Fatalf("truncated title copied %q and opened %q", view.Clipboard(), opened)
	}
	if err := view.Click("打开文件路径"); err != nil {
		t.Fatal(err)
	}
	if opened != dir || issueTitle != "" || !v.drawer.open {
		t.Fatalf("folder action opened %q, reported %q, drawer open %v", opened, issueTitle, v.drawer.open)
	}
	opened = ""
	view.ClickAt(folder.Bounds.X+folder.Bounds.W-7, folder.Bounds.Y+folder.Bounds.H/2)
	if opened != dir {
		t.Fatalf("clicking the folder icon opened %q, want %q", opened, dir)
	}
	openErr = errors.New("存储卷已断开")
	view.Key(0, ui.KeyEnter)
	if issueTitle != "无法打开文件夹" || issueDetail != openErr.Error() || !v.drawer.open {
		t.Fatalf("folder error: %q %q, drawer open %v", issueTitle, issueDetail, v.drawer.open)
	}
}

func TestSamePathSharesAndLiveResume(t *testing.T) {
	meta := history.File{Path: "/测试.dat", Name: "测试.dat", Size: 4096}
	at := time.Now()
	live := share.Transfer{
		DownloadID: "continuation", IP: "192.168.1.9", Offset: 1024, BytesSent: 1536,
		TotalBytes: 3072, StartedAt: at,
	}
	current := share.Share{ID: "new", LinkPath: "/s/new", File: meta, BytesSent: 1200}
	draining := share.Share{ID: "old", File: meta, Revoked: true, BytesSent: 2500, Active: []share.Transfer{live}}
	saved := []history.Summary{{File: meta, Completed: 2, BytesSent: 9000}}
	for _, input := range [][]share.Share{{current, draining}, {draining, current}} {
		files := downloadview.FilesByPath(history.Catalog{Files: saved}, input)
		if len(files) != 1 || files[0].ID != current.ID || files[0].LinkPath != current.LinkPath || files[0].Revoked || len(files[0].Active) != 1 ||
			files[0].BytesSent != 9000 || files[0].Completed != 2 {
			t.Fatalf("failed to merge archived totals, current link and old reader: %+v", files)
		}
	}
	historyRows := []history.Download{{
		ID: live.DownloadID, File: meta, CoveredBytes: 1536,
		Attempts: []history.Attempt{{
			IP: live.IP, Offset: 0, BytesSent: 1536, TotalBytes: 4096, Status: history.Interrupted,
			StartedAt: at.Add(-time.Hour), EndedAt: at.Add(-time.Minute),
		}},
	}}
	p := &Panel{}
	view := ui.NewTester(func(c *ui.Context) {
		c.SetTheme(components.Theme(c.Theme()))
		ui.Column(c).Fill().Children(func() { p.connections(c, draining, historyRows) })
	}, 390, 350)
	if !view.HasText("续传中") || !view.HasText("已传 2.5 KiB / 文件 4.0 KiB") {
		t.Fatalf("resume does not include the first request's coverage: %v", view.Texts())
	}
}
