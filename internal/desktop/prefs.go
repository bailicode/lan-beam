package desktop

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/bailicode/lan-beam/internal/share"
)

const (
	// PortableMarkerFile placed beside the executable (or beside LanBeam.app on macOS)
	// switches LanBeam into true portable mode, storing config and WebView2 cache under data/.
	PortableMarkerFile = "LanBeam.portable"

	// CurrentConfigVersion tracks persisted config schema migrations (v2 migrates legacy default port 7000 -> 7010).
	CurrentConfigVersion = 2
	// LegacyDefaultPort is the retired v1 default port migrated automatically to share.DefaultPort (7010).
	LegacyDefaultPort = 7000

	// DefaultWindowWidthDIP and DefaultWindowHeightDIP define the default desktop window size
	// in device-independent pixels (96 DPI), ensuring all 3 panes (live stream, shared folder, QR)
	// are visible on standard displays across Windows DPI scaling factors.
	DefaultWindowWidthDIP  = 1280
	DefaultWindowHeightDIP = 800
	MinWindowWidthDIP      = 720
	MinWindowHeightDIP     = 520
	maxWindowDimensionDIP  = 10000
)

// StoragePaths holds resolved configuration and WebView2 cache paths.
type StoragePaths struct {
	Portable       bool
	BaseDir        string
	PrefsPath      string
	DataDir        string
	WebViewDataDir string
	TLSDir         string
}

var prefsMu sync.Mutex

// WindowState stores desktop window geometry in device-independent pixels (96 DPI).
type WindowState struct {
	Width     int
	Height    int
	Maximized bool
}

// Rect describes a screen work area in physical pixels.
type Rect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// Preferences stores persisted desktop startup settings.
type Preferences struct {
	ConfigVersion             int               `json:"configVersion,omitempty"`
	RootDir                   string            `json:"rootDir,omitempty"`
	Port                      int               `json:"port,omitempty"`
	InboxDir                  string            `json:"inboxDir,omitempty"`
	InboxCleanupDisabled      bool              `json:"inboxCleanupDisabled,omitempty"`
	InboxMaxMB                int               `json:"inboxMaxMB,omitempty"`
	InboxRetainDays           int               `json:"inboxRetainDays,omitempty"`
	PIN                       string            `json:"pin,omitempty"`
	ReadOnly                  bool              `json:"readOnly,omitempty"`
	DirPaused                 bool              `json:"dirPaused,omitempty"`
	DirShared                 bool              `json:"dirShared,omitempty"`
	AllowDelete               bool              `json:"allowDelete,omitempty"`
	Persist                   bool              `json:"persist,omitempty"`
	ShowSenderIP              bool              `json:"showSenderIP,omitempty"`
	TrayIdleAutoPauseDisabled bool              `json:"trayIdleAutoPauseDisabled,omitempty"`
	TrayIdleMinutes           int               `json:"trayIdleMinutes,omitempty"`
	Title                     string            `json:"title,omitempty"`
	Language                  string            `json:"language,omitempty"`
	HTTPS                     bool              `json:"https,omitempty"`
	TLSCertFile               string            `json:"tlsCertFile,omitempty"`
	TLSKeyFile                string            `json:"tlsKeyFile,omitempty"`
	WindowWidth               int               `json:"windowWidth,omitempty"`
	WindowHeight              int               `json:"windowHeight,omitempty"`
	WindowMaximized           bool              `json:"windowMaximized,omitempty"`
	AutoUpdateDisabled        bool              `json:"autoUpdateDisabled,omitempty"`
	SkippedUpdateVersion      string            `json:"skippedUpdateVersion,omitempty"`
	LastUpdateCheckAt         int64             `json:"lastUpdateCheckAt,omitempty"`
	UpdateCheckDay            string            `json:"updateCheckDay,omitempty"`
	UpdateCheckCountToday     int               `json:"updateCheckCountToday,omitempty"`
	NetworkDecisions          map[string]string `json:"networkDecisions,omitempty"`
}

// ScaleDIP converts device-independent pixels (96 DPI) to physical pixels at dpi.
func ScaleDIP(dip int, dpi uint32) int {
	if dpi == 0 {
		dpi = 96
	}
	return (dip*int(dpi) + 48) / 96
}

