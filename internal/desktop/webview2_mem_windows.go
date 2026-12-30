//go:build windows

package desktop

import (
	"errors"
	"os"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"golang.org/x/sys/windows"
)

const (
	// ICoreWebView2 vtable slot offsets (IUnknown occupies slots 0..2).
	slotQueryInterface            = 0
	slotRelease                   = 2
	slotGetBrowserProcessID       = 37
	slotPutMemoryUsageTargetLevel = 120

	memoryUsageTargetNormal = 0
	memoryUsageTargetLow    = 1
)

var (
	// IID_ICoreWebView2_19: {6921F954-79B0-437F-A997-C85811897C68}
	iidICoreWebView2_19 = windows.GUID{
		Data1: 0x6921F954,
		Data2: 0x79B0,
		Data3: 0x437F,
		Data4: [8]byte{0xA9, 0x97, 0xC8, 0x58, 0x11, 0x89, 0x7C, 0x68},
	}

	procSetProcessWorkingSetSizeEx = kernel32DLL.NewProc("SetProcessWorkingSetSizeEx")
)

type comWebViewBase struct {
	vtbl *[64]uintptr
}

type comWebView19 struct {
	vtbl *[122]uintptr
}

// webView2BrowserArgs returns Chromium flags tuned for minimal memory footprint
// while keeping local HTTP/SSE, drag-and-drop, clipboard, and rendering stable.
func webView2BrowserArgs() []string {
	return webView2BrowserArgsWithSPKI(nil)
}

// webView2BrowserArgsWithSPKI appends --ignore-certificate-errors-spki-list strictly pinned
// to LanBeam's own TLS SPKI SHA-256 Base64 hashes (never disabling TLS checks globally).
func webView2BrowserArgsWithSPKI(spkiHashes []string) []string {
	args := []string{
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-sync",
		"--disable-default-apps",
		"--disable-extensions",
		"--disable-translate",
		"--disable-domain-reliability",
		"--disable-client-side-phishing-detection",
		"--disable-breakpad",
		"--disable-crash-reporter",
		"--no-pings",
		"--disable-speech-api",
		"--disable-print-preview",
		"--disable-gpu",
		"--disable-gpu-compositing",
		"--disable-software-rasterizer",
		"--renderer-process-limit=1",
		"--num-raster-threads=1",
		"--enable-low-end-device-mode",
		"--disk-cache-size=1048576",
		"--media-cache-size=1048576",
		"--disable-gpu-shader-disk-cache",
		"--js-flags=--optimize-for-size",
		"--disable-features=BackForwardCache,PaintHolding,OptimizationHints,MediaRouter,Translate,AutofillServerCommunication,CertificateTransparencyComponentUpdater,InterestFeedContentSuggestions,msEdgeMouseGestureDefaultEnabled,msWebOOUI,msPdfOOUI,SpareRendererForSitePerProcess,IsolateOrigins,site-per-process",
	}
	var clean []string
	seen := make(map[string]bool, len(spkiHashes))
	for _, h := range spkiHashes {
		s := strings.TrimSpace(h)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		clean = append(clean, s)
	}
	if len(clean) > 0 {
		args = append(args, "--ignore-certificate-errors-spki-list="+strings.Join(clean, ","))
	}
	return args
}

func configureWebViewLowMemSettings(cr *edge.Chromium) {
	if cr == nil {
		return
	}
	if settings, err := cr.GetSettings(); err == nil && settings != nil {
		_ = settings.PutAreDefaultContextMenusEnabled(false)
		_ = settings.PutIsStatusBarEnabled(false)
		settings.Release()
	}
	_ = cr.PutIsGeneralAutofillEnabled(false)
	_ = cr.PutIsPasswordAutosaveEnabled(false)
	_ = cr.PutIsSwipeNavigationEnabled(false)
}

func getWebViewBrowserPID(cr *edge.Chromium) uint32 {
	if cr == nil {
		return 0
	}
	ctrl := cr.GetController()
	if ctrl == nil {
		return 0
	}
	wv2, err := ctrl.GetCoreWebView2()
	if err != nil || wv2 == nil {
		return 0
	}
	defer wv2.Release()

	base := (*comWebViewBase)(unsafe.Pointer(wv2))
	if base.vtbl == nil || base.vtbl[slotGetBrowserProcessID] == 0 {
		return 0
	}
	var pid uint32
	hr, _, _ := syscall.SyscallN(
		base.vtbl[slotGetBrowserProcessID],
		uintptr(unsafe.Pointer(base)),
		uintptr(unsafe.Pointer(&pid)),
	)
	if hr != 0 {
		return 0
	}
	return pid
}

