//go:build windows

package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"github.com/wailsapp/go-webview2/pkg/edge"
	"github.com/wailsapp/go-webview2/webviewloader"
	"golang.org/x/sys/windows"
)

var procUnregisterClassW = user32DLL.NewProc("UnregisterClassW")

func TestWaitProcessExitHelperProcess(t *testing.T) {
	msStr := os.Getenv("LANBEAM_TEST_SLEEP_MS")
	if msStr == "" {
		return
	}
	ms, err := strconv.Atoi(msStr)
	if err == nil && ms > 0 {
		time.Sleep(time.Duration(ms) * time.Millisecond)
	}
	os.Exit(0)
}

func TestWaitProcessExit(t *testing.T) {
	if !waitProcessExit(0, 50*time.Millisecond) {
		t.Fatal("waitProcessExit(0) should immediately return true")
	}

	cmd := exec.Command(os.Args[0], "-test.run=TestWaitProcessExitHelperProcess")
	cmd.Env = append(os.Environ(), "LANBEAM_TEST_SLEEP_MS=250")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper process: %v", err)
	}
	pid := uint32(cmd.Process.Pid)
	defer func() {
		_ = cmd.Wait()
	}()

	if waitProcessExit(pid, 40*time.Millisecond) {
		t.Fatal("expected waitProcessExit with 40ms timeout to return false while helper sleeps 250ms")
	}
	if !waitProcessExit(pid, 3*time.Second) {
		t.Fatal("expected waitProcessExit to return true once helper exits")
	}
}

func TestWebView2RecreateHTTPToHTTPSCycleWithoutExit(t *testing.T) {
	ver, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || ver == "" {
		t.Skip("WebView2 runtime not available on this machine")
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	hr, _, _ := procCoInitializeEx.Call(0, coInitApartmentThreaded)
	if int32(hr) >= 0 {
		defer procCoUninitialize.Call()
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	clsName := fmt.Sprintf("LanBeamTestWV2Recreate_%d", time.Now().UnixNano())
	clsPtr, err := windows.UTF16PtrFromString(clsName)
	if err != nil {
		t.Fatalf("UTF16PtrFromString class: %v", err)
	}
	wc := wndClassExW{
		cbSize: uint32(unsafe.Sizeof(wndClassExW{})),
		lpfnWndProc: syscall.NewCallback(func(h, m, w, l uintptr) uintptr {
			r, _, _ := procDefWindowProcW.Call(h, m, w, l)
			return r
		}),
		hInstance:     hInst,
		lpszClassName: clsPtr,
	}
	if r, _, callErr := procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		t.Fatalf("RegisterClassExW failed: %v", callErr)
	}
	defer procUnregisterClassW.Call(uintptr(unsafe.Pointer(clsPtr)), hInst)

	titlePtr, _ := windows.UTF16PtrFromString("LanBeam WV2 Recreate Regression")
	hwnd, _, callErr := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(clsPtr)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsOverlappedWindow|wsClipChildren,
		100, 100, 640, 400,
		0, 0, hInst, 0,
	)
	if hwnd == 0 {
		t.Fatalf("CreateWindowExW failed: %v", callErr)
	}
	defer procDestroyWindow.Call(hwnd)

	dataDir, err := os.MkdirTemp("", "lanbeam-wv2-recreate-*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	defer func() {
		_ = os.RemoveAll(dataDir)
	}()

	app := &winDesktopApp{}
	cycles := []struct {
		name string
		spki []string
	}{
		{name: "http-initial", spki: nil},
		{name: "https-spki-pinned", spki: []string{"AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA="}},
		{name: "http-restore", spki: nil},
	}

	var prevPID uint32
	for _, cy := range cycles {
		if prevPID != 0 && !waitProcessExit(prevPID, webViewExitWaitTimeout) {
			t.Fatalf("cycle %s: previous WebView2 browser PID %d did not exit within %v", cy.name, prevPID, webViewExitWaitTimeout)
		}
		cr := edge.NewChromium()
		cr.DataPath = dataDir
		cr.AdditionalBrowserArgs = webView2BrowserArgsWithSPKI(cy.spki)
		cr.SetErrorCallback(func(cbErr error) {
			t.Errorf("cycle %s: unexpected WebView2 fatal error (would os.Exit(1) in prod): %v", cy.name, cbErr)
		})
		if !cr.Embed(hwnd) {
			t.Fatalf("cycle %s: Embed returned false", cy.name)
		}
		pid := getWebViewBrowserPID(cr)
		cr.Resize()
		_ = cr.Show()
		cr.Navigate("about:blank")
		time.Sleep(150 * time.Millisecond)

		app.destroyChromiumOnly(cr)
		prevPID = pid
	}

	if prevPID != 0 {
		_ = waitProcessExit(prevPID, webViewExitWaitTimeout)
	}
}
