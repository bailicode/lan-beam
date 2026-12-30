//go:build windows

package desktop

import (
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/bailicode/lan-beam/internal/i18n"
	"github.com/bailicode/lan-beam/internal/share"
	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

const (
	trayWindowClass = "LANBeamTrayWindowClass"
	mainWindowClass = "LANBeamMainWindowClass"

	wmDestroy                  = 0x0002
	wmMove                     = 0x0003
	wmSize                     = 0x0005
	wmActivate                 = 0x0006
	wmClose                    = 0x0010
	wmGetMinMax                = 0x0024
	wmCommand                  = 0x0111
	wmTimer                    = 0x0113
	wmNull                     = 0x0000
	wmSetIcon                  = 0x0080
	wmLButtonUp                = 0x0202
	wmLBtnDblClk               = 0x0203
	wmRButtonUp                = 0x0205
	wmExitSizeMove             = 0x0232
	wmApp                      = 0x8000
	wmAppTrayIcon              = wmApp + 1
	wmAppActivate              = wmApp + 2
	wmAppReload                = wmApp + 3
	wmAppQuit                  = wmApp + 4
	wmAppAutoPause             = wmApp + 5
	wmAppRecreateWebView       = wmApp + 6
	wmAppFinishRecreateWebView = wmApp + 7
	wmAppStatusSync            = wmApp + 8

	webViewExitWaitTimeout = 4 * time.Second

	iconSmall = 0
	iconBig   = 1

	wsOverlappedWindow = 0x00CF0000
	wsClipChildren     = 0x02000000
	swShowMaximized    = 3
	swShow             = 5
	swRestore          = 9

	sizeRestored  = 0
	sizeMinimized = 1
	sizeMaximized = 2

	spiGetWorkArea = 0x0030

	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010
	niifInfo   = 0x00000001

	mfString      = 0x00000000
	mfSeparator   = 0x00000800
	mfGrayed      = 0x00000001
	mfChecked     = 0x00000008
	mfDefault     = 0x00001000
	tpmRightBtn   = 0x0002
	tpmBottomAlgn = 0x0020
	tpmReturnCmd  = 0x0100

	menuOpenWindow     = 1001
	menuOpenBrowser    = 1002
	menuPickFolder     = 1003
	menuOpenFolder     = 1004
	menuCopyURL        = 1005
	menuTogglePause    = 1006
	menuAllowFW        = 1007
	menuQuit           = 1008
	menuToggleDirPause = 1009
	menuAbout          = 1010
	menuToggleIdle     = 1011

	smCXScreen = 0
	smCYScreen = 1
	smCXIcon   = 11
	smCXSmIcon = 49

	dwmwaUseImmersiveDarkMode = 20
	dpiAwarenessPerMonitorV2  = ^uintptr(3) // (DPI_AWARENESS_CONTEXT)-4

	timerIDIdleLowMem = 1
	timerIDPostTrim   = 2
)

var (
	procRegisterClassExW       = user32DLL.NewProc("RegisterClassExW")
	procCreateWindowExW        = user32DLL.NewProc("CreateWindowExW")
	procDefWindowProcW         = user32DLL.NewProc("DefWindowProcW")
	procDestroyWindow          = user32DLL.NewProc("DestroyWindow")
	procShowWindow             = user32DLL.NewProc("ShowWindow")
	procUpdateWindow           = user32DLL.NewProc("UpdateWindow")
	procSetWindowTextW         = user32DLL.NewProc("SetWindowTextW")
	procSetForegroundWindow    = user32DLL.NewProc("SetForegroundWindow")
	procGetForegroundWindow    = user32DLL.NewProc("GetForegroundWindow")
	procSetTimer               = user32DLL.NewProc("SetTimer")
	procKillTimer              = user32DLL.NewProc("KillTimer")
	procIsIconic               = user32DLL.NewProc("IsIconic")
	procIsZoomed               = user32DLL.NewProc("IsZoomed")
	procGetWindowRect          = user32DLL.NewProc("GetWindowRect")
	procGetWindowPlacement     = user32DLL.NewProc("GetWindowPlacement")
	procSystemParametersInfoW  = user32DLL.NewProc("SystemParametersInfoW")
	procGetDpiForSystem        = user32DLL.NewProc("GetDpiForSystem")
	procGetDpiForWindow        = user32DLL.NewProc("GetDpiForWindow")
	procGetMessageW            = user32DLL.NewProc("GetMessageW")
	procTranslateMessage       = user32DLL.NewProc("TranslateMessage")
	procDispatchMessageW       = user32DLL.NewProc("DispatchMessageW")
	procPostQuitMessage        = user32DLL.NewProc("PostQuitMessage")
	procPostMessageW           = user32DLL.NewProc("PostMessageW")
	procSendMessageW           = user32DLL.NewProc("SendMessageW")
	procGetSystemMetrics       = user32DLL.NewProc("GetSystemMetrics")
	procGetCursorPos           = user32DLL.NewProc("GetCursorPos")
	procLoadCursorW            = user32DLL.NewProc("LoadCursorW")
	procCreateIconFromResEx    = user32DLL.NewProc("CreateIconFromResourceEx")
	procDestroyIcon            = user32DLL.NewProc("DestroyIcon")
	procCreatePopupMenu        = user32DLL.NewProc("CreatePopupMenu")
	procAppendMenuW            = user32DLL.NewProc("AppendMenuW")
	procSetMenuDefaultItem     = user32DLL.NewProc("SetMenuDefaultItem")
	procTrackPopupMenu         = user32DLL.NewProc("TrackPopupMenu")
	procDestroyMenu            = user32DLL.NewProc("DestroyMenu")
	procRegisterWindowMessageW = user32DLL.NewProc("RegisterWindowMessageW")
	procSetProcessDpiAwareness = user32DLL.NewProc("SetProcessDpiAwarenessContext")
	procGetModuleHandleW       = kernel32DLL.NewProc("GetModuleHandleW")
	procShellNotifyIconW       = shell32DLL.NewProc("Shell_NotifyIconW")
	procDwmSetWindowAttribute  = dwmapiDLL.NewProc("DwmSetWindowAttribute")
	procRegGetValueW           = windows.NewLazySystemDLL("advapi32.dll").NewProc("RegGetValueW")
	idcArrow                   = uintptr(32512)
	taskbarCreatedMsg          uint32
	desktopInstance            *winDesktopApp
)

type wndClassExW struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

type point struct {
	x, y int32
}

type winRect struct {
	left, top, right, bottom int32
}

type windowPlacement struct {
	length           uint32
	flags            uint32
	showCmd          uint32
	ptMinPosition    point
	ptMaxPosition    point
	rcNormalPosition winRect
}

type msgStruct struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

type minMaxInfo struct {
	ptReserved     point
	ptMaxSize      point
	ptMaxPosition  point
	ptMinTrackSize point
	ptMaxTrackSize point
}

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         windows.GUID
	hBalloonIcon     uintptr
}

