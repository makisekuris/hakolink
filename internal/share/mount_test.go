package share

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"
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
