//go:build darwin

package share

import (
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

const darwinDataVolumeRoot = "/System/Volumes/Data"

func locateVolumePlatform(path string) (string, string, error) {
	var stat unix.Statfs_t
	if err := unix.Statfs(path, &stat); err != nil {
		return "", "", err
	}
	mountPoint := unix.ByteSliceToString(stat.Mntonname[:])
	if mountPoint == "" {
		return "", "", nil
	}
	uuid, err := darwinVolumeUUID(mountPoint)
	if err != nil || uuid == "" {
		// Synthetic and network filesystems may not expose ATTR_VOL_UUID.
		return "", "", nil
	}
	// macOS firmlinks expose the Data volume through /Users and /private while
	// statfs reports the physical mount at /System/Volumes/Data.
	if mountPoint == darwinDataVolumeRoot && path != mountPoint && !strings.HasPrefix(path, mountPoint+"/") {
		mountPoint = string(filepath.Separator)
	}
	return "darwin:uuid:" + uuid, mountPoint, nil
}

func resolveVolumePlatform(volumeID, relativePath string) (string, error) {
	uuid, ok := strings.CutPrefix(strings.ToLower(volumeID), "darwin:uuid:")
	if !ok || uuid == "" || strings.ContainsAny(uuid, `/\`) {
		return "", volumeNotFound(volumeID)
	}
	mounts, err := darwinMountedFilesystems()
	if err != nil {
		return "", fmt.Errorf("find volume %q: %w", volumeID, err)
	}
	var first string
	for _, mount := range mounts {
		mountPoint := unix.ByteSliceToString(mount.Mntonname[:])
		if mountPoint == "" {
			continue
		}
		mountedUUID, err := darwinVolumeUUID(mountPoint)
		if err != nil || !strings.EqualFold(mountedUUID, uuid) {
			continue
		}
		candidate := filepath.Join(mountPoint, filepath.FromSlash(relativePath))
		if first == "" {
			first = candidate
		}
		if _, err := os.Stat(candidate); err == nil {
			return candidate, nil
		}
	}
	if first != "" {
		return first, nil
	}
	return "", volumeNotFound(volumeID)
}

func darwinMountedFilesystems() ([]unix.Statfs_t, error) {
	count, err := unix.Getfsstat(nil, unix.MNT_NOWAIT)
	if err != nil {
		return nil, err
	}
	if count <= 0 {
		return nil, nil
	}
	stats := make([]unix.Statfs_t, count)
	count, err = unix.Getfsstat(stats, unix.MNT_NOWAIT)
	if err != nil {
		return nil, err
	}
	return stats[:count], nil
}

func darwinVolumeUUID(path string) (string, error) {
	pathPointer, err := unix.BytePtrFromString(path)
	if err != nil {
		return "", err
	}
	attributes := unix.Attrlist{Bitmapcount: 5, Volattr: unix.ATTR_VOL_UUID}
	buffer := make([]byte, 4+16)
	_, _, errno := syscall.Syscall6(
		syscall.SYS_GETATTRLIST,
		uintptr(unsafe.Pointer(pathPointer)),
		uintptr(unsafe.Pointer(&attributes)),
		uintptr(unsafe.Pointer(&buffer[0])),
		uintptr(len(buffer)),
		0,
		0,
	)
	runtime.KeepAlive(pathPointer)
	if errno != 0 {
		return "", errno
	}
	length := binary.LittleEndian.Uint32(buffer[:4])
	if int(length) != len(buffer) {
		return "", errors.New("invalid volume UUID attribute")
	}
	uuid := [16]byte(buffer[4:])
	if uuid == [16]byte{} {
		return "", nil
	}
	return hex.EncodeToString(uuid[:]), nil
}
