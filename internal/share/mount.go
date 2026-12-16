package share

import (
	"context"
	"path/filepath"
)

// VolumeEvent identifies one mount point. A stable ID, when available,
// also matches a drive returning under another path.
type VolumeEvent struct {
	Root     string
	VolumeID string
	Mounted  bool
}

func (e VolumeEvent) Affects(path, volumeID string) bool {
	if e.VolumeID != "" && e.VolumeID == volumeID {
		return true
	}
	if e.Root == "" {
		return false
	}
	relative, err := filepath.Rel(e.Root, path)
	return err == nil && filepath.IsLocal(relative)
}

// WatchVolumes blocks until cancellation or a system error. The initial
// volume list is a baseline, not a second round of startup checks.
func WatchVolumes(ctx context.Context, emit func(VolumeEvent)) error {
	return watchVolumes(ctx, emit)
}

type mountedVolume struct {
	id       string // Persistent volume identifier, if available.
	instance string // System identifier for this particular mount.
}

func emitVolumeChanges(before, after map[string]mountedVolume, emit func(VolumeEvent)) {
	// A mount point can be reused between two system notifications. Always
	// process departures before arrivals, including moves to another root.
	for root, old := range before {
		if current, ok := after[root]; !ok || current.instance != old.instance {
			emit(VolumeEvent{Root: root, VolumeID: old.id})
		}
	}
	for root, current := range after {
		if old, ok := before[root]; !ok || current.instance != old.instance {
			emit(VolumeEvent{Root: root, VolumeID: current.id, Mounted: true})
		}
	}
}
