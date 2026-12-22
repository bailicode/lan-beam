//go:build windows

package desktop

import (
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	procCreateMutexW = kernel32DLL.NewProc("CreateMutexW")
	procFindWindowW  = user32DLL.NewProc("FindWindowW")
)

const singleInstanceMutexName = `Local\LANBeam_Desktop_SingleInstance_v1`

// SingleInstanceGuard holds the OS mutex preventing duplicate desktop instances.
type SingleInstanceGuard struct {
	handle windows.Handle
}

// AcquireSingleInstance tries to claim the desktop mutex. When another instance
// is already running, it signals the existing tray window to restore and returns (nil, true).
func AcquireSingleInstance() (*SingleInstanceGuard, bool) {
	return acquireNamedMutex(singleInstanceMutexName, true)
}

func acquireNamedMutex(name string, activateExisting bool) (*SingleInstanceGuard, bool) {
	namePtr, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return &SingleInstanceGuard{}, false
	}
	h, _, callErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(namePtr)))
	if h == 0 {
		return &SingleInstanceGuard{}, false
	}
	if callErr == windows.ERROR_ALREADY_EXISTS || callErr == syscall.Errno(183) {
		_ = windows.CloseHandle(windows.Handle(h))
		if activateExisting {
			if clsPtr, err := windows.UTF16PtrFromString(trayWindowClass); err == nil {
				if hwnd, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(clsPtr)), 0); hwnd != 0 {
					procPostMessageW.Call(hwnd, wmAppActivate, 0, 0)
				}
			}
		}
		return nil, true
	}
	return &SingleInstanceGuard{handle: windows.Handle(h)}, false
}

// Release frees the single-instance mutex handle.
func (g *SingleInstanceGuard) Release() {
	if g == nil || g.handle == 0 {
		return
	}
	_ = windows.CloseHandle(g.handle)
	g.handle = 0
}
