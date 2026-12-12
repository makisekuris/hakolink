package sharing

import (
	"os"
	"path/filepath"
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
	panel.WatchSources(func(update func()) { updates <- update }, []history.Summary{{File: file}})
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
