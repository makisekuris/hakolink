package sharing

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

func TestArchivePollingResumesWithSharingTab(t *testing.T) {
	updates := make(chan func(), 1)
	file := history.File{Path: filepath.Join(t.TempDir(), "file.txt"), Name: "file.txt"}
	panel := &Panel{}
	panel.WatchSources(func(update func()) { updates <- update }, []history.Summary{{File: file}}, nil)
	nextSourceUpdate(t, updates)()
	visible := false
	v := ui.NewTester(func(c *ui.Context) {
		panel.sources.frame(c, []share.Share{{File: file}}, visible)
	}, 600, 420)
	v.Advance(2 * archiveCheckInterval)
	v.Frame()
	if panel.sources.running {
		t.Fatal("hidden file list started a periodic check")
	}
	visible = true
	v.Frame()
	if !panel.sources.running {
		t.Fatal("returning to the file list did not refresh sources")
	}
	nextSourceUpdate(t, updates)()
}

func TestWatchSourcesSkipsRestoredLiveLinks(t *testing.T) {
	file := history.File{Path: filepath.Join(t.TempDir(), "archive.bin"), Name: "archive.bin"}
	live := share.Share{
		File: file, ID: "saved-link", LinkPath: "/s/saved-link",
		Source: share.SourceStatus{Kind: share.SourceWaiting, Detail: "正在等待外置存储恢复。"},
	}
	panel := &Panel{}
	panel.WatchSources(func(func()) { t.Fatal("restored link was archived for a duplicate check") }, []history.Summary{{File: file}}, []share.Share{live})
	if panel.sources.running || len(panel.sources.files) != 0 {
		t.Fatalf("restored live link entered archive polling: running=%t files=%v", panel.sources.running, panel.sources.files)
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

func TestWaitingLinkKeepsOriginalURLWithoutDownloadActions(t *testing.T) {
	file := share.Share{
		File: history.File{Name: "archive.bin", Path: "/vol/archive.bin"},
		ID:   "saved-link", LinkPath: "/s/saved-link", UsedRequests: 2,
		Source: share.SourceStatus{Kind: share.SourceWaiting, Detail: "正在等待外置存储恢复。"},
	}
	panel := &Panel{}
	view := ui.NewTester(func(c *ui.Context) {
		View{Panel: panel, Server: func() *share.Server { return &share.Server{} }}.List(c, []share.Share{file}, false)
	}, 600, 220)

	switchControl, ok := view.AccessByRole(ui.RoleSwitch, "共享 "+file.Name)
	if !ok || !switchControl.Checked || switchControl.Disabled || !view.HasText("等待恢复") {
		t.Fatalf("waiting link control: %+v, %v", switchControl, view.Texts())
	}
	if _, ok := view.AccessByRole(ui.RoleButton, "分享 / 复制 "+file.Name+" 的链接"); ok {
		t.Fatal("waiting link exposed a copy action")
	}
	if !strings.Contains(switchControl.Description, file.Source.Detail) {
		t.Fatalf("waiting link explanation = %q, want %q", switchControl.Description, file.Source.Detail)
	}
}