// PixelsToDIP converts physical pixels at dpi back to device-independent pixels (96 DPI).
func PixelsToDIP(px int, dpi uint32) int {
	if dpi == 0 {
		dpi = 96
	}
	return (px*96 + int(dpi)/2) / int(dpi)
}

// NormalizeWindowState clamps saved dimensions to safe DIP bounds.
func NormalizeWindowState(st WindowState) WindowState {
	if st.Width <= 0 || st.Height <= 0 {
		return WindowState{Maximized: st.Maximized}
	}
	w := st.Width
	h := st.Height
	if w < MinWindowWidthDIP {
		w = MinWindowWidthDIP
	}
	if w > maxWindowDimensionDIP {
		w = maxWindowDimensionDIP
	}
	if h < MinWindowHeightDIP {
		h = MinWindowHeightDIP
	}
	if h > maxWindowDimensionDIP {
		h = maxWindowDimensionDIP
	}
	return WindowState{
		Width:     w,
		Height:    h,
		Maximized: st.Maximized,
	}
}

// ResolveWindowRect computes a centered physical-pixel window rect clamped inside workArea.
func ResolveWindowRect(saved WindowState, workArea Rect, dpi uint32) (x, y, width, height int32, maximized bool) {
	norm := NormalizeWindowState(saved)
	wDIP := norm.Width
	hDIP := norm.Height
	if wDIP == 0 || hDIP == 0 {
		wDIP = DefaultWindowWidthDIP
		hDIP = DefaultWindowHeightDIP
	}
	w := ScaleDIP(wDIP, dpi)
	h := ScaleDIP(hDIP, dpi)

	workW := int(workArea.Right - workArea.Left)
	workH := int(workArea.Bottom - workArea.Top)
	if workW > 0 && workH > 0 {
		if w > workW {
			w = workW
		}
		if h > workH {
			h = workH
		}
		x = workArea.Left + int32((workW-w)/2)
		y = workArea.Top + int32((workH-h)/2)
	}
	return x, y, int32(w), int32(h), norm.Maximized
}

// WindowState returns the normalized window geometry stored in p.
func (p Preferences) WindowState() WindowState {
	return NormalizeWindowState(WindowState{
		Width:     p.WindowWidth,
		Height:    p.WindowHeight,
		Maximized: p.WindowMaximized,
	})
}

// ApplyWindowState writes normalized window geometry into p without touching other settings.
func (p *Preferences) ApplyWindowState(st WindowState) {
	norm := NormalizeWindowState(st)
	p.WindowWidth = norm.Width
	p.WindowHeight = norm.Height
	p.WindowMaximized = norm.Maximized
}

// ApplyOptions updates only server option fields, preserving saved window geometry.
func (p *Preferences) ApplyOptions(opts share.Options) {
	inbox := opts.InboxDir
	if inbox == "" {
		inbox = "."
	}
	p.ConfigVersion = CurrentConfigVersion
	p.RootDir = opts.RootDir
	p.Port = opts.Port
	p.InboxDir = inbox
	p.InboxCleanupDisabled = opts.InboxCleanupDisabled
	p.InboxMaxMB = opts.InboxMaxMB
	p.InboxRetainDays = opts.InboxRetainDays
	p.PIN = opts.PIN
	p.ReadOnly = opts.ReadOnly
	p.DirPaused = opts.DirPaused
	p.DirShared = !opts.NoDirShare
	p.AllowDelete = opts.AllowDelete
	p.Persist = opts.Persist
	p.ShowSenderIP = opts.ShowSenderIP
	p.TrayIdleAutoPauseDisabled = opts.TrayIdleAutoPauseDisabled
	p.TrayIdleMinutes = opts.TrayIdleMinutes
	p.Title = opts.Title
	p.Language = opts.Language
	p.HTTPS = opts.HTTPS
	p.TLSCertFile = opts.TLSCertFile
	p.TLSKeyFile = opts.TLSKeyFile
	p.AutoUpdateDisabled = opts.AutoUpdateDisabled
	p.SkippedUpdateVersion = opts.SkippedUpdateVersion
	p.LastUpdateCheckAt = opts.LastUpdateCheckAt
	p.UpdateCheckDay = opts.UpdateCheckDay
	p.UpdateCheckCountToday = opts.UpdateCheckCountToday
	p.NetworkDecisions = cloneNetworkDecisions(opts.NetworkDecisions)
}

