//go:build windows

package desktop

import (
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	kernel32DLL = windows.NewLazySystemDLL("kernel32.dll")
	user32DLL   = windows.NewLazySystemDLL("user32.dll")
	ole32DLL    = windows.NewLazySystemDLL("ole32.dll")
	shell32DLL  = windows.NewLazySystemDLL("shell32.dll")
	dwmapiDLL   = windows.NewLazySystemDLL("dwmapi.dll")

	procCoInitializeEx     = ole32DLL.NewProc("CoInitializeEx")
	procCoUninitialize     = ole32DLL.NewProc("CoUninitialize")
	procCoCreateInstance   = ole32DLL.NewProc("CoCreateInstance")
	procCoTaskMemFree      = ole32DLL.NewProc("CoTaskMemFree")
	procSHCreateItemByPath = shell32DLL.NewProc("SHCreateItemFromParsingName")

	procOpenClipboard    = user32DLL.NewProc("OpenClipboard")
	procCloseClipboard   = user32DLL.NewProc("CloseClipboard")
	procEmptyClipboard   = user32DLL.NewProc("EmptyClipboard")
	procSetClipboardData = user32DLL.NewProc("SetClipboardData")
	procGlobalAlloc      = kernel32DLL.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32DLL.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32DLL.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32DLL.NewProc("GlobalFree")
	procRtlMoveMemory    = kernel32DLL.NewProc("RtlMoveMemory")
)

const (
	coInitApartmentThreaded = 0x2
	clsCtxInprocServer      = 0x1

	fosPickFolders     = 0x00000020
	fosForceFileSystem = 0x00000040
	fosPathMustExist   = 0x00000800
	sigdnFileSysPath   = 0x80058000
	hrErrorCancelled   = 0x800704C7

	cfUnicodeText = 13
	gmemMoveable  = 0x0002
)

var (
	clsidFileOpenDialog = windows.GUID{Data1: 0xDC1C5A9C, Data2: 0xE88A, Data3: 0x4DDE, Data4: [8]byte{0xA5, 0xA1, 0x60, 0xF8, 0x2A, 0x20, 0xAE, 0xF7}}
	iidIFileOpenDialog  = windows.GUID{Data1: 0xD57C7288, Data2: 0xD4AD, Data3: 0x4768, Data4: [8]byte{0xBE, 0x02, 0x9D, 0x96, 0x95, 0x32, 0xD9, 0x60}}
	iidIShellItem       = windows.GUID{Data1: 0x43826D1E, Data2: 0xE718, Data3: 0x42EE, Data4: [8]byte{0xBC, 0x55, 0xA1, 0xE2, 0x61, 0xC3, 0x7B, 0xFE}}
)

type fileOpenDialog struct {
	vtbl *[27]uintptr
}

type shellItem struct {
	vtbl *[8]uintptr
}

// PickFolder opens a native Windows IFileOpenDialog configured for folder selection
// using the active desktop language title.
func PickFolder(initialDir string) (string, error) {
	return PickFolderWithTitle(initialDir, "")
}

