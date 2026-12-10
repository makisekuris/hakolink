package share

import (
	"fmt"
	"os"
	"syscall"
	"time"
)

func fileCreationAndIdentity(_ *os.File, info os.FileInfo) (time.Time, string, error) {
	stat := info.Sys().(*syscall.Stat_t)
	return time.Time{}, fmt.Sprintf("%d:%d", stat.Dev, stat.Ino), nil
}