func setWebViewMemoryUsageTargetLevel(cr *edge.Chromium, low bool) bool {
	if cr == nil {
		return false
	}
	ctrl := cr.GetController()
	if ctrl == nil {
		return false
	}
	wv2, err := ctrl.GetCoreWebView2()
	if err != nil || wv2 == nil {
		return false
	}
	defer wv2.Release()

	base := (*comWebViewBase)(unsafe.Pointer(wv2))
	if base.vtbl == nil || base.vtbl[slotQueryInterface] == 0 {
		return false
	}
	var wv19 *comWebView19
	hr, _, _ := syscall.SyscallN(
		base.vtbl[slotQueryInterface],
		uintptr(unsafe.Pointer(base)),
		uintptr(unsafe.Pointer(&iidICoreWebView2_19)),
		uintptr(unsafe.Pointer(&wv19)),
	)
	if hr != 0 || wv19 == nil {
		return false
	}
	defer func() {
		if wv19.vtbl != nil && wv19.vtbl[slotRelease] != 0 {
			_, _, _ = syscall.SyscallN(wv19.vtbl[slotRelease], uintptr(unsafe.Pointer(wv19)))
		}
	}()

	if wv19.vtbl == nil || wv19.vtbl[slotPutMemoryUsageTargetLevel] == 0 {
		return false
	}
	target := uintptr(memoryUsageTargetNormal)
	if low {
		target = uintptr(memoryUsageTargetLow)
	}
	hr, _, _ = syscall.SyscallN(
		wv19.vtbl[slotPutMemoryUsageTargetLevel],
		uintptr(unsafe.Pointer(wv19)),
		target,
	)
	return hr == 0
}

func trimProcessWorkingSet(pid uint32) {
	minusOne := ^uintptr(0)
	if pid == 0 || pid == uint32(os.Getpid()) {
		_, _, _ = procSetProcessWorkingSetSizeEx.Call(uintptr(windows.CurrentProcess()), minusOne, minusOne, 0)
		return
	}
	h, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return
	}
	defer windows.CloseHandle(h)
	_, _, _ = procSetProcessWorkingSetSizeEx.Call(uintptr(h), minusOne, minusOne, 0)
}

func collectProcessTreePIDs(rootPID uint32) []uint32 {
	if rootPID == 0 {
		return nil
	}
	snap, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return []uint32{rootPID}
	}
	defer windows.CloseHandle(snap)

	type procNode struct {
		pid  uint32
		name string
	}
	children := make(map[uint32][]procNode)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snap, &entry); err == nil; err = windows.Process32Next(snap, &entry) {
		name := strings.ToLower(windows.UTF16ToString(entry.ExeFile[:]))
		children[entry.ParentProcessID] = append(children[entry.ParentProcessID], procNode{
			pid:  entry.ProcessID,
			name: name,
		})
	}

	out := []uint32{rootPID}
	seen := map[uint32]bool{rootPID: true}
	queue := []uint32{rootPID}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, ch := range children[cur] {
			if seen[ch.pid] {
				continue
			}
			// Strictly scope trimming to our own msedgewebview2.exe subtree.
			if ch.name != "msedgewebview2.exe" {
				continue
			}
			seen[ch.pid] = true
			out = append(out, ch.pid)
			queue = append(queue, ch.pid)
		}
	}
	return out
}

func trimWebViewProcessTree(browserPID uint32) {
	trimProcessWorkingSet(0)
	for _, pid := range collectProcessTreePIDs(browserPID) {
		trimProcessWorkingSet(pid)
	}
}

func isProcessAlive(pid uint32) bool {
	if pid == 0 {
		return false
	}
	h, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, pid)
	if err != nil {
		return errors.Is(err, windows.ERROR_ACCESS_DENIED)
	}
	defer windows.CloseHandle(h)
	var code uint32
	if err := windows.GetExitCodeProcess(h, &code); err != nil {
		return false
	}
	const stillActive = 259
	return code == stillActive
}

// waitProcessExit blocks until pid exits or timeout elapses.
// Returns true when pid is 0 or confirmed exited before timeout.
func waitProcessExit(pid uint32, timeout time.Duration) bool {
	if pid == 0 {
		return true
	}
	h, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return !isProcessAlive(pid)
	}
	defer windows.CloseHandle(h)
	ms := uint32(windows.INFINITE)
	if timeout >= 0 {
		ms = uint32(timeout.Milliseconds())
	}
	ev, waitErr := windows.WaitForSingleObject(h, ms)
	return waitErr == nil && ev == windows.WAIT_OBJECT_0
}

// TrimOwnMemory runs Go GC, releases unused spans to the OS, and trims the process working set.
func TrimOwnMemory() {
	runtime.GC()
	debug.FreeOSMemory()
	trimProcessWorkingSet(0)
}
