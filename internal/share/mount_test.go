package share

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"hakolink/internal/history"
)

func TestVolumeChangesDetectReplacementAndIgnoreUnchangedMounts(t *testing.T) {
	before := map[string]mountedVolume{
		"other": {id: "other", instance: "1"},
		"drive": {id: "same", instance: "2"},
	}
	after := map[string]mountedVolume{
		"other": {id: "other", instance: "1"},
		"drive": {id: "same", instance: "3"},
	}
	var events []VolumeEvent
	emitVolumeChanges(before, after, func(event VolumeEvent) { events = append(events, event) })
	want := []VolumeEvent{{Root: "drive", VolumeID: "same"}, {Root: "drive", VolumeID: "same", Mounted: true}}
	if !slices.Equal(events, want) {
		t.Fatalf("volume events = %+v", events)
	}
	root := t.TempDir()
	event := VolumeEvent{Root: root, VolumeID: "drive", Mounted: true}
	sibling := filepath.Join(root+"-old", "item")
	if !event.Affects(filepath.Join(root, "dir", "item"), "") || event.Affects(sibling, "") ||
		!event.Affects(sibling, "drive") || event.Affects(sibling, "other") {
		t.Fatal("expected a path under the mount or a matching stable ID")
	}
}

func TestVolumeEventChecksOnlyAffectedShares(t *testing.T) {
	s := handlerServer(t)
	path, _ := addFile(t, s, "first", []byte("first"))
	first, err := s.ShareWithLimits(path, history.ShareLimits{LifetimeHours: 1, MaxRequests: 3})
	if err != nil {
		t.Fatal(err)
	}
	if got := request(s, "GET", first.LinkPath, nil); got.Code != 200 {
		t.Fatal(got.Code)
	}
	otherPath, other := addFile(t, s, "elsewhere", []byte("other"))
	// Touching the other drive would discover this deletion and revoke it.
	if err := os.Remove(otherPath); err != nil {
		t.Fatal(err)
	}
	event := VolumeEvent{Root: filepath.Dir(path)}
	s.VolumeChanged(event)
	if s.Links(first.LinkPath) != nil || len(s.Links(other.LinkPath)) == 0 {
		t.Fatal("unmount affected the wrong files")
	}
	if got := linkRequest(s, "GET", first.LinkPath, "text/html"); got.Code != 200 || s.Links(first.LinkPath) != nil {
		t.Fatal("viewing the page triggered a source check")
	}
	event.Mounted = true
	s.VolumeChanged(event)
	s.inFlight.Wait()
	if len(s.Links(first.LinkPath)) == 0 || len(s.Links(other.LinkPath)) == 0 {
		t.Fatal("mount failed to restore the affected item or probed an unrelated item")
	}
	row := s.files[first.ID]
	if row.file != nil || row.share.UsedRequests != 1 || row.share.SharedAt != first.SharedAt {
		t.Fatalf("unexpected remount state: %+v", row.share)
	}
	if err := s.Revoke(first.ID); err != nil {
		t.Fatal(err)
	}
	s.VolumeChanged(event)
	s.inFlight.Wait()
	if s.Links(first.LinkPath) != nil {
		t.Fatal("mount enabled a manually revoked link")
	}
}

func TestRemountWaitsForStaleHandleAndChecksContent(t *testing.T) {
	s := handlerServer(t)
	path, link := addFile(t, s, "file", []byte("first"))
	f := s.acquireDownload(link.ID)
	if open, state := s.checkSource(f); !open || state != SourceOK {
		t.Fatal("failed to acquire source")
	}
	reader := &Transfer{IP: "127.0.0.1", StartedAt: time.Now(), TotalBytes: uint64(link.Size)}
	if s.beginDownload(f, reader, "", nil) != downloadAccepted {
		t.Fatal("could not start download")
	}
	event := VolumeEvent{Root: filepath.Dir(path)}
	s.VolumeChanged(event)
	if f.share.Source.Kind != SourceWaiting {
		t.Fatal("disconnect did not suspend downloads")
	}
	if s.beginDownload(f, &Transfer{}, "", nil) != downloadUnavailable {
		t.Fatal("disconnect before admission consumed a download")
	}
	event.Mounted = true
	s.VolumeChanged(event)
	if s.Links(link.LinkPath) != nil || f.contentChanged.Err() == nil {
		t.Fatal("old descriptor survived a disconnect")
	}
	s.finishDownload(f, reader, "", false)
	s.releaseDownload(f)
	s.inFlight.Wait()
	if records := s.store.Downloads(path); len(records) != 1 || records[0].Attempts[0].Status != history.Interrupted {
		t.Fatalf("disconnect should interrupt one download: %+v", records)
	}
	if f.file != nil || len(s.Links(link.LinkPath)) == 0 {
		t.Fatal("releasing the last stale reader did not resume the link")
	}
	event.Mounted = false
	s.VolumeChanged(event)
	if err := os.WriteFile(path, []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, link.ModifiedAt, link.ModifiedAt); err != nil {
		t.Fatal(err)
	}
	event.Mounted = true
	s.VolumeChanged(event)
	s.inFlight.Wait()
	if len(s.Snapshot()) != 0 || request(s, "GET", link.LinkPath, nil).Code != 404 {
		t.Fatal("mount exposed a replacement with identical metadata")
	}
}

func TestVolumeWatcherStopsWhileIdle(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- WatchVolumes(ctx, func(VolumeEvent) {}) }()
	select {
	case err := <-done:
		if errors.Is(err, errors.ErrUnsupported) {
			t.Skip(err)
		}
		t.Fatalf("watcher exited before cancellation: %v", err)
	case <-time.After(100 * time.Millisecond):
		cancel()
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("watcher did not wake on cancellation")
	}
}
