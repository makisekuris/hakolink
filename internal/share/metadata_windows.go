package share

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func fileCreationAndIdentity(file *os.File, info os.FileInfo) (time.Time, string, error) {
	var id windows.ByHandleFileInformation
	err := windows.GetFileInformationByHandle(windows.Handle(file.Fd()), &id)
	runtime.KeepAlive(file)
	if err != nil {
		return time.Time{}, "", &os.PathError{Op: "GetFileInformationByHandle", Path: file.Name(), Err: err}
	}
	birth := info.Sys().(*syscall.Win32FileAttributeData).CreationTime
	var created time.Time
	if birth != (syscall.Filetime{}) {
		created = time.Unix(0, birth.Nanoseconds())
	}
	index := uint64(id.FileIndexHigh)<<32 | uint64(id.FileIndexLow)
	return created, fmt.Sprintf("%d:%d", id.VolumeSerialNumber, index), nil
}
