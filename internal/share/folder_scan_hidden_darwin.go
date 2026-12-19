package share

import (
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

func folderScanPlatformHidden(info os.FileInfo) bool {
	return info.Sys().(*syscall.Stat_t).Flags&unix.UF_HIDDEN != 0
}

func folderScanPlatformReparse(os.FileInfo) bool { return false }
