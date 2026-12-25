//go:build !windows

package desktop

import (
	"context"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"runtime/debug"
	"syscall"

	"github.com/bailicode/lan-beam/internal/share"
)

// TrimOwnMemory runs Go GC and releases unused heap spans back to the OS.
func TrimOwnMemory() {
	runtime.GC()
	debug.FreeOSMemory()
}

// PickFolder is not natively wired outside Windows; callers fall back to text input.
func PickFolder(_ string) (string, error) {
	return "", ErrUnsupported
}

// PickFolderWithTitle is not natively wired outside Windows; callers fall back to text input.
func PickFolderWithTitle(_ string, _ string) (string, error) {
	return "", ErrUnsupported
}

// OpenFolder opens dir using the OS default file manager.
func OpenFolder(dir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	return cmd.Start()
}

// Run launches the system browser pointing at the local host bootstrap URL and waits for exit signal.
func Run(ctx context.Context, opts RunOptions) error {
	if opts.Manager == nil {
		return nil
	}
	setCurrentDesktopLanguage(opts.Manager.Status().Language)
	opts.Manager.SetStatusChangedHook(func(st share.HostStatus) {
		setCurrentDesktopLanguage(st.Language)
	})
	defer opts.Manager.SetStatusChangedHook(nil)
	_ = share.OpenBrowser(opts.Manager.HostLocalURL())

	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	<-sigCtx.Done()
	return nil
}
