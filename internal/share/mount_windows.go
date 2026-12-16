//go:build windows

package share

import (
	"context"
	"fmt"
	"math/bits"
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmDeviceChange = 0x0219
	wmApp          = 0x8000
	wmVolumeEvent  = wmApp + 1
	wmVolumeStop   = wmApp + 2

	dbtDeviceArrival        = 0x8000
	dbtDeviceRemoveComplete = 0x8004
	dbtDevtypVolume         = 0x0002
)

var (
	user32 = windows.NewLazySystemDLL("user32.dll")

	procCreateWindowExW  = user32.NewProc("CreateWindowExW")
	procDefWindowProcW   = user32.NewProc("DefWindowProcW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procDispatchMessageW = user32.NewProc("DispatchMessageW")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procPostMessageW     = user32.NewProc("PostMessageW")
	procRegisterClassExW = user32.NewProc("RegisterClassExW")
	procUnregisterClassW = user32.NewProc("UnregisterClassW")

	volumeWindowProc = windows.NewCallback(volumeWindowCallback)
)

// volumeMessage mirrors the complete native MSG, including its trailing
// lPrivate field. GetMessageW writes the entire structure.
type volumeMessage struct {
	hwnd      windows.HWND
	message   uint32
	wParam    uintptr
	lParam    uintptr
	timestamp uint32
	pointX    int32
	pointY    int32
	private   uint32
}

// volumeWindowClass mirrors WNDCLASSEXW. The unused fields stay zero-valued.
type volumeWindowClass struct {
	size        uint32
	style       uint32
	windowProc  uintptr
	classExtra  int32
	windowExtra int32
	instance    windows.Handle
	icon        windows.Handle
	cursor      windows.Handle
	background  windows.Handle
	menuName    *uint16
	className   *uint16
	iconSmall   windows.Handle
}

// Prefix of DEV_BROADCAST_VOLUME through dbcv_unitmask. Other device
// broadcasts only share the first three fields.
type volumeBroadcastVolume struct {
	size       uint32
	deviceType uint32
	reserved   uint32
	unitMask   uint32
}

// watchVolumes waits for future Windows volume arrival/removal notifications.
// Existing volumes are intentionally not enumerated here; callers perform
// their startup checks independently.
func watchVolumes(ctx context.Context, emit func(VolumeEvent)) error {
	if ctx.Err() != nil {
		return nil
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	var instance windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &instance); err != nil {
		return fmt.Errorf("get current module: %w", err)
	}
	className, err := windows.UTF16PtrFromString(fmt.Sprintf("HakoLinkVolumeWatcher-%d", windows.GetCurrentThreadId()))
	if err != nil {
		return fmt.Errorf("encode volume watcher class name: %w", err)
	}
	class := volumeWindowClass{
		size:       uint32(unsafe.Sizeof(volumeWindowClass{})),
		windowProc: volumeWindowProc,
		instance:   instance,
		className:  className,
	}
	if result, _, err := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&class))); result == 0 {
		return fmt.Errorf("register volume watcher window class: %w", err)
	}
	defer func() {
		procUnregisterClassW.Call(uintptr(unsafe.Pointer(className)), uintptr(instance))
	}()

	result, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0,
		0,
		0, 0, 0, 0,
		0, 0,
		uintptr(instance),
		0,
	)
	if result == 0 {
		return fmt.Errorf("create volume watcher window: %w", err)
	}
	hwnd := windows.HWND(result)
	defer procDestroyWindow.Call(uintptr(hwnd))

	// The callback only posts this private message. All filesystem work and
	// user callbacks run on this window's message-loop thread.
	stop := context.AfterFunc(ctx, func() {
		_, _, _ = procPostMessageW.Call(uintptr(hwnd), wmVolumeStop, 0, 0)
	})
	defer stop()

	for ctx.Err() == nil {
		var message volumeMessage
		result, _, callErr := procGetMessageW.Call(uintptr(unsafe.Pointer(&message)), uintptr(hwnd), 0, 0)
		switch int32(result) {
		case -1:
			return fmt.Errorf("get Windows message: %w", callErr)
		case 0:
			return nil
		}

		switch message.message {
		case wmVolumeEvent:
			processVolumeMask(uint32(message.lParam), message.wParam == dbtDeviceArrival, emit)
		case wmVolumeStop:
			return nil
		default:
			_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&message)))
		}
	}
	return nil
}

func processVolumeMask(mask uint32, mounted bool, emit func(VolumeEvent)) {
	for mask &= (1 << 26) - 1; mask != 0; mask &= mask - 1 {
		root := string('A'+rune(bits.TrailingZeros32(mask))) + `:\`
		event := VolumeEvent{Root: root, Mounted: mounted}
		if mounted {
			// The drive letter is still useful when the disk is not ready
			// to supply its stable identifier.
			if id, _, err := locateVolumePlatform(root); err == nil {
				event.VolumeID = id
			}
		}
		emit(event)
	}
}

func volumeWindowCallback(hwnd windows.HWND, message uint32, wParam uintptr, lParam unsafe.Pointer) uintptr {
	if message == wmDeviceChange && lParam != nil &&
		(wParam == dbtDeviceArrival || wParam == dbtDeviceRemoveComplete) {
		volume := (*volumeBroadcastVolume)(lParam)
		if volume.size >= uint32(unsafe.Sizeof(*volume)) && volume.deviceType == dbtDevtypVolume {
			_, _, _ = procPostMessageW.Call(uintptr(hwnd), wmVolumeEvent, wParam, uintptr(volume.unitMask))
			return 1
		}
	}

	result, _, _ := procDefWindowProcW.Call(uintptr(hwnd), uintptr(message), wParam, uintptr(lParam))
	return result
}
