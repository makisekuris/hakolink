package share

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// locateVolume records the stable volume identifier and the path relative to
// that volume. The path is resolved through symlinks before it is mapped so a
// symlink which crosses a mount boundary cannot be restored on the wrong
// volume. Platforms without a stable volume identifier return two empty
// strings and a nil error.
func locateVolume(path string) (volumeID, relativePath string, err error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", "", err
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", "", err
	}

	volumeID, root, err := locateVolumePlatform(absolute)
	if err != nil || volumeID == "" {
		return volumeID, "", err
	}
	relative, err := filepath.Rel(root, absolute)
	if err != nil {
		return "", "", err
	}
	relativePath, err = cleanVolumeRelativePath(filepath.ToSlash(relative))
	if err != nil {
		return "", "", err
	}
	return volumeID, relativePath, nil
}

// resolveVolume finds the current mount point for volumeID and appends the
// validated path stored relative to that volume. It intentionally does not
// open the result: callers must open it and call locateVolume again before
// accepting it as the saved source.
func resolveVolume(volumeID, relativePath string) (string, error) {
	if volumeID == "" {
		return "", volumeNotFound(volumeID)
	}
	relativePath, err := cleanVolumeRelativePath(relativePath)
	if err != nil {
		return "", err
	}
	return resolveVolumePlatform(volumeID, relativePath)
}

func cleanVolumeRelativePath(path string) (string, error) {
	native := filepath.FromSlash(path)
	if !filepath.IsLocal(native) || strings.IndexByte(path, 0) >= 0 {
		return "", errors.New("invalid volume-relative path")
	}
	return filepath.ToSlash(filepath.Clean(native)), nil
}

func volumeNotFound(volumeID string) error {
	return fmt.Errorf("volume %q is unavailable: %w", volumeID, os.ErrNotExist)
}
