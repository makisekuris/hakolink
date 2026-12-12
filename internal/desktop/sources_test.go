package desktop

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"hakolink/internal/history"
	"hakolink/internal/share"
)

func nextSourceUpdate(t *testing.T, updates <-chan func()) func() {
	t.Helper()
	select {
	case update := <-updates:
		return update
	case <-time.After(3 * time.Second):
		t.Fatal("no archive check result")
		return nil
	}
}

func TestArchivedSourceWarningAndRecovery(t *testing.T) {
	store, err := history.Open("")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	file := history.File{Name: "notes.txt", Path: filepath.Join(dir, "notes.txt"), Size: 5}
	if err := os.WriteFile(file.Path, []byte("notes"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := store.RecordShare(file); err != nil {
		t.Fatal(err)
	}
	attempt := history.Attempt{Status: history.SourceModified, BytesSent: 2, TotalBytes: 5}
	if err := store.Finish(store.Begin(file, attempt), file, attempt); err != nil {
		t.Fatal(err)
	}
	updates := make(chan func(), 2)
	a := &application{history: store, sources: &archiveSources{update: func(fn func()) { updates <- fn }}}
	v := ui.NewTester(a.view, 550, 420)
	toggle := "共享 " + file.Name
	warning := "查看 " + file.Name + " 的源文件问题"
	if button, ok := v.AccessByRole(ui.RoleToggleButton, toggle); !ok || !button.Disabled || !v.HasText("检查中") {
		t.Fatalf("initial archive state: %+v, %v", button, v.Texts())
	}
	nextSourceUpdate(t, updates)()
	v.Frame()
	if _, ok := v.Access(warning); ok || !v.HasText("已请求") || v.HasText("源文件已修改") || v.HasText("2 B / 5 B") {
		t.Fatalf("current file and past attempt expanded the shared row: %v", v.Texts())
	}
	click := func(name string) {
		t.Helper()
		if err := v.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	click("接收文件")
	moved := filepath.Join(dir, "moved.txt")
	if err := os.Rename(file.Path, moved); err != nil {
		t.Fatal(err)
	}
	v.Advance(2 * archiveCheckInterval)
	if a.sources.running {
		t.Fatal("an invisible archive was polled")
	}
	click("共享文件")
	nextSourceUpdate(t, updates)()
	v.Frame()
	reason := sourceReason(share.SourceStatus{Kind: share.SourceMissing})
	for _, theme := range []*ui.Theme{desktopTheme(ui.LightTheme()), desktopTheme(ui.DarkTheme())} {
		v.SetDark(theme.Dark)
		mark, ok := v.AccessByRole(ui.RoleButton, warning)
		name, named := v.Find(file.Name)
		if !ok || !named || !mark.Focusable || mark.Description != reason || v.HasText(reason) ||
			mark.Bounds.X+mark.Bounds.W > name.X || name.X-mark.Bounds.X-mark.Bounds.W > 12 ||
			!containsInk(v, mark.Bounds, theme.Danger) {
			t.Fatalf("dark=%v: warning %+v, file name %+v, texts %v", theme.Dark, mark, name, v.Texts())
		}
	}
	if _, ok := v.AccessByRole(ui.RoleButton, "从列表删除 "+file.Name); !ok || !v.HasText("已请求") || v.HasText("源文件已修改") {
		t.Fatalf("missing archived actions or history: %v", v.Texts())
	}
	mark, _ := v.Access(warning)
	v.Move(mark.Bounds.X+mark.Bounds.W/2, mark.Bounds.Y+mark.Bounds.H/2)
	v.Advance(time.Second)
	if !v.HasText(reason) {
		t.Fatalf("warning tooltip missing: %v", v.Texts())
	}
	v.Move(5, 5)
	for i := 0; i < 12 && !v.Focused(warning); i++ {
		v.Key(0, ui.KeyTab)
	}
	if !v.Focused(warning) {
		t.Fatal("Tab did not reach the file warning")
	}
	v.Key(0, ui.KeyEnter)
	for i := 0; i < 2; i++ {
		if i > 0 {
			click(warning)
		}
		if _, ok := v.AccessByRole(ui.RoleDialog, "源文件问题"); !ok || !v.HasText(reason) || !v.HasText(file.Path) {
			t.Fatalf("warning dialog: %v", v.Texts())
		}
		click("好")
	}
	if err := os.Rename(moved, file.Path); err != nil {
		t.Fatal(err)
	}
	v.Advance(archiveCheckInterval)
	nextSourceUpdate(t, updates)()
	a.server = &share.Server{}
	v.Frame()
	if _, ok := v.Access(warning); ok {
		t.Fatal("restoring the saved file left a warning")
	}
	_, hasCopy := v.AccessByRole(ui.RoleButton, "分享 / 复制 "+file.Name+" 的链接")
	if b, ok := v.AccessByRole(ui.RoleToggleButton, toggle); !ok || b.Disabled || b.Checked || hasCopy {
		t.Fatalf("restoring a source should allow a new share: %+v", b)
	}
}

func TestArchiveCheckFinishesAfterNewSelection(t *testing.T) {
	updates := make(chan func(), 1)
	s := archiveSources{update: func(fn func()) { updates <- fn }}
	old := history.File{Path: filepath.Join(t.TempDir(), "share"), Name: "share"}
	before := []share.Share{{File: old}}
	s.merge(before)
	s.refresh()
	stale := nextSourceUpdate(t, updates) // The old path was missing.
	if err := os.WriteFile(old.Path, []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	newer := old
	newer.Size, newer.SharedAt = 3, time.Now()
	latest := []share.Share{{File: newer}}
	s.merge(latest)
	s.refresh()
	stale()
	s.merge(latest)
	if latest[0].Source.Kind != share.SourceUnchecked {
		t.Fatalf("a stale result reached the new selection: %+v", latest[0].Source)
	}
	nextSourceUpdate(t, updates)()
	s.merge(latest)
	if latest[0].Source.Kind != share.SourceOK {
		t.Fatalf("new archive check: %+v", latest[0].Source)
	}
}

func TestPausedLinkAndDrainingSourceStates(t *testing.T) {
	meta := history.File{Name: "report", Path: "/example/report", SharedAt: time.Now()}
	older := meta
	older.Size++
	older.SharedAt = meta.SharedAt.Add(-time.Minute)
	current := share.Share{File: meta, ID: "paused", Source: share.SourceStatus{Kind: share.SourceUnavailable, Detail: "permission denied"}}
	draining := share.Share{File: older, ID: "old", Revoked: true, Source: share.SourceStatus{Kind: share.SourceReplaced}, Active: []share.Transfer{{IP: "192.168.0.5"}}}
	saved := []history.Summary{{File: meta, Completed: 3}}
	for _, input := range [][]share.Share{{draining, current}, {current, draining}} {
		rows := filesByPath(saved, input)
		if len(rows) != 1 || rows[0].Source != current.Source || rows[0].ID != current.ID ||
			len(rows[0].Active) != 1 || rows[0].Completed != 3 || transferTabStates(rows, nil)[0].status != "可下载 0 · 1 个下载连接" {
			t.Fatalf("paused link with an older reader: %+v", rows)
		}
		a := &application{server: &share.Server{}}
		v := ui.NewTester(func(c *ui.Context) { a.file(c, rows[0]) }, 550, 200)
		button, ok := v.AccessByRole(ui.RoleToggleButton, "共享 "+meta.Name)
		mark, warned := v.AccessByRole(ui.RoleButton, "查看 "+meta.Name+" 的源文件问题")
		_, hasCopy := v.AccessByRole(ui.RoleButton, "分享 / 复制 "+meta.Name+" 的链接")
		if !ok || button.Disabled || !button.Checked || !warned || !strings.Contains(mark.Description, current.Source.Detail) ||
			hasCopy || !v.HasText("已暂停") || !v.HasText("请求中") || v.HasText(draining.Active[0].IP) {
			t.Fatalf("paused link controls: %+v, %+v, %v", button, mark, v.Texts())
		}
	}
	rows := filesByPath(saved, []share.Share{draining})
	if rows[0].File != meta || rows[0].Source.Kind != share.SourceUnchecked || rows[0].ID != "" || len(rows[0].Active) != 1 {
		t.Fatalf("an older draining link changed the saved file's state: %+v", rows[0])
	}
}

func TestDownloadDialogRechecksRemovedFile(t *testing.T) {
	for _, stage := range []string{"open", "copy"} {
		t.Run(stage, func(t *testing.T) {
			store, err := history.Open("")
			if err != nil {
				t.Fatal(err)
			}
			server, err := share.Start(nil, 0, store)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := server.Close(); err != nil {
					t.Error(err)
				}
			})
			path := filepath.Join(t.TempDir(), "document.txt")
			if err := os.WriteFile(path, []byte("document"), 0600); err != nil {
				t.Fatal(err)
			}
			file, err := server.Share(path)
			if err != nil {
				t.Fatal(err)
			}
			link := server.Links(file.LinkPath)[0]
			a := &application{server: server, history: store}
			v := ui.NewTester(a.view, 550, 420)
			click := func(name string) {
				t.Helper()
				if err := v.Click(name); err != nil {
					t.Fatal(err)
				}
			}
			waitFor := func(ready func() bool) {
				t.Helper()
				deadline := time.Now().Add(3 * time.Second)
				for !ready() {
					if time.Now().After(deadline) {
						t.Fatalf("download check did not finish: %v", v.Texts())
					}
					time.Sleep(time.Millisecond)
					v.Frame()
				}
			}
			open := "分享 / 复制 " + file.Name + " 的链接"
			if stage == "copy" {
				click(open)
				waitFor(func() bool { return v.HasText(link.URL) })
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			if stage == "open" {
				click(open)
			} else {
				click("复制 127.0.0.1 的链接")
			}
			waitFor(func() bool { return a.problem.open })
			if a.links.open || len(server.Links(file.LinkPath)) != 0 || v.Clipboard() != "" || !v.HasText(path) ||
				!v.HasText(sourceReason(share.SourceStatus{Kind: share.SourceMissing})) {
				t.Fatalf("checked %s action: %v, clipboard %q", stage, v.Texts(), v.Clipboard())
			}
		})
	}
}
