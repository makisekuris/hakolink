package share

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// EVFILT_FS reports that the mount table changed. Read the cached table
// only on those events and request a UUID only for a newly mounted disk.
func darwinMounts(previous map[string]mountedVolume) (map[string]mountedVolume, error) {
	mounts, err := darwinMountedFilesystems()
	if err != nil {
		return nil, err
	}
	current := make(map[string]mountedVolume, len(mounts))
	for _, mount := range mounts {
		root := unix.ByteSliceToString(mount.Mntonname[:])
		instance := fmt.Sprint(mount.Fsid.Val)
		volume := previous[root]
		if volume.instance != instance {
			volume = mountedVolume{instance: instance}
			if previous != nil {
				if uuid, err := darwinVolumeUUID(root); err == nil && uuid != "" {
					volume.id = "darwin:uuid:" + uuid
				}
			}
		}
		current[root] = volume
	}
	return current, nil
}

func watchVolumes(ctx context.Context, emit func(VolumeEvent)) error {
	queue, err := unix.Kqueue()
	if err != nil {
		return err
	}
	defer unix.Close(queue)
	unix.CloseOnExec(queue)
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	defer writer.Close()
	// Closing the write end wakes the blocking kevent even on an idle system.
	stop := context.AfterFunc(ctx, func() { writer.Close() })
	defer stop()
	const ( // sys/mount.h
		vqMount   = 0x0008
		vqUnmount = 0x0010
	)
	changes := []unix.Kevent_t{
		{Filter: unix.EVFILT_FS, Flags: unix.EV_ADD | unix.EV_CLEAR, Fflags: vqMount | vqUnmount},
		{Filter: unix.EVFILT_READ, Ident: uint64(reader.Fd()), Flags: unix.EV_ADD},
	}
	if _, err := unix.Kevent(queue, changes, nil, nil); err != nil {
		return err
	}
	before, err := darwinMounts(nil)
	if err != nil {
		return err
	}
	var events [1]unix.Kevent_t
	for ctx.Err() == nil {
		_, err := unix.Kevent(queue, nil, events[:], nil)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		if events[0].Filter == unix.EVFILT_READ {
			return nil
		}
		after, err := darwinMounts(before)
		if err != nil {
			return err
		}
		emitVolumeChanges(before, after, emit)
		before = after
	}
	return nil
}