type winDesktopApp struct {
	mgr               *share.Manager
	appTitle          string
	fallbackTitle     string
	lang              string
	webviewDataDir    string
	hInstance         uintptr
	trayHwnd          uintptr
	mainHwnd          uintptr
	iconBig           uintptr
	iconSmall         uintptr
	chromium          *edge.Chromium
	webviewReady      bool
	shownTrayHint     bool
	lastPort          int
	quitting          bool
	ctxCancel         context.CancelFunc
	winState          WindowState
	lastSavedWin      WindowState
	onWinStateChanged func(WindowState)
	windowReady       bool
	wvBrowserPID      uint32
	windowMinimized   bool
	lowMemActive      bool
	tlsStateMu        sync.Mutex
	lastHTTPS         bool
	lastSPKIKey       string
	prevBrowserPID    uint32
	recreateGen       uint64
	restartRequested  bool
	restartArgs       []string
	beforeRestart     func()
	fatalRestartOnce  sync.Once
}

func getSystemIconSize(metric uintptr, fallback int) int {
	if sz, _, _ := procGetSystemMetrics.Call(metric); int32(sz) > 0 {
		return int(int32(sz))
	}
	return fallback
}

func (a *winDesktopApp) init() {
	procSetProcessDpiAwareness.Call(dpiAwarenessPerMonitorV2)
	hInst, _, _ := procGetModuleHandleW.Call(0)
	a.hInstance = hInst
	a.iconBig = loadIconFromICO(IconICO, getSystemIconSize(smCXIcon, 32))
	a.iconSmall = loadIconFromICO(IconICO, getSystemIconSize(smCXSmIcon, 16))
	if tcPtr, err := windows.UTF16PtrFromString("TaskbarCreated"); err == nil {
		msg, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(tcPtr)))
		taskbarCreatedMsg = uint32(msg)
	}
}

func loadIconFromICO(ico []byte, desiredSize int) uintptr {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:4]) != 1 {
		return 0
	}
	count := int(binary.LittleEndian.Uint16(ico[4:6]))
	if count <= 0 || len(ico) < 6+16*count {
		return 0
	}
	bestIdx := 0
	bestDiff := 1 << 30
	for i := 0; i < count; i++ {
		off := 6 + 16*i
		w := int(ico[off])
		if w == 0 {
			w = 256
		}
		diff := w - desiredSize
		if diff < 0 {
			diff = -diff
		}
		if diff < bestDiff {
			bestDiff = diff
			bestIdx = i
		}
	}
	entry := 6 + 16*bestIdx
	dataSize := binary.LittleEndian.Uint32(ico[entry+8 : entry+12])
	dataOffset := binary.LittleEndian.Uint32(ico[entry+12 : entry+16])
	if int(dataOffset)+int(dataSize) > len(ico) || dataSize == 0 {
		return 0
	}
	slice := ico[dataOffset : dataOffset+dataSize]
	hIcon, _, _ := procCreateIconFromResEx.Call(
		uintptr(unsafe.Pointer(&slice[0])),
		uintptr(len(slice)),
		1, // icon (not cursor)
		0x00030000,
		uintptr(desiredSize),
		uintptr(desiredSize),
		0,
	)
	return hIcon
}

func copyUTF16(dst []uint16, s string) {
	u, err := windows.UTF16FromString(s)
	if err != nil {
		return
	}
	n := len(dst) - 1
	if len(u)-1 < n {
		n = len(u) - 1
	}
	for i := 0; i < n; i++ {
		dst[i] = u[i]
	}
	dst[n] = 0
}

func (a *winDesktopApp) currentLang() string {
	if a.mgr != nil {
		return i18n.Resolve(a.mgr.Status().Language)
	}
	return i18n.Resolve(a.lang)
}

