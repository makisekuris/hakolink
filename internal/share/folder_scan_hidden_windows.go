//go:build windows

package share

import (
	"os"
	"syscall"

	"golang.org/x/sys/windows"
)

func folderScanPlatformHidden(info os.FileInfo) bool {
	return info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_HIDDEN != 0
}

func folderScanPlatformReparse(info os.FileInfo) bool {
	return info.Sys().(*syscall.Win32FileAttributeData).FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}
