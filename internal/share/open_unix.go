//go:build unix

package share

import "syscall"

// A regular file can be replaced by a FIFO between Stat and OpenFile.
const nonblockingOpen = syscall.O_NONBLOCK
