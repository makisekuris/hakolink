package share

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
)

// Include FILE_SHARE_DELETE so an open download descriptor lets the owner
// rename, delete, or atomically replace the published path.
func openSourceFile(path string) (*os.File, error) {
	name := filepath.FromSlash(path)
	if len(name) >= 248 && filepath.IsAbs(name) &&
		!strings.HasPrefix(name, "\\\\?\\") && !strings.HasPrefix(name, "\\\\.\\") {
		if unc, ok := strings.CutPrefix(name, "\\\\"); ok {
			name = "\\\\?\\UNC\\" + unc
		} else {
			name = "\\\\?\\" + name
		}
	}
	ptr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	mode := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
	handle, err := windows.CreateFile(ptr, windows.GENERIC_READ, mode, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

// DeleteFile can leave a name inaccessible until the final handle closes.
// Distinguish this from a temporary access denial on the same path.
func sourceDeletePending(file *os.File, pathErr error) bool {
	if errors.Is(pathErr, windows.ERROR_DELETE_PENDING) {
		return true
	}
	if !errors.Is(pathErr, os.ErrPermission) {
		return false
	}
	var info struct { // Win32 FILE_STANDARD_INFO
		AllocationSize, EndOfFile int64
		NumberOfLinks             uint32
		DeletePending, Directory  uint8
	}
	err := windows.GetFileInformationByHandleEx(windows.Handle(file.Fd()), windows.FileStandardInfo,
		(*byte)(unsafe.Pointer(&info)), uint32(unsafe.Sizeof(info)))
	runtime.KeepAlive(file)
	return err == nil && info.DeletePending != 0
}