func (a *winDesktopApp) syncStatusFromManager() {
	if a.mgr == nil {
		return
	}
	st := a.mgr.Status()
	newLang := i18n.Resolve(st.Language)
	newTitle := resolveDesktopTitle(st, a.fallbackTitle)
	changed := newLang != a.lang || newTitle != a.appTitle
	a.lang = newLang
	a.appTitle = newTitle
	setCurrentDesktopLanguage(newLang)
	if changed && a.mainHwnd != 0 {
		if titlePtr, err := windows.UTF16PtrFromString(newTitle); err == nil {
			procSetWindowTextW.Call(a.mainHwnd, uintptr(unsafe.Pointer(titlePtr)))
		}
	}
	a.updateTrayTooltip()
}

func (a *winDesktopApp) addTrayIcon() {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = a.trayHwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmAppTrayIcon
	nid.hIcon = a.iconSmall
	if nid.hIcon == 0 {
		nid.hIcon = a.iconBig
	}
	tip := formatTrayTooltip(a.currentLang(), a.appTitle, a.mgr.PrimaryURL(), a.mgr.IsPaused(), a.mgr.IsDirPaused())
	copyUTF16(nid.szTip[:], tip)
	procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
}

func (a *winDesktopApp) updateTrayTooltip() {
	if a.trayHwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = a.trayHwnd
	nid.uID = 1
	nid.uFlags = nifTip
	tip := formatTrayTooltip(a.currentLang(), a.appTitle, a.mgr.PrimaryURL(), a.mgr.IsPaused(), a.mgr.IsDirPaused())
	copyUTF16(nid.szTip[:], tip)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (a *winDesktopApp) showBalloon(title, text string) {
	if a.trayHwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = a.trayHwnd
	nid.uID = 1
	nid.uFlags = nifInfo
	nid.dwInfoFlags = niifInfo
	copyUTF16(nid.szInfoTitle[:], title)
	copyUTF16(nid.szInfo[:], text)
	procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
}

func (a *winDesktopApp) removeTrayIcon() {
	if a.trayHwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = a.trayHwnd
	nid.uID = 1
	procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
}

func isSystemDarkMode() bool {
	subKey, err := windows.UTF16PtrFromString(`SOFTWARE\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	if err != nil {
		return false
	}
	valName, err := windows.UTF16PtrFromString("AppsUseLightTheme")
	if err != nil {
		return false
	}
	var data uint32
	dataSize := uint32(unsafe.Sizeof(data))
	const hkeyCurrentUser = 0x80000001
	const rrfRTRegDWord = 0x00000010
	r, _, _ := procRegGetValueW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subKey)),
		uintptr(unsafe.Pointer(valName)),
		rrfRTRegDWord,
		0,
		uintptr(unsafe.Pointer(&data)),
		uintptr(unsafe.Pointer(&dataSize)),
	)
	return r == 0 && data == 0
}

func applyTitleBarTheme(hwnd uintptr) {
	if !isSystemDarkMode() {
		return
	}
	var dark uint32 = 1
	procDwmSetWindowAttribute.Call(hwnd, dwmwaUseImmersiveDarkMode, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
}

func getSystemDPI() uint32 {
	if procGetDpiForSystem.Find() == nil {
		if dpi, _, _ := procGetDpiForSystem.Call(); dpi > 0 {
			return uint32(dpi)
		}
	}
	return 96
}

func getWindowDPI(hwnd uintptr) uint32 {
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi > 0 {
			return uint32(dpi)
		}
	}
	return getSystemDPI()
}

func getWorkArea() Rect {
	var rc winRect
	if r, _, _ := procSystemParametersInfoW.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&rc)), 0); r != 0 {
		if rc.right > rc.left && rc.bottom > rc.top {
			return Rect{Left: rc.left, Top: rc.top, Right: rc.right, Bottom: rc.bottom}
		}
	}
	sw, _, _ := procGetSystemMetrics.Call(smCXScreen)
	sh, _, _ := procGetSystemMetrics.Call(smCYScreen)
	return Rect{Left: 0, Top: 0, Right: int32(sw), Bottom: int32(sh)}
}

func (a *winDesktopApp) captureAndSaveWindowState() {
	if a.mainHwnd == 0 || !a.windowReady {
		return
	}
	dpi := getWindowDPI(a.mainHwnd)
	zoomed, _, _ := procIsZoomed.Call(a.mainHwnd)
	iconic, _, _ := procIsIconic.Call(a.mainHwnd)

	next := a.winState
	if zoomed == 0 && iconic == 0 {
		var rc winRect
		if r, _, _ := procGetWindowRect.Call(a.mainHwnd, uintptr(unsafe.Pointer(&rc))); r != 0 {
			w := PixelsToDIP(int(rc.right-rc.left), dpi)
			h := PixelsToDIP(int(rc.bottom-rc.top), dpi)
			if w > 0 && h > 0 {
				next.Width = w
				next.Height = h
				next.Maximized = false
			}
		}
	} else if zoomed != 0 {
		next.Maximized = true
		if next.Width <= 0 || next.Height <= 0 {
			var wp windowPlacement
			wp.length = uint32(unsafe.Sizeof(wp))
			if r, _, _ := procGetWindowPlacement.Call(a.mainHwnd, uintptr(unsafe.Pointer(&wp))); r != 0 {
				w := PixelsToDIP(int(wp.rcNormalPosition.right-wp.rcNormalPosition.left), dpi)
				h := PixelsToDIP(int(wp.rcNormalPosition.bottom-wp.rcNormalPosition.top), dpi)
				if w > 0 && h > 0 {
					next.Width = w
					next.Height = h
				}
			}
		}
	} else if next.Width <= 0 || next.Height <= 0 {
		// Never overwrite saved dimensions with minimized coordinates (-32000, -32000).
		var wp windowPlacement
		wp.length = uint32(unsafe.Sizeof(wp))
		if r, _, _ := procGetWindowPlacement.Call(a.mainHwnd, uintptr(unsafe.Pointer(&wp))); r != 0 {
			w := PixelsToDIP(int(wp.rcNormalPosition.right-wp.rcNormalPosition.left), dpi)
			h := PixelsToDIP(int(wp.rcNormalPosition.bottom-wp.rcNormalPosition.top), dpi)
			if w > 0 && h > 0 {
				next.Width = w
				next.Height = h
			}
		}
	}

	next = NormalizeWindowState(next)
	a.winState = next
	if next != a.lastSavedWin {
		a.lastSavedWin = next
		if a.onWinStateChanged != nil {
			a.onWinStateChanged(next)
		}
	}
}

func (a *winDesktopApp) showMainWindow() {
	a.showMainWindowURL(a.mgr.HostLocalURL())
}

func (a *winDesktopApp) openAboutWindow() {
	if a.mainHwnd != 0 {
		a.showMainWindow()
		a.mgr.TriggerHostUIAction("about")
		return
	}
	base := a.mgr.HostLocalURL()
	if strings.Contains(base, "?") {
		base += "&open=about"
	} else {
		base += "#about"
	}
	a.showMainWindowURL(base)
}

func (a *winDesktopApp) webViewDataPath() string {
	if customDir := strings.TrimSpace(os.Getenv("LANBEAM_WEBVIEW_DATA_DIR")); customDir != "" {
		return customDir
	}
	if appDir := strings.TrimSpace(a.webviewDataDir); appDir != "" {
		return appDir
	}
	cacheBase, err := os.UserCacheDir()
	if err != nil || cacheBase == "" {
		cacheBase = os.TempDir()
	}
	return filepath.Join(cacheBase, "LanBeam", "WebView2")
}

func (a *winDesktopApp) recordTLSState(https bool, spkiKey string) {
	a.tlsStateMu.Lock()
	a.lastHTTPS = https
	a.lastSPKIKey = spkiKey
	a.tlsStateMu.Unlock()
}

func (a *winDesktopApp) matchesTLSState(https bool, spkiKey string) bool {
	a.tlsStateMu.Lock()
	defer a.tlsStateMu.Unlock()
	return a.lastHTTPS == https && a.lastSPKIKey == spkiKey
}

func (a *winDesktopApp) requestRestart() {
	a.restartRequested = true
	a.quit()
}

func (a *winDesktopApp) handleFatalWebViewError(cbErr error) {
	log.Printf("[desktop] webview2 error: %v", cbErr)
	if a.quitting || a.beforeRestart == nil {
		return
	}
	// go-webview2 invokes os.Exit(1) immediately after returning from globalErrorCallback.
	// Release port/mutex and spawn a clean relaunch first so the app never silently disappears.
	a.fatalRestartOnce.Do(func() {
		a.quitting = true
		a.removeTrayIcon()
		a.beforeRestart()
		if err := RelaunchSelf(a.restartArgs, true); err != nil {
			log.Printf("[desktop] auto-restart failed: %v", err)
		}
		os.Exit(1)
	})
}

func (a *winDesktopApp) embedWebViewIntoMainWindow(hwnd uintptr, targetURL string) bool {
	cr := edge.NewChromium()
	cr.DataPath = a.webViewDataPath()
	spkiHashes := a.mgr.ActiveTLSSPKIHashes()
	a.recordTLSState(a.mgr.IsHTTPS(), strings.Join(spkiHashes, ","))
	cr.AdditionalBrowserArgs = webView2BrowserArgsWithSPKI(spkiHashes)
	cr.SetErrorCallback(a.handleFatalWebViewError)
	cr.NavigationCompletedCallback = func(_ *edge.ICoreWebView2, _ *edge.ICoreWebView2NavigationCompletedEventArgs) {
		if a.mainHwnd == hwnd {
			procSetTimer.Call(hwnd, timerIDPostTrim, 2500, 0)
		}
	}
	a.chromium = cr

	if !cr.Embed(hwnd) {
		a.destroyMainWindow(false)
		_ = share.OpenBrowser(a.mgr.HostLocalURL())
		return false
	}

	if a.quitting || a.mainHwnd != hwnd {
		a.destroyChromiumOnly(cr)
		return false
	}

	a.webviewReady = true
	a.mgr.SetInTray(false)
	a.wvBrowserPID = getWebViewBrowserPID(cr)
	_ = cr.AllowExternalDrag(true)
	configureWebViewLowMemSettings(cr)
	cr.Resize()
	_ = cr.Show()
	cr.Navigate(targetURL)
	return true
}

func (a *winDesktopApp) showMainWindowURL(targetURL string) {
	a.syncStatusFromManager()
	if a.mainHwnd != 0 {
		a.mgr.SetInTray(false)
		if ic, _, _ := procIsIconic.Call(a.mainHwnd); ic != 0 {
			procShowWindow.Call(a.mainHwnd, swRestore)
		} else {
			procShowWindow.Call(a.mainHwnd, swShow)
		}
		procSetForegroundWindow.Call(a.mainHwnd)
		return
	}

	ver, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || ver == "" {
		a.mgr.SetInTray(true)
		_ = share.OpenBrowser(a.mgr.HostLocalURL())
		title, body := balloonWebView2Fallback(a.currentLang())
		a.showBalloon(title, body)
		return
	}

	// If a previous WebView2 browser process is still exiting (e.g. close then immediate reopen
	// with changed SPKI args), wait before creating a new environment on the same DataPath.
	if a.prevBrowserPID != 0 {
		if !waitProcessExit(a.prevBrowserPID, webViewExitWaitTimeout) {
			log.Printf("[desktop] previous WebView2 browser process %d did not exit within %v; requesting graceful self-restart", a.prevBrowserPID, webViewExitWaitTimeout)
			a.requestRestart()
			return
		}
		a.prevBrowserPID = 0
	}

	dpi := getSystemDPI()
	workArea := getWorkArea()
	posX, posY, winW, winH, maximized := ResolveWindowRect(a.winState, workArea, dpi)
	a.windowReady = false

	clsPtr, _ := windows.UTF16PtrFromString(mainWindowClass)
	titlePtr, _ := windows.UTF16PtrFromString(a.appTitle)
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsOverlappedWindow|wsClipChildren,
		uintptr(posX),
		uintptr(posY),
		uintptr(winW),
		uintptr(winH),
		0,
		0,
		a.hInstance,
		0,
	)
	if hwnd == 0 {
		a.mgr.SetInTray(true)
		_ = share.OpenBrowser(a.mgr.HostLocalURL())
		return
	}

	a.mainHwnd = hwnd
	a.webviewReady = false
	if a.iconBig != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, iconBig, a.iconBig)
	}
	if a.iconSmall != 0 {
		procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, a.iconSmall)
	}
	applyTitleBarTheme(hwnd)
	if maximized {
		procShowWindow.Call(hwnd, swShowMaximized)
	} else {
		procShowWindow.Call(hwnd, swShow)
	}
	procUpdateWindow.Call(hwnd)
	a.windowReady = true

	if a.embedWebViewIntoMainWindow(hwnd, targetURL) {
		procSetForegroundWindow.Call(hwnd)
	}
}

func (a *winDesktopApp) destroyChromiumOnly(cr *edge.Chromium) {
	if cr == nil {
		return
	}
	cr.ShuttingDown()
	if ctrl := cr.GetController(); ctrl != nil {
		// ICoreWebView2Controller::Close is vtable slot 24 (IUnknown[0..2] + 21 methods).
		// Calling it via vtable avoids importing pkg/webview2 (whose init() panics on Go 1.24 amd64).
		ctrlObj := (*struct{ vtbl *[26]uintptr })(unsafe.Pointer(ctrl))
		if ctrlObj.vtbl != nil && ctrlObj.vtbl[24] != 0 {
			_, _, _ = syscall.SyscallN(ctrlObj.vtbl[24], uintptr(unsafe.Pointer(ctrl)))
		}
		ctrl.Release()
	}
	if env := cr.Environment(); env != nil {
		comObj := (*struct{ vtbl *[3]uintptr })(unsafe.Pointer(env))
		if comObj.vtbl != nil && comObj.vtbl[2] != 0 {
			_, _, _ = syscall.SyscallN(comObj.vtbl[2], uintptr(unsafe.Pointer(env)))
		}
	}
}

func (a *winDesktopApp) beginRecreateWebViewInPlace() {
	hwnd := a.mainHwnd
	if hwnd == 0 || a.quitting {
		return
	}
	wantHTTPS := a.mgr.IsHTTPS()
	wantSPKI := strings.Join(a.mgr.ActiveTLSSPKIHashes(), ",")
	if a.webviewReady && a.chromium != nil && a.matchesTLSState(wantHTTPS, wantSPKI) {
		return
	}

	a.recreateGen++
	gen := a.recreateGen

	oldPID := a.wvBrowserPID
	if oldPID == 0 {
		oldPID = a.prevBrowserPID
	}
	if oldCr := a.chromium; oldCr != nil {
		a.webviewReady = false
		a.wvBrowserPID = 0
		a.lowMemActive = false
		a.chromium = nil
		a.destroyChromiumOnly(oldCr)
	}
	if oldPID != 0 {
		a.prevBrowserPID = oldPID
	}

	go func(pid uint32, myGen uint64) {
		exited := waitProcessExit(pid, webViewExitWaitTimeout)
		var okFlag uintptr
		if exited {
			okFlag = 1
		}
		if a.trayHwnd != 0 && !a.quitting {
			procPostMessageW.Call(a.trayHwnd, wmAppFinishRecreateWebView, uintptr(myGen), okFlag)
		}
	}(oldPID, gen)
}

func (a *winDesktopApp) finishRecreateWebViewInPlace(gen uint64, exited bool) {
	if a.quitting || a.mainHwnd == 0 || gen != a.recreateGen {
		return
	}
	if !exited {
		log.Printf("[desktop] previous WebView2 browser process did not exit within %v; requesting graceful self-restart", webViewExitWaitTimeout)
		a.requestRestart()
		return
	}
	a.prevBrowserPID = 0
	a.embedWebViewIntoMainWindow(a.mainHwnd, a.mgr.HostLocalURL())
}

func (a *winDesktopApp) destroyMainWindow(showHint bool) {
	a.recreateGen++
	cr := a.chromium
	hwnd := a.mainHwnd
	oldPID := a.wvBrowserPID
	a.windowReady = false
	a.webviewReady = false
	a.wvBrowserPID = 0
	a.windowMinimized = false
	a.lowMemActive = false
	a.chromium = nil
	a.mainHwnd = 0

	if oldPID != 0 {
		a.prevBrowserPID = oldPID
	}
	if cr != nil {
		a.destroyChromiumOnly(cr)
	}
	if hwnd != 0 {
		procDestroyWindow.Call(hwnd)
	}
	if !a.quitting {
		a.mgr.SetInTray(true)
	}
	TrimOwnMemory()

	if showHint && !a.shownTrayHint && !a.quitting {
		a.shownTrayHint = true
		title, body := balloonTrayMinimized(a.currentLang())
		a.showBalloon(title, body)
	}
}

func (a *winDesktopApp) showTrayMenu() {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	addItem := func(id uint32, label string, flags uintptr) {
		if flags&mfSeparator != 0 {
			procAppendMenuW.Call(menu, mfSeparator, 0, 0)
			return
		}
		p, _ := windows.UTF16PtrFromString(label)
		procAppendMenuW.Call(menu, flags|mfString, uintptr(id), uintptr(unsafe.Pointer(p)))
	}

	st := a.mgr.Status()
	lang := i18n.Resolve(st.Language)
	idleMins := st.TrayIdleMinutes
	if idleMins <= 0 {
		idleMins = share.DefaultTrayIdlePauseMinutes
	}
	labels := buildTrayMenuLabels(lang, st.Paused, st.DirPaused, idleMins)

	addItem(menuOpenWindow, labels.OpenWindow, mfDefault)
	procSetMenuDefaultItem.Call(menu, menuOpenWindow, 0)
	addItem(menuOpenBrowser, labels.OpenBrowser, 0)
	addItem(0, "", mfSeparator)
	addItem(menuPickFolder, labels.PickFolder, 0)
	if !st.NoDirShare {
		addItem(menuOpenFolder, labels.OpenFolder, 0)
	}
	addItem(menuCopyURL, labels.CopyURL, 0)
	if !st.NoDirShare {
		addItem(menuToggleDirPause, labels.ToggleDirPause, 0)
	}
	addItem(menuTogglePause, labels.TogglePause, 0)
	idleFlags := uintptr(0)
	if st.TrayIdleAutoPause {
		idleFlags = mfChecked
	}
	addItem(menuToggleIdle, labels.ToggleIdle, idleFlags)
	if st.Firewall.Blocked {
		addItem(menuAllowFW, labels.AllowFirewall, 0)
	}
	addItem(0, "", mfSeparator)
	addItem(menuAbout, labels.About, 0)
	addItem(menuQuit, labels.Quit, 0)

	var pt point
	procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	procSetForegroundWindow.Call(a.trayHwnd)
	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmRightBtn|tpmBottomAlgn|tpmReturnCmd,
		uintptr(pt.x),
		uintptr(pt.y),
		0,
		a.trayHwnd,
		0,
	)
	procPostMessageW.Call(a.trayHwnd, wmNull, 0, 0)

	switch cmd {
	case menuOpenWindow:
		a.showMainWindow()
	case menuOpenBrowser:
		_ = share.OpenBrowser(a.mgr.HostLocalURL())
	case menuPickFolder:
		go func(cur, dialogTitle string) {
			picked, err := PickFolderWithTitle(cur, dialogTitle)
			if err != nil || picked == "" {
				return
			}
			off, unset := false, false
			_, _, _ = a.mgr.UpdateConfig(share.HostConfigPatch{RootDir: &picked, NoDirShare: &off, DirPaused: &unset})
			if a.trayHwnd != 0 {
				procPostMessageW.Call(a.trayHwnd, wmAppReload, 0, 0)
			}
		}(st.RootDir, folderPickerTitle(lang))
	case menuOpenFolder:
		_ = OpenFolder(st.RootDir)
	case menuCopyURL:
		primaryURL := a.mgr.PrimaryURL()
		if err := SetClipboardText(primaryURL); err == nil {
			title, body := balloonURLCopied(lang, primaryURL)
			a.showBalloon(title, body)
		}
	case menuToggleDirPause:
		a.mgr.SetDirPaused(!st.DirPaused)
		a.updateTrayTooltip()
	case menuTogglePause:
		a.mgr.SetPaused(!st.Paused)
		a.updateTrayTooltip()
	case menuToggleIdle:
		nextEnabled := !st.TrayIdleAutoPause
		if updated, err := a.mgr.SetTrayIdleAutoPause(nextEnabled, 0); err == nil {
			if nextEnabled {
				title, body := balloonIdleEnabled(lang, updated.TrayIdleMinutes)
				a.showBalloon(title, body)
			} else {
				title, body := balloonIdleDisabled(lang)
				a.showBalloon(title, body)
			}
		}
	case menuAllowFW:
		go func() {
			if _, err := a.mgr.AllowFirewall(); err == nil {
				title, body := balloonFirewallOK(a.currentLang())
				a.showBalloon(title, body)
			} else {
				title, body := balloonFirewallFail(a.currentLang(), err.Error())
				a.showBalloon(title, body)
			}
		}()
	case menuAbout:
		a.openAboutWindow()
	case menuQuit:
		a.quit()
	}
}

func (a *winDesktopApp) quit() {
	if a.quitting {
		return
	}
	a.quitting = true
	a.captureAndSaveWindowState()
	a.destroyMainWindow(false)
	a.removeTrayIcon()
	if a.ctxCancel != nil {
		a.ctxCancel()
	}
	if a.trayHwnd != 0 {
		procDestroyWindow.Call(a.trayHwnd)
		a.trayHwnd = 0
	}
	procPostQuitMessage.Call(0)
}

func trayWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	a := desktopInstance
	if a != nil {
		if taskbarCreatedMsg != 0 && uint32(msg) == taskbarCreatedMsg {
			a.addTrayIcon()
			return 0
		}
		switch msg {
		case wmAppTrayIcon:
			switch lParam {
			case wmLButtonUp, wmLBtnDblClk:
				a.showMainWindow()
				return 0
			case wmRButtonUp:
				a.showTrayMenu()
				return 0
			}
		case wmAppActivate:
			a.showMainWindow()
			return 0
		case wmAppReload:
			a.syncStatusFromManager()
			if a.webviewReady && a.chromium != nil {
				a.chromium.Navigate(a.mgr.HostLocalURL())
			}
			return 0
		case wmAppQuit:
			a.quit()
			return 0
		case wmAppAutoPause:
			a.syncStatusFromManager()
			mins := int(wParam)
			if mins <= 0 {
				mins = share.DefaultTrayIdlePauseMinutes
			}
			title, body := balloonAutoPaused(a.currentLang(), mins)
			a.showBalloon(title, body)
			return 0
		case wmAppStatusSync:
			a.syncStatusFromManager()
			return 0
		case wmAppRecreateWebView:
			a.updateTrayTooltip()
			if a.mainHwnd != 0 && !a.quitting {
				a.beginRecreateWebViewInPlace()
			}
			return 0
		case wmAppFinishRecreateWebView:
			a.finishRecreateWebViewInPlace(uint64(wParam), lParam != 0)
			return 0
		case wmDestroy:
			a.removeTrayIcon()
			return 0
		}
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func mainWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	a := desktopInstance
	if a != nil && hwnd == a.mainHwnd {
		switch msg {
		case wmActivate:
			active := (wParam & 0xFFFF) != 0
			minimized := (wParam >> 16) != 0
			if !active || minimized {
				procSetTimer.Call(hwnd, timerIDIdleLowMem, 1500, 0)
			} else {
				procKillTimer.Call(hwnd, timerIDIdleLowMem)
				procKillTimer.Call(hwnd, timerIDPostTrim)
				if a.lowMemActive && a.webviewReady && a.chromium != nil {
					setWebViewMemoryUsageTargetLevel(a.chromium, false)
					a.lowMemActive = false
				}
			}
			return 0
		case wmSize:
			if wParam == sizeMinimized {
				a.windowMinimized = true
				procKillTimer.Call(hwnd, timerIDIdleLowMem)
				if a.webviewReady && a.chromium != nil {
					_ = a.chromium.Hide()
					setWebViewMemoryUsageTargetLevel(a.chromium, true)
					a.lowMemActive = true
					procSetTimer.Call(hwnd, timerIDPostTrim, 600, 0)
				}
				return 0
			}
			if (wParam == sizeRestored || wParam == sizeMaximized) && a.windowMinimized {
				a.windowMinimized = false
				procKillTimer.Call(hwnd, timerIDIdleLowMem)
				procKillTimer.Call(hwnd, timerIDPostTrim)
				if a.webviewReady && a.chromium != nil {
					_ = a.chromium.Show()
					setWebViewMemoryUsageTargetLevel(a.chromium, false)
					a.lowMemActive = false
					a.chromium.Resize()
				}
			} else if a.webviewReady && a.chromium != nil {
				a.chromium.Resize()
			}
			if a.windowReady && ((wParam == sizeMaximized && !a.winState.Maximized) || (wParam == sizeRestored && a.winState.Maximized)) {
				a.captureAndSaveWindowState()
			}
			return 0
		case wmTimer:
			switch wParam {
			case timerIDIdleLowMem:
				procKillTimer.Call(hwnd, timerIDIdleLowMem)
				fg, _, _ := procGetForegroundWindow.Call()
				if a.webviewReady && a.chromium != nil && (fg != hwnd || a.windowMinimized) {
					setWebViewMemoryUsageTargetLevel(a.chromium, true)
					a.lowMemActive = true
					procSetTimer.Call(hwnd, timerIDPostTrim, 800, 0)
				}
			case timerIDPostTrim:
				procKillTimer.Call(hwnd, timerIDPostTrim)
				pid := a.wvBrowserPID
				go func() {
					runtime.GC()
					debug.FreeOSMemory()
					trimWebViewProcessTree(pid)
				}()
			}
			return 0
		case wmMove:
			if a.webviewReady && a.chromium != nil {
				_ = a.chromium.NotifyParentWindowPositionChanged()
			}
			return 0
		case wmExitSizeMove:
			a.captureAndSaveWindowState()
			return 0
		case wmGetMinMax:
			// Copy ptMinTrackSize into the OS-owned MINMAXINFO struct without converting uintptr to unsafe.Pointer.
			dpi := getWindowDPI(hwnd)
			minTrack := point{x: int32(ScaleDIP(MinWindowWidthDIP, dpi)), y: int32(ScaleDIP(MinWindowHeightDIP, dpi))}
			procRtlMoveMemory.Call(lParam+unsafe.Offsetof(minMaxInfo{}.ptMinTrackSize), uintptr(unsafe.Pointer(&minTrack)), unsafe.Sizeof(minTrack))
			return 0
		case wmClose:
			// Persist window geometry before destroying WebView2 controller so memory drops back to ~10-20MB.
			a.captureAndSaveWindowState()
			a.destroyMainWindow(true)
			return 0
		case wmCommand:
			return 0
		}
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func registerWindowClass(className string, hInst, iconBig, iconSmall, wndProc uintptr) error {
	clsPtr, err := windows.UTF16PtrFromString(className)
	if err != nil {
		return err
	}
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	wc := wndClassExW{
		cbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc:   wndProc,
		hInstance:     hInst,
		hIcon:         iconBig,
		hIconSm:       iconSmall,
		hCursor:       cursor,
		lpszClassName: clsPtr,
	}
	r, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	if r == 0 {
		return callErr
	}
	return nil
}

// Run starts the Windows tray + on-demand WebView2 desktop shell. Must be called on the main goroutine.
func Run(ctx context.Context, opts RunOptions) error {
	runtime.LockOSThread()
	if opts.Manager == nil {
		return nil
	}
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	initStatus := opts.Manager.Status()
	initLang := i18n.Resolve(initStatus.Language)
	title := resolveDesktopTitle(initStatus, opts.AppTitle)
	setCurrentDesktopLanguage(initLang)

	initialWin := NormalizeWindowState(opts.InitialWindowState)
	app := &winDesktopApp{
		mgr:               opts.Manager,
		appTitle:          title,
		fallbackTitle:     opts.AppTitle,
		lang:              initLang,
		webviewDataDir:    opts.WebViewDataDir,
		lastPort:          opts.Manager.Port(),
		ctxCancel:         cancel,
		winState:          initialWin,
		lastSavedWin:      initialWin,
		onWinStateChanged: opts.OnWindowStateChanged,
		restartArgs:       append([]string(nil), opts.RestartArgs...),
		beforeRestart:     opts.BeforeRestart,
	}
	desktopInstance = app
	defer func() { desktopInstance = nil }()

	app.init()
	if app.iconBig != 0 {
		defer procDestroyIcon.Call(app.iconBig)
	}
	if app.iconSmall != 0 {
		defer procDestroyIcon.Call(app.iconSmall)
	}

	if err := registerWindowClass(trayWindowClass, app.hInstance, app.iconBig, app.iconSmall, syscall.NewCallback(trayWndProc)); err != nil {
		return fmt.Errorf("register tray window class: %w", err)
	}
	if err := registerWindowClass(mainWindowClass, app.hInstance, app.iconBig, app.iconSmall, syscall.NewCallback(mainWndProc)); err != nil {
		return fmt.Errorf("register main window class: %w", err)
	}

	trayClsPtr, _ := windows.UTF16PtrFromString(trayWindowClass)
	trayTitlePtr, _ := windows.UTF16PtrFromString("LANBeam Tray")
	trayHwnd, _, callErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(trayClsPtr)),
		uintptr(unsafe.Pointer(trayTitlePtr)),
		0,
		0, 0, 0, 0,
		0, 0, app.hInstance, 0,
	)
	if trayHwnd == 0 {
		return fmt.Errorf("create tray window: %w", callErr)
	}
	app.trayHwnd = trayHwnd
	app.addTrayIcon()
	app.mgr.SetAutoPausedHook(func(minutes int) {
		if app.trayHwnd != 0 && !app.quitting {
			procPostMessageW.Call(app.trayHwnd, wmAppAutoPause, uintptr(minutes), 0)
		}
	})
	defer app.mgr.SetAutoPausedHook(nil)
	app.mgr.SetStatusChangedHook(func(st share.HostStatus) {
		setCurrentDesktopLanguage(st.Language)
		if app.trayHwnd == 0 || app.quitting {
			return
		}
		procPostMessageW.Call(app.trayHwnd, wmAppStatusSync, 0, 0)
		if app.mainHwnd == 0 {
			return
		}
		nextSPKI := strings.Join(app.mgr.ActiveTLSSPKIHashes(), ",")
		if !app.matchesTLSState(st.HTTPS, nextSPKI) {
			go func() {
				time.Sleep(120 * time.Millisecond)
				if app.trayHwnd != 0 && !app.quitting && app.mainHwnd != 0 {
					procPostMessageW.Call(app.trayHwnd, wmAppRecreateWebView, 0, 0)
				}
			}()
		}
	})
	defer app.mgr.SetStatusChangedHook(nil)

	// Support external cancellation (e.g., OS signals in tests).
	go func() {
		<-runCtx.Done()
		if app.trayHwnd != 0 && !app.quitting {
			procPostMessageW.Call(app.trayHwnd, wmAppQuit, 0, 0)
		}
	}()

	if opts.StartInTray {
		app.mgr.SetInTray(true)
	} else {
		app.showMainWindow()
	}

	var m msgStruct
	for {
		r, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
	if app.restartRequested {
		return ErrRestartRequested
	}
	return nil
}