func cloneNetworkDecisions(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// UpdatePreferences atomically loads, mutates, and persists preferences under a mutex.
func UpdatePreferences(path string, mutate func(*Preferences)) error {
	if path == "" || mutate == nil {
		return nil
	}
	prefsMu.Lock()
	defer prefsMu.Unlock()
	p := LoadPreferences(path)
	mutate(&p)
	return SavePreferences(path, p)
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

// macOSAppParentDir returns the parent directory of <Name>.app when exeDir ends in
// <Name>.app/Contents/MacOS (handling both '/' and '\' separators for cross-platform tests).
func macOSAppParentDir(exeDir string) (string, bool) {
	cleaned := strings.TrimRight(exeDir, `/\`)
	if cleaned == "" {
		return "", false
	}
	norm := strings.ReplaceAll(cleaned, `\`, `/`)
	parts := strings.Split(norm, "/")
	if len(parts) < 4 {
		return "", false
	}
	macos := parts[len(parts)-1]
	contents := parts[len(parts)-2]
	appDir := parts[len(parts)-3]
	if !strings.EqualFold(macos, "MacOS") || !strings.EqualFold(contents, "Contents") || !strings.HasSuffix(strings.ToLower(appDir), ".app") {
		return "", false
	}
	parent := filepath.Dir(filepath.Dir(filepath.Dir(cleaned)))
	return parent, true
}

// ResolveStoragePaths resolves config and WebView2 cache locations, switching to
// <baseDir>/data when forcePortable is true or a PortableMarkerFile exists beside the app.
func ResolveStoragePaths(forcePortable bool) StoragePaths {
	exePath, _ := os.Executable()
	if eval, err := filepath.EvalSymlinks(exePath); err == nil && eval != "" {
		exePath = eval
	}
	cfgBase, err := os.UserConfigDir()
	if err != nil || cfgBase == "" {
		if home, hErr := os.UserHomeDir(); hErr == nil && home != "" {
			cfgBase = filepath.Join(home, ".config")
		}
	}
	cacheBase, err := os.UserCacheDir()
	if err != nil || cacheBase == "" {
		cacheBase = os.TempDir()
	}
	return ResolveStoragePathsForExecutable(exePath, forcePortable, cfgBase, cacheBase)
}

// ResolveStoragePathsForExecutable computes StoragePaths without inspecting global OS dirs.
func ResolveStoragePathsForExecutable(exePath string, forcePortable bool, userConfigDir, userCacheDir string) StoragePaths {
	var exeDir string
	if strings.TrimSpace(exePath) != "" {
		exeDir = filepath.Dir(exePath)
	}
	appParent, inMacApp := macOSAppParentDir(exeDir)

	var portable bool
	var baseDir string
	switch {
	case forcePortable:
		portable = true
		if inMacApp {
			baseDir = appParent
		} else {
			baseDir = exeDir
		}
	case exeDir != "" && fileExists(filepath.Join(exeDir, PortableMarkerFile)):
		portable = true
		baseDir = exeDir
	case inMacApp && fileExists(filepath.Join(appParent, PortableMarkerFile)):
		portable = true
		baseDir = appParent
	}

	if portable && baseDir != "" {
		dataDir := filepath.Join(baseDir, "data")
		return StoragePaths{
			Portable:       true,
			BaseDir:        baseDir,
			PrefsPath:      filepath.Join(dataDir, "config.json"),
			DataDir:        dataDir,
			WebViewDataDir: filepath.Join(dataDir, "WebView2"),
			TLSDir:         filepath.Join(dataDir, "tls"),
		}
	}

	var prefsPath string
	var tlsDir string
	if strings.TrimSpace(userConfigDir) != "" {
		preferred := filepath.Join(userConfigDir, "LanBeam", "config.json")
		legacy := filepath.Join(userConfigDir, "LANBeam", "config.json")
		if preferred != legacy && !fileExists(preferred) && fileExists(legacy) {
			prefsPath = legacy
		} else {
			prefsPath = preferred
		}
		tlsDir = filepath.Join(userConfigDir, "LanBeam", "tls")
	}
	dataDir := ""
	if strings.TrimSpace(userConfigDir) != "" {
		dataDir = filepath.Join(userConfigDir, "LanBeam", "data")
	}
	var webViewDir string
	if strings.TrimSpace(userCacheDir) != "" {
		webViewDir = filepath.Join(userCacheDir, "LanBeam", "WebView2")
	}
	return StoragePaths{
		Portable:       false,
		BaseDir:        "",
		PrefsPath:      prefsPath,
		DataDir:        dataDir,
		WebViewDataDir: webViewDir,
		TLSDir:         tlsDir,
	}
}

// DefaultPrefsPath returns the OS-standard per-user config file path.
func DefaultPrefsPath() string {
	return ResolveStoragePaths(false).PrefsPath
}

// DefaultDataDir returns the OS-standard per-user private storage directory.
func DefaultDataDir() string {
	return ResolveStoragePaths(false).DataDir
}

// LoadPreferences reads saved preferences from path, returning zero values if absent.
func LoadPreferences(path string) Preferences {
	if path == "" {
		return Preferences{}
	}
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return Preferences{}
	}
	var p Preferences
	if err := json.Unmarshal(raw, &p); err != nil {
		return Preferences{}
	}
	return p
}

// SavePreferences writes preferences atomically to path.
func SavePreferences(path string, p Preferences) error {
	if path == "" {
		return nil
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "config-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpName)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpName)
		return err
	}
	return os.Rename(tmpName, path)
}

// PreferencesFromOptions converts normalized share.Options into persisted Preferences.
func PreferencesFromOptions(opts share.Options) Preferences {
	inbox := opts.InboxDir
	if inbox == "" {
		inbox = "."
	}
	return Preferences{
		ConfigVersion:             CurrentConfigVersion,
		RootDir:                   opts.RootDir,
		Port:                      opts.Port,
		InboxDir:                  inbox,
		InboxCleanupDisabled:      opts.InboxCleanupDisabled,
		InboxMaxMB:                opts.InboxMaxMB,
		InboxRetainDays:           opts.InboxRetainDays,
		PIN:                       opts.PIN,
		ReadOnly:                  opts.ReadOnly,
		DirPaused:                 opts.DirPaused,
		DirShared:                 !opts.NoDirShare,
		AllowDelete:               opts.AllowDelete,
		Persist:                   opts.Persist,
		ShowSenderIP:              opts.ShowSenderIP,
		TrayIdleAutoPauseDisabled: opts.TrayIdleAutoPauseDisabled,
		TrayIdleMinutes:           opts.TrayIdleMinutes,
		Title:                     opts.Title,
		Language:                  opts.Language,
		HTTPS:                     opts.HTTPS,
		TLSCertFile:               opts.TLSCertFile,
		TLSKeyFile:                opts.TLSKeyFile,
		AutoUpdateDisabled:        opts.AutoUpdateDisabled,
		SkippedUpdateVersion:      opts.SkippedUpdateVersion,
		LastUpdateCheckAt:         opts.LastUpdateCheckAt,
		UpdateCheckDay:            opts.UpdateCheckDay,
		UpdateCheckCountToday:     opts.UpdateCheckCountToday,
		NetworkDecisions:          cloneNetworkDecisions(opts.NetworkDecisions),
	}
}

// ResolveFallbackRootDir returns an existing directory preferring candidate, then Downloads, Home, and ".".
func ResolveFallbackRootDir(candidate string) string {
	if candidate != "" {
		if info, err := os.Stat(candidate); err == nil && info.IsDir() {
			return candidate
		}
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		downloads := filepath.Join(home, "Downloads")
		if info, err := os.Stat(downloads); err == nil && info.IsDir() {
			return downloads
		}
		if info, err := os.Stat(home); err == nil && info.IsDir() {
			return home
		}
	}
	return "."
}
