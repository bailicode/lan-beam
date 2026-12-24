//go:build windows

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	tokenElevationTypeDefault = 1
	tokenElevationTypeFull    = 2
	tokenElevationTypeLimited = 3

	clsCtxLocalServer = 0x4
	swcDesktop        = 0x8
	swfoNeedDispatch  = 0x1
	svgioBackground   = 0x0

	vtEmpty           = 0
	vtI4              = 3
	vtBstr            = 8
	dispatchMethod    = 0x1
	localeUserDefault = 0x0400
	swShowNormal      = 1

	noDeElevateFlagArg = "--no-deelevate"
	noDeElevateEnvName = "LANBEAM_NO_DEELEVATE"
)

var (
	oleaut32DLL                  = windows.NewLazySystemDLL("oleaut32.dll")
	procSysAllocString           = oleaut32DLL.NewProc("SysAllocString")
	procSysFreeString            = oleaut32DLL.NewProc("SysFreeString")
	procGetShellWindow           = user32DLL.NewProc("GetShellWindow")
	procGetWindowThreadProcessId = user32DLL.NewProc("GetWindowThreadProcessId")

	// CLSID_ShellWindows: {9BA05972-F6A8-11CF-A442-00A0C90A8F39}
	clsidShellWindows = windows.GUID{Data1: 0x9BA05972, Data2: 0xF6A8, Data3: 0x11CF, Data4: [8]byte{0xA4, 0x42, 0x00, 0xA0, 0xC9, 0x0A, 0x8F, 0x39}}
	// IID_IShellWindows: {85CB6900-4D95-11CF-960C-0080C7F4EE85}
	iidIShellWindows = windows.GUID{Data1: 0x85CB6900, Data2: 0x4D95, Data3: 0x11CF, Data4: [8]byte{0x96, 0x0C, 0x00, 0x80, 0xC7, 0xF4, 0xEE, 0x85}}
	// IID_IServiceProvider: {6D5140C1-7436-11CE-8034-00AA006009FA}
	iidIServiceProvider = windows.GUID{Data1: 0x6D5140C1, Data2: 0x7436, Data3: 0x11CE, Data4: [8]byte{0x80, 0x34, 0x00, 0xAA, 0x00, 0x60, 0x09, 0xFA}}
	// SID_STopLevelBrowser: {4C96BE40-915C-11CF-99D3-00AA004AE837}
	sidSTopLevelBrowser = windows.GUID{Data1: 0x4C96BE40, Data2: 0x915C, Data3: 0x11CF, Data4: [8]byte{0x99, 0xD3, 0x00, 0xAA, 0x00, 0x4A, 0xE8, 0x37}}
	// IID_IShellBrowser: {000214E2-0000-0000-C000-000000000046}
	iidIShellBrowser = windows.GUID{Data1: 0x000214E2, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	// IID_IDispatch: {00020400-0000-0000-C000-000000000046}
	iidIDispatch = windows.GUID{Data1: 0x00020400, Data2: 0x0000, Data3: 0x0000, Data4: [8]byte{0xC0, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x46}}
	// IID_IShellFolderViewDual: {E7A1AF80-4D96-11CF-960C-0080C7F4EE85}
	iidIShellFolderViewDual = windows.GUID{Data1: 0xE7A1AF80, Data2: 0x4D96, Data3: 0x11CF, Data4: [8]byte{0x96, 0x0C, 0x00, 0x80, 0xC7, 0xF4, 0xEE, 0x85}}
	iidNull                 windows.GUID
)

type comVariant struct {
	vt         uint16
	wReserved1 uint16
	wReserved2 uint16
	wReserved3 uint16
	val        uintptr
	pad        uintptr
}

type dispParams struct {
	rgvarg            *comVariant
	rgdispidNamedArgs *int32
	cArgs             uint32
	cNamedArgs        uint32
}

type comUnknown struct {
	vtbl *[16]uintptr
}

type comDispatch struct {
	vtbl *[8]uintptr
}

type comShellWindows struct {
	vtbl *[16]uintptr
}

type comServiceProvider struct {
	vtbl *[4]uintptr
}

type comShellBrowser struct {
	vtbl *[16]uintptr
}

type comShellView struct {
	vtbl *[16]uintptr
}

type comShellFolderViewDual struct {
	vtbl *[8]uintptr
}

type deElevateContext struct {
	FlagDisabled   bool
	EnvDisabled    bool
	SelfElevation  uint32
	HasShellWindow bool
	ShellElevation uint32
}

func shouldDeElevate(c deElevateContext) bool {
	if c.FlagDisabled || c.EnvDisabled {
		return false
	}
	if c.SelfElevation != tokenElevationTypeFull {
		return false
	}
	if !c.HasShellWindow {
		return false
	}
	return c.ShellElevation != tokenElevationTypeFull
}

func isNoDeElevateEnv(val string) bool {
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func hasNoDeElevateFlag(args []string) bool {
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == noDeElevateFlagArg || arg == "-no-deelevate" ||
			strings.HasPrefix(arg, noDeElevateFlagArg+"=") ||
			strings.HasPrefix(arg, "-no-deelevate=") {
			return true
		}
	}
	return false
}

func buildDeElevateArgs(origArgs []string) string {
	args := make([]string, len(origArgs), len(origArgs)+1)
	copy(args, origArgs)
	if !hasNoDeElevateFlag(args) {
		args = append(args, noDeElevateFlagArg)
	}
	escaped := make([]string, len(args))
	for i, a := range args {
		escaped[i] = windows.EscapeArg(a)
	}
	return strings.Join(escaped, " ")
}

func queryTokenElevationType(tok windows.Token) (uint32, error) {
	var elevType uint32
	var outLen uint32
	err := windows.GetTokenInformation(
		tok,
		windows.TokenElevationType,
		(*byte)(unsafe.Pointer(&elevType)),
		uint32(unsafe.Sizeof(elevType)),
		&outLen,
	)
	if err != nil {
		return 0, err
	}
	return elevType, nil
}

func querySelfElevationType() (uint32, error) {
	return queryTokenElevationType(windows.GetCurrentProcessToken())
}

func queryShellExplorerElevation() (hasShell bool, elevType uint32, err error) {
	hwnd, _, _ := procGetShellWindow.Call()
	if hwnd == 0 {
		return false, 0, nil
	}
	var pid uint32
	procGetWindowThreadProcessId.Call(hwnd, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return false, 0, nil
	}
	hProc, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return true, 0, err
	}
	defer windows.CloseHandle(hProc)

	var tok windows.Token
	if err := windows.OpenProcessToken(hProc, windows.TOKEN_QUERY, &tok); err != nil {
		return true, 0, err
	}
	defer tok.Close()

	elev, err := queryTokenElevationType(tok)
	if err != nil {
		return true, 0, err
	}
	return true, elev, nil
}

