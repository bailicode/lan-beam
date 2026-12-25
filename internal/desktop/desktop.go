package desktop

import (
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/bailicode/lan-beam/internal/i18n"
	"github.com/bailicode/lan-beam/internal/share"
)

const (
	// Win32 NOTIFYICONDATAW UTF-16 buffer sizes (including trailing NUL terminator).
	win32TrayTipUTF16Limit          = 128
	win32TrayBalloonTitleUTF16Limit = 64
	win32TrayBalloonBodyUTF16Limit  = 256
)

var (
	// ErrCanceled indicates the user dismissed a native dialog without selecting an item.
	ErrCanceled = errors.New("dialog canceled")
	// ErrUnsupported indicates the current OS does not support the requested native desktop feature.
	ErrUnsupported = errors.New("unsupported on current platform")
	// ErrRestartRequested signals the desktop runner to release port/mutex and relaunch itself cleanly.
	ErrRestartRequested = errors.New("desktop restart requested")

	desktopLangMu sync.RWMutex
	desktopLang   string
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

func setCurrentDesktopLanguage(lang string) {
	resolved := i18n.Resolve(lang)
	desktopLangMu.Lock()
	desktopLang = resolved
	desktopLangMu.Unlock()
}

func currentDesktopLanguage() string {
	desktopLangMu.RLock()
	lang := desktopLang
	desktopLangMu.RUnlock()
	if lang == "" {
		return i18n.Resolve("")
	}
	return lang
}

func resolveDesktopTitle(st share.HostStatus, fallbackTitle string) string {
	lang := i18n.Resolve(st.Language)
	if strings.TrimSpace(st.Title) != "" {
		return i18n.ResolveTitle(st.Title, lang)
	}
	return i18n.ResolveTitle(fallbackTitle, lang)
}

func formatTrayTooltip(lang, appTitle, primaryURL string, paused, dirPaused bool) string {
	if paused {
		return i18n.T(lang, "desktop.tray.tip.paused", appTitle)
	}
	if dirPaused {
		return i18n.T(lang, "desktop.tray.tip.dir_paused", appTitle)
	}
	return fmt.Sprintf("%s · %s", appTitle, primaryURL)
}

type trayMenuLabels struct {
	OpenWindow     string
	OpenBrowser    string
	PickFolder     string
	OpenFolder     string
	CopyURL        string
	ToggleDirPause string
	TogglePause    string
	ToggleIdle     string
	AllowFirewall  string
	About          string
	Quit           string
}

func buildTrayMenuLabels(lang string, paused, dirPaused bool, idleMins int) trayMenuLabels {
	if idleMins <= 0 {
		idleMins = share.DefaultTrayIdlePauseMinutes
	}
	dirLabel := i18n.T(lang, "desktop.menu.pause_dir")
	if dirPaused {
		dirLabel = i18n.T(lang, "desktop.menu.resume_dir")
	}
	pauseLabel := i18n.T(lang, "desktop.menu.pause_all")
	if paused {
		pauseLabel = i18n.T(lang, "desktop.menu.resume_all")
	}
	return trayMenuLabels{
		OpenWindow:     i18n.T(lang, "desktop.menu.open_window"),
		OpenBrowser:    i18n.T(lang, "desktop.menu.open_browser"),
		PickFolder:     i18n.T(lang, "desktop.menu.pick_folder"),
		OpenFolder:     i18n.T(lang, "desktop.menu.open_folder"),
		CopyURL:        i18n.T(lang, "desktop.menu.copy_url"),
		ToggleDirPause: dirLabel,
		TogglePause:    pauseLabel,
		ToggleIdle:     i18n.T(lang, "desktop.menu.tray_idle", idleMins),
		AllowFirewall:  i18n.T(lang, "desktop.menu.allow_firewall"),
		About:          i18n.T(lang, "desktop.menu.about"),
		Quit:           i18n.T(lang, "desktop.menu.quit"),
	}
}

func balloonWebView2Fallback(lang string) (string, string) {
	return i18n.T(lang, "desktop.balloon.webview2_fallback.title"),
		i18n.T(lang, "desktop.balloon.webview2_fallback.body")
}

func balloonTrayMinimized(lang string) (string, string) {
	return i18n.T(lang, "desktop.balloon.tray_minimized.title"),
		i18n.T(lang, "desktop.balloon.tray_minimized.body")
}

func balloonURLCopied(lang, url string) (string, string) {
	return i18n.T(lang, "desktop.balloon.url_copied.title"),
		i18n.T(lang, "desktop.balloon.url_copied.body", url)
}

func balloonIdleEnabled(lang string, minutes int) (string, string) {
	return i18n.T(lang, "desktop.balloon.idle_enabled.title"),
		i18n.T(lang, "desktop.balloon.idle_enabled.body", minutes)
}

func balloonIdleDisabled(lang string) (string, string) {
	return i18n.T(lang, "desktop.balloon.idle_disabled.title"),
		i18n.T(lang, "desktop.balloon.idle_disabled.body")
}

func balloonFirewallOK(lang string) (string, string) {
	return i18n.T(lang, "desktop.balloon.fw_ok.title"),
		i18n.T(lang, "desktop.balloon.fw_ok.body")
}

func balloonFirewallFail(lang, errMsg string) (string, string) {
	return i18n.T(lang, "desktop.balloon.fw_fail.title"),
		i18n.T(lang, "desktop.balloon.fw_fail.body", errMsg)
}

func balloonAutoPaused(lang string, minutes int) (string, string) {
	return i18n.T(lang, "desktop.balloon.auto_paused.title"),
		i18n.T(lang, "desktop.balloon.auto_paused.body", minutes)
}

func folderPickerTitle(lang string) string {
	return i18n.T(lang, "desktop.dialog.pick_folder")
}
