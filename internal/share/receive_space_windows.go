package share

import (
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

func receiveFilesystemSpace(directory string) (ReceiveSpace, error) {
	directory = filepath.FromSlash(directory)
	// GetDiskFreeSpaceEx requires a trailing backslash for UNC paths.
	if strings.HasPrefix(directory, "\\\\") && !strings.HasSuffix(directory, "\\") {
		directory += "\\"
	}
	path, err := windows.UTF16PtrFromString(directory)
	if err != nil {
		return ReceiveSpace{}, err
	}
	var space ReceiveSpace
	err = windows.GetDiskFreeSpaceEx(path, &space.Available, &space.Total, nil)
	return space, err
}