func allocBSTR(s string) (uintptr, error) {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		return 0, err
	}
	b, _, _ := procSysAllocString.Call(uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	if b == 0 {
		return 0, fmt.Errorf("SysAllocString failed for length %d", len(s))
	}
	return b, nil
}

// shellExecuteViaExplorer launches exePath through the desktop Explorer shell's
// IShellDispatch2::ShellExecute so the child process inherits Explorer's standard-user token.
func shellExecuteViaExplorer(exePath, args, workDir string) error {
	errCh := make(chan error, 1)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		hr, _, _ := procCoInitializeEx.Call(0, coInitApartmentThreaded)
		if int32(hr) >= 0 {
			defer procCoUninitialize.Call()
		}

		var sw *comShellWindows
		hr, _, _ = procCoCreateInstance.Call(
			uintptr(unsafe.Pointer(&clsidShellWindows)),
			0,
			clsCtxLocalServer,
			uintptr(unsafe.Pointer(&iidIShellWindows)),
			uintptr(unsafe.Pointer(&sw)),
		)
		if int32(hr) < 0 || sw == nil {
			errCh <- fmt.Errorf("CoCreateInstance(ShellWindows) failed: 0x%08x", uint32(hr))
			return
		}
		defer syscall.SyscallN(sw.vtbl[slotRelease], uintptr(unsafe.Pointer(sw)))

		var vEmpty comVariant
		vEmpty.vt = vtEmpty
		var hwnd int32
		var deskDisp *comUnknown
		// IShellWindows::FindWindowSW (slot 15)
		hr, _, _ = syscall.SyscallN(
			sw.vtbl[15],
			uintptr(unsafe.Pointer(sw)),
			uintptr(unsafe.Pointer(&vEmpty)),
			uintptr(unsafe.Pointer(&vEmpty)),
			swcDesktop,
			uintptr(unsafe.Pointer(&hwnd)),
			swfoNeedDispatch,
			uintptr(unsafe.Pointer(&deskDisp)),
		)
		if int32(hr) < 0 || deskDisp == nil {
			errCh <- fmt.Errorf("FindWindowSW(SWC_DESKTOP) failed: 0x%08x", uint32(hr))
			return
		}
		defer syscall.SyscallN(deskDisp.vtbl[slotRelease], uintptr(unsafe.Pointer(deskDisp)))

		var sp *comServiceProvider
		hr, _, _ = syscall.SyscallN(
			deskDisp.vtbl[slotQueryInterface],
			uintptr(unsafe.Pointer(deskDisp)),
			uintptr(unsafe.Pointer(&iidIServiceProvider)),
			uintptr(unsafe.Pointer(&sp)),
		)
		if int32(hr) < 0 || sp == nil {
			errCh <- fmt.Errorf("QueryInterface(IServiceProvider) failed: 0x%08x", uint32(hr))
			return
		}
		defer syscall.SyscallN(sp.vtbl[slotRelease], uintptr(unsafe.Pointer(sp)))

		var sb *comShellBrowser
		// IServiceProvider::QueryService (slot 3)
		hr, _, _ = syscall.SyscallN(
			sp.vtbl[3],
			uintptr(unsafe.Pointer(sp)),
			uintptr(unsafe.Pointer(&sidSTopLevelBrowser)),
			uintptr(unsafe.Pointer(&iidIShellBrowser)),
			uintptr(unsafe.Pointer(&sb)),
		)
		if int32(hr) < 0 || sb == nil {
			errCh <- fmt.Errorf("QueryService(IShellBrowser) failed: 0x%08x", uint32(hr))
			return
		}
		defer syscall.SyscallN(sb.vtbl[slotRelease], uintptr(unsafe.Pointer(sb)))

		var sv *comShellView
		// IShellBrowser::QueryActiveShellView (slot 15)
		hr, _, _ = syscall.SyscallN(
			sb.vtbl[15],
			uintptr(unsafe.Pointer(sb)),
			uintptr(unsafe.Pointer(&sv)),
		)
		if int32(hr) < 0 || sv == nil {
			errCh <- fmt.Errorf("QueryActiveShellView failed: 0x%08x", uint32(hr))
			return
		}
		defer syscall.SyscallN(sv.vtbl[slotRelease], uintptr(unsafe.Pointer(sv)))

		var bgDisp *comUnknown
		// IShellView::GetItemObject (slot 15)
		hr, _, _ = syscall.SyscallN(
			sv.vtbl[15],
			uintptr(unsafe.Pointer(sv)),
			svgioBackground,
			uintptr(unsafe.Pointer(&iidIDispatch)),
			uintptr(unsafe.Pointer(&bgDisp)),
		)
		if int32(hr) < 0 || bgDisp == nil {
			errCh <- fmt.Errorf("GetItemObject(SVGIO_BACKGROUND) failed: 0x%08x", uint32(hr))
			return
		}
		defer syscall.SyscallN(bgDisp.vtbl[slotRelease], uintptr(unsafe.Pointer(bgDisp)))

		var sfvd *comShellFolderViewDual
		hr, _, _ = syscall.SyscallN(
			bgDisp.vtbl[slotQueryInterface],
			uintptr(unsafe.Pointer(bgDisp)),
			uintptr(unsafe.Pointer(&iidIShellFolderViewDual)),
			uintptr(unsafe.Pointer(&sfvd)),
		)
		if int32(hr) < 0 || sfvd == nil {
			errCh <- fmt.Errorf("QueryInterface(IShellFolderViewDual) failed: 0x%08x", uint32(hr))
			return
		}
		defer syscall.SyscallN(sfvd.vtbl[slotRelease], uintptr(unsafe.Pointer(sfvd)))

		var appDisp *comDispatch
		// IShellFolderViewDual::get_Application (slot 7)
		hr, _, _ = syscall.SyscallN(
			sfvd.vtbl[7],
			uintptr(unsafe.Pointer(sfvd)),
			uintptr(unsafe.Pointer(&appDisp)),
		)
		if int32(hr) < 0 || appDisp == nil {
			errCh <- fmt.Errorf("get_Application failed: 0x%08x", uint32(hr))
			return
		}
		defer syscall.SyscallN(appDisp.vtbl[slotRelease], uintptr(unsafe.Pointer(appDisp)))

		namePtr, err := windows.UTF16PtrFromString("ShellExecute")
		if err != nil {
			errCh <- err
			return
		}
		var dispID int32
		// IDispatch::GetIDsOfNames (slot 5)
		hr, _, _ = syscall.SyscallN(
			appDisp.vtbl[5],
			uintptr(unsafe.Pointer(appDisp)),
			uintptr(unsafe.Pointer(&iidNull)),
			uintptr(unsafe.Pointer(&namePtr)),
			1,
			localeUserDefault,
			uintptr(unsafe.Pointer(&dispID)),
		)
		runtime.KeepAlive(namePtr)
		if int32(hr) < 0 {
			errCh <- fmt.Errorf("GetIDsOfNames(ShellExecute) failed: 0x%08x", uint32(hr))
			return
		}

		bstrFile, err := allocBSTR(exePath)
		if err != nil {
			errCh <- err
			return
		}
		defer procSysFreeString.Call(bstrFile)

		bstrArgs, err := allocBSTR(args)
		if err != nil {
			errCh <- err
			return
		}
		defer procSysFreeString.Call(bstrArgs)

		bstrDir, err := allocBSTR(workDir)
		if err != nil {
			errCh <- err
			return
		}
		defer procSysFreeString.Call(bstrDir)

		bstrOp, err := allocBSTR("open")
		if err != nil {
			errCh <- err
			return
		}
		defer procSysFreeString.Call(bstrOp)

		// IDispatch::Invoke expects rgvarg in REVERSE parameter order:
		// ShellExecute(File, vArgs, vDir, vOperation, vShow)
		vArgs := [5]comVariant{
			{vt: vtI4, val: swShowNormal},
			{vt: vtBstr, val: bstrOp},
			{vt: vtBstr, val: bstrDir},
			{vt: vtBstr, val: bstrArgs},
			{vt: vtBstr, val: bstrFile},
		}
		dp := dispParams{
			rgvarg: &vArgs[0],
			cArgs:  uint32(len(vArgs)),
		}
		// IDispatch::Invoke (slot 6)
		hr, _, _ = syscall.SyscallN(
			appDisp.vtbl[6],
			uintptr(unsafe.Pointer(appDisp)),
			uintptr(dispID),
			uintptr(unsafe.Pointer(&iidNull)),
			localeUserDefault,
			dispatchMethod,
			uintptr(unsafe.Pointer(&dp)),
			0,
			0,
			0,
		)
		runtime.KeepAlive(vArgs)
		if int32(hr) < 0 {
			errCh <- fmt.Errorf("Invoke(ShellExecute) failed: 0x%08x", uint32(hr))
			return
		}
		errCh <- nil
	}()
	return <-errCh
}

