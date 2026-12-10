package share

import (
	"fmt"
	"os"
	"syscall"
	"time"
)

func fileCreationAndIdentity(_ *os.File, info os.FileInfo) (time.Time, string, error) {
	stat := info.Sys().(*syscall.Stat_t)
	var created time.Time
	if stat.Birthtimespec != (syscall.Timespec{}) {
		created = time.Unix(stat.Birthtimespec.Unix())
	}
	return created, fmt.Sprintf("%d:%d", stat.Dev, stat.Ino), nil
}
