package share

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Match block devices by major:minor, not the device name assigned on
// this boot. Some FUSE drivers only expose the backing device as source.
func linuxVolumeIDs() (map[string]string, error) {
	const dir = "/dev/disk/by-uuid"
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
			// UUID symlinks are optional. The mount point and mount ID still
			// provide useful path-only change notifications.
			return map[string]string{}, nil
		}
		return nil, err
	}
	ids := make(map[string]string, len(entries))
	for _, entry := range entries {
		device, err := filepath.EvalSymlinks(filepath.Join(dir, entry.Name()))
		if err != nil {
			continue // The device may have just been unplugged.
		}
		id := "linux:uuid:" + strings.ToLower(entry.Name())
		ids[device] = id
		var stat unix.Stat_t
		if err := unix.Stat(device, &stat); err == nil && stat.Mode&unix.S_IFMT == unix.S_IFBLK {
			ids[fmt.Sprintf("%d:%d", unix.Major(stat.Rdev), unix.Minor(stat.Rdev))] = id
		}
	}
	return ids, nil
}

var unescapeMountField = strings.NewReplacer(`\040`, " ", `\011`, "\t", `\012`, "\n", `\134`, `\`)

const linuxMountInfoPath = "/proc/self/mountinfo"

func linuxMounts() (map[string]mountedVolume, error) {
	mounts, err := os.Open(linuxMountInfoPath)
	if err != nil {
		return nil, err
	}
	defer mounts.Close()
	return readLinuxMounts(mounts)
}

func readLinuxMounts(file *os.File) (map[string]mountedVolume, error) {
	ids, err := linuxVolumeIDs()
	if err != nil {
		return nil, err
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	return parseLinuxMountSnapshot(data, ids), nil
}

func parseLinuxMountSnapshot(data []byte, ids map[string]string) map[string]mountedVolume {
	mounts := make(map[string]mountedVolume)
	for line := range strings.Lines(string(data)) {
		info, fs, found := strings.Cut(line, " - ")
		fields, source := strings.Fields(info), strings.Fields(fs)
		if !found || len(fields) < 6 || len(source) < 2 {
			continue
		}
		id := ids[fields[2]]
		if id == "" {
			id = ids[unescapeMountField.Replace(source[1])]
		}
		mounts[unescapeMountField.Replace(fields[4])] = mountedVolume{
			id:       id,
			instance: fields[0],
		}
	}
	return mounts
}

func locateVolumePlatform(path string) (string, string, error) {
	mounts, err := linuxMounts()
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, os.ErrPermission) {
		// Containers and systems without udev can still use the original path.
		return "", "", nil
	}
	if err != nil {
		return "", "", err
	}
	for root := path; ; root = filepath.Dir(root) {
		if volume, mounted := mounts[root]; mounted {
			return volume.id, root, nil
		}
		if root == "/" {
			return "", "", nil
		}
	}
}

func resolveVolumePlatform(volumeID, relativePath string) (string, error) {
	mounts, err := linuxMounts()
	if err != nil {
		return "", err
	}
	for mount, volume := range mounts {
		if volume.id == volumeID {
			path := filepath.Join(mount, relativePath)
			if _, err := os.Stat(path); err == nil || !errors.Is(err, os.ErrNotExist) {
				return path, nil
			}
		}
	}
	return "", volumeNotFound(volumeID)
}
