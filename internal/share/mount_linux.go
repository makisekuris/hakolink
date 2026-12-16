package share

import (
	"context"
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// The mount namespace signals POLLPRI on this descriptor when it changes.
// Poll sleeps indefinitely until that event or the cancellation pipe closes.
func watchVolumes(ctx context.Context, emit func(VolumeEvent)) error {
	mounts, err := os.Open(linuxMountInfoPath)
	if err != nil {
		return err
	}
	defer mounts.Close()
	before, err := readLinuxMounts(mounts)
	if err != nil {
		return err
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return err
	}
	defer reader.Close()
	defer writer.Close()
	stop := context.AfterFunc(ctx, func() { writer.Close() })
	defer stop()
	fds := []unix.PollFd{
		{Fd: int32(mounts.Fd()), Events: unix.POLLPRI},
		{Fd: int32(reader.Fd()), Events: unix.POLLIN},
	}
	for ctx.Err() == nil {
		_, err := unix.Poll(fds, -1)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err
		}
		if ctx.Err() != nil {
			return nil
		}
		// Linux may set POLLERR alongside POLLPRI for a normal change.
		if fds[0].Revents&unix.POLLPRI == 0 {
			return fmt.Errorf("unexpected mount events %#x, pipe events %#x", fds[0].Revents, fds[1].Revents)
		}
		after, err := readLinuxMounts(mounts)
		if err != nil {
			return err
		}
		emitVolumeChanges(before, after, emit)
		before = after
	}
	return nil
}
