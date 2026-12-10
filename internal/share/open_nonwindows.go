//go:build !windows

package share

import "os"

func openSourceFile(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|nonblockingOpen, 0)
}

func sourceDeletePending(*os.File, error) bool { return false }
