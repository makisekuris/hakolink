//go:build !windows && !darwin

package share

import "os"

func folderScanPlatformHidden(os.FileInfo) bool { return false }

func folderScanPlatformReparse(os.FileInfo) bool { return false }