// PickFolderWithTitle opens a native Windows IFileOpenDialog configured for folder selection
// with an explicit dialog title on a dedicated STA thread so the WebView2 UI thread never blocks.
func PickFolderWithTitle(initialDir, title string) (string, error) {
	dialogTitle := strings.TrimSpace(title)
	if dialogTitle == "" {
		dialogTitle = folderPickerTitle(currentDesktopLanguage())
	}
	type result struct {
		path string
		err  error
	}
	ch := make(chan result, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hr, _, _ := procCoInitializeEx.Call(0, coInitApartmentThreaded)
		if int32(hr) >= 0 {
			defer procCoUninitialize.Call()
		}

		var dlg *fileOpenDialog
		hr, _, _ = procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&clsidFileOpenDialog)),
			0,
			clsCtxInprocServer,
			uintptr(unsafe.Pointer(&iidIFileOpenDialog)),
			uintptr(unsafe.Pointer(&dlg)),
		)
		if int32(hr) < 0 || dlg == nil {
			ch <- result{err: fmt.Errorf("create IFileOpenDialog failed: 0x%08x", uint32(hr))}
			return
		}
		defer syscall.SyscallN(dlg.vtbl[2], uintptr(unsafe.Pointer(dlg))) // Release

		// SetOptions (slot 9)
		var opts uint32
		if r, _, _ := syscall.SyscallN(dlg.vtbl[10], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&opts))); int32(r) >= 0 {
			opts |= fosPickFolders | fosForceFileSystem | fosPathMustExist
			syscall.SyscallN(dlg.vtbl[9], uintptr(unsafe.Pointer(dlg)), uintptr(opts))
		}

		// SetTitle (slot 17)
		if titlePtr, err := windows.UTF16PtrFromString(dialogTitle); err == nil {
			syscall.SyscallN(dlg.vtbl[17], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(titlePtr)))
		}

		// SetFolder (slot 12) if initialDir provided
		if initialDir != "" {
			if p, err := windows.UTF16PtrFromString(initialDir); err == nil {
				var item *shellItem
				r, _, _ := procSHCreateItemByPath.Call(
					uintptr(unsafe.Pointer(p)),
					0,
					uintptr(unsafe.Pointer(&iidIShellItem)),
					uintptr(unsafe.Pointer(&item)),
				)
				if int32(r) >= 0 && item != nil {
					syscall.SyscallN(dlg.vtbl[12], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(item)))
					syscall.SyscallN(item.vtbl[2], uintptr(unsafe.Pointer(item)))
				}
			}
		}

		// Show (slot 3) with owner 0 on dedicated STA thread
		hr, _, _ = syscall.SyscallN(dlg.vtbl[3], uintptr(unsafe.Pointer(dlg)), 0)
		if uint32(hr) == hrErrorCancelled {
			ch <- result{err: ErrCanceled}
			return
		}
		if int32(hr) < 0 {
			ch <- result{err: fmt.Errorf("folder dialog failed: 0x%08x", uint32(hr))}
			return
		}

		// GetResult (slot 20)
		var item *shellItem
		hr, _, _ = syscall.SyscallN(dlg.vtbl[20], uintptr(unsafe.Pointer(dlg)), uintptr(unsafe.Pointer(&item)))
		if int32(hr) < 0 || item == nil {
			ch <- result{err: fmt.Errorf("get selected folder failed: 0x%08x", uint32(hr))}
			return
		}
		defer syscall.SyscallN(item.vtbl[2], uintptr(unsafe.Pointer(item)))

		// IShellItem::GetDisplayName (slot 5)
		var namePtr *uint16
		hr, _, _ = syscall.SyscallN(item.vtbl[5], uintptr(unsafe.Pointer(item)), sigdnFileSysPath, uintptr(unsafe.Pointer(&namePtr)))
		if int32(hr) < 0 || namePtr == nil {
			ch <- result{err: fmt.Errorf("read folder path failed: 0x%08x", uint32(hr))}
			return
		}
		defer procCoTaskMemFree.Call(uintptr(unsafe.Pointer(namePtr)))

		ch <- result{path: windows.UTF16PtrToString(namePtr)}
	}()
	res := <-ch
	return res.path, res.err
}

// OpenFolder opens dir in Windows Explorer.
func OpenFolder(dir string) error {
	return exec.Command("explorer.exe", dir).Start()
}

// SetClipboardText copies UTF-8 text to the Windows clipboard as CF_UNICODETEXT.
func SetClipboardText(text string) error {
	u16, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	byteLen := len(u16) * 2
	hMem, _, callErr := procGlobalAlloc.Call(gmemMoveable, uintptr(byteLen))
	if hMem == 0 {
		return callErr
	}
	ptr, _, callErr := procGlobalLock.Call(hMem)
	if ptr == 0 {
		procGlobalFree.Call(hMem)
		return callErr
	}
	procRtlMoveMemory.Call(ptr, uintptr(unsafe.Pointer(&u16[0])), uintptr(byteLen))
	procGlobalUnlock.Call(hMem)

	r, _, callErr := procOpenClipboard.Call(0)
	if r == 0 {
		procGlobalFree.Call(hMem)
		return callErr
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	if r, _, callErr := procSetClipboardData.Call(cfUnicodeText, hMem); r == 0 {
		procGlobalFree.Call(hMem)
		return callErr
	}
	return nil
}
