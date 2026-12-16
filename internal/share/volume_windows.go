//go:build windows

package share

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func locateVolumePlatform(path string) (string, string, error) {
	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", "", err
	}
	// Volume mount paths can be longer than a drive letter. A volume
	// GUID, when available, can be queried directly after a remount.
	root := make([]uint16, max(len(path)+2, windows.MAX_PATH))
	if err := windows.GetVolumePathName(ptr, &root[0], uint32(len(root))); err != nil {
		return "", "", err
	}
	var name [windows.MAX_PATH]uint16
	if err := windows.GetVolumeNameForVolumeMountPoint(&root[0], &name[0], uint32(len(name))); err != nil {
		// Network shares and drives without a volume GUID use the original path.
		return "", "", nil
	}
	return "windows:guid:" + windows.UTF16ToString(name[:]), windows.UTF16ToString(root), nil
}

func resolveVolumePlatform(volumeID, relativePath string) (string, error) {
	name, ok := strings.CutPrefix(volumeID, "windows:guid:")
	if !ok {
		return "", volumeNotFound(volumeID)
	}
	paths, err := windowsVolumeMountPaths(name)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) || errors.Is(err, windows.ERROR_PATH_NOT_FOUND) || errors.Is(err, windows.ERROR_NOT_READY) {
		return "", volumeNotFound(volumeID)
	}
	if err != nil {
		return "", err
	}
	for _, mount := range paths {
		candidate := filepath.Join(mount, filepath.FromSlash(relativePath))
		if _, err := os.Stat(candidate); err == nil || !errors.Is(err, os.ErrNotExist) {
			return candidate, nil
		}
	}
	return "", volumeNotFound(volumeID)
}

func windowsVolumeMountPaths(volumeName string) ([]string, error) {
	volumePointer, err := windows.UTF16PtrFromString(volumeName)
	if err != nil {
		return nil, err
	}
	for size := 256; size <= 32768; {
		buffer := make([]uint16, size)
		var required uint32
		err := windows.GetVolumePathNamesForVolumeName(volumePointer, &buffer[0], uint32(len(buffer)), &required)
		if err == nil {
			return windowsMultiString(buffer), nil
		}
		if !errors.Is(err, windows.ERROR_MORE_DATA) {
			return nil, err
		}
		size = max(2*size, int(required))
	}
	return nil, windows.ERROR_MORE_DATA
}

func windowsMultiString(buffer []uint16) []string {
	var paths []string
	for start := 0; start < len(buffer) && buffer[start] != 0; {
		end := start
		for end < len(buffer) && buffer[end] != 0 {
			end++
		}
		paths = append(paths, windows.UTF16ToString(buffer[start:end]))
		start = end + 1
	}
	return paths
}
