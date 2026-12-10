//go:build !darwin && !linux && !windows

package share

import (
	"os"
	"time"
)

func fileCreationAndIdentity(*os.File, os.FileInfo) (time.Time, string, error) {
	return time.Time{}, "", nil
}
