//go:build !darwin && !linux && !windows

package share

func locateVolumePlatform(string) (volumeID, root string, err error) {
	return "", "", nil
}

func resolveVolumePlatform(volumeID, _ string) (string, error) {
	return "", volumeNotFound(volumeID)
}
