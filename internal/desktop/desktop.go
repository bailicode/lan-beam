package desktop

import (
	"errors"

	"github.com/bailicode/lan-beam/internal/share"
)

var (
	// ErrCanceled indicates the user dismissed a native dialog without selecting an item.
	ErrCanceled = errors.New("dialog canceled")
	// ErrUnsupported indicates the current OS does not support the requested native desktop feature.
	ErrUnsupported = errors.New("unsupported on current platform")
	// ErrRestartRequested signals the desktop runner to release port/mutex and relaunch itself cleanly.
	ErrRestartRequested = errors.New("desktop restart requested")
)

// RunOptions configures the desktop application shell.
type RunOptions struct {
	Manager              *share.Manager
	StartInTray          bool
	AppTitle             string
	WebViewDataDir       string
	Portable             bool
	InitialWindowState   WindowState
	OnWindowStateChanged func(WindowState)
	RestartArgs          []string
	BeforeRestart        func()
}