// EnsureStandardUserForDesktop detects an elevated desktop process when Explorer is
// running non-elevated and relaunches via Explorer so WebView2 file pickers work reliably.
// It returns true when a de-elevated child was launched and the caller should exit.
func EnsureStandardUserForDesktop(noDeElevateFlag bool, origArgs []string) bool {
	if noDeElevateFlag || isNoDeElevateEnv(os.Getenv(noDeElevateEnvName)) {
		return false
	}
	selfElev, err := querySelfElevationType()
	if err != nil {
		return false
	}
	hasShell, shellElev, err := queryShellExplorerElevation()
	if err != nil {
		return false
	}
	if !shouldDeElevate(deElevateContext{
		FlagDisabled:   noDeElevateFlag,
		EnvDisabled:    isNoDeElevateEnv(os.Getenv(noDeElevateEnvName)),
		SelfElevation:  selfElev,
		HasShellWindow: hasShell,
		ShellElevation: shellElev,
	}) {
		return false
	}
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return false
	}
	workDir, err := os.Getwd()
	if err != nil || workDir == "" {
		workDir = filepath.Dir(exePath)
	}
	if err := shellExecuteViaExplorer(exePath, buildDeElevateArgs(origArgs), workDir); err != nil {
		return false
	}
	return true
}
