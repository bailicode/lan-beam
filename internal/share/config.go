package share

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/bailicode/lan-beam/internal/i18n"
)

// DefaultPort is the default listening port for LANBeam.
const DefaultPort = 7010

// DefaultHost is the default bind mode: private LAN IPs plus 127.0.0.1 only (never wildcard or public IPs).
const DefaultHost = "lan"

// DefaultPortFallbackAttempts is the number of sequential port attempts before falling back to a random port.
const DefaultPortFallbackAttempts = 3

const (
	// DefaultTrayIdlePauseMinutes is the default idle duration in tray before auto-pausing all sharing.
	DefaultTrayIdlePauseMinutes = 10
	// MinTrayIdlePauseMinutes is the minimum allowed tray idle pause timeout.
	MinTrayIdlePauseMinutes = 1
	// MaxTrayIdlePauseMinutes is the maximum allowed tray idle pause timeout (24 hours).
	MaxTrayIdlePauseMinutes = 1440
)

const (
	// DefaultInboxMaxMB is the default inbox size cap (1 GB).
	DefaultInboxMaxMB = 1024
	// MinInboxMaxMB is the minimum configurable inbox size cap (100 MB).
	MinInboxMaxMB = 100
	// MaxInboxMaxMB is the maximum configurable inbox size cap (50 GB).
	MaxInboxMaxMB = 51200
	// DefaultInboxRetainDays is the default inbox file retention period.
	DefaultInboxRetainDays = 7
	// MinInboxRetainDays is the minimum configurable inbox retention period.
	MinInboxRetainDays = 1
	// MaxInboxRetainDays is the maximum configurable inbox retention period.
	MaxInboxRetainDays = 365
)

// Options configures a LANBeam server instance.
type Options struct {
	RootDir                   string            // Shared root directory (defaults to ".")
	StorageRoot               string            // Private storage root for stream uploads and history (defaults to RootDir)
	NoDirShare                bool              // Disable directory sharing entirely while keeping live stream active
	Host                      string            // Bind address ("lan" binds private LAN IPs + 127.0.0.1; never wildcard or public IPs)
	Port                      int               // Starting port (defaults to 7010; 0 = random)
	InboxDir                  string            // Relative subdir for stream uploads (defaults to "received"; "." or "" = root)
	InboxCleanupDisabled      bool              // Disable automatic inbox cleanup (false = enabled by default)
	InboxMaxMB                int               // Inbox size cap in MiB (0 normalizes to 1024; valid 100..51200)
	InboxRetainDays           int               // Inbox file retention in days (0 normalizes to 7; valid 1..365)
	PIN                       string            // Optional access PIN
	ReadOnly                  bool              // Disables all writes (messages, uploads, mkdir, delete)
	DirPaused                 bool              // Independently pause shared directory access while keeping live stream active
	AllowDelete               bool              // Allows physical deletion of host files/dirs under RootDir
	Persist                   bool              // Persist stream history to <RootDir>/.lanbeam/history.json
	ShowSenderIP              bool              // Show sender IP addresses on live stream cards (admin-controlled, off by default)
	TrayIdleAutoPauseDisabled bool              // Disable auto-pausing all sharing after idling in tray (false = enabled by default)
	TrayIdleMinutes           int               // Idle timeout in minutes while in tray (0 normalizes to 10; valid 1..1440)
	Title                     string            // Optional custom page title
	Language                  string            // UI/CLI language ("" or "auto" = auto-detect OS language; "zh-CN", "ja", "en")
	HTTPS                     bool              // Enable optional LAN HTTPS (TLS 1.2/1.3)
	TLSCertFile               string            // Optional custom TLS certificate PEM path
	TLSKeyFile                string            // Optional custom TLS private key PEM path
	TLSDir                    string            // Directory storing auto-generated local root CA
	OpenBrowser               bool              // Auto-open browser on start
	NoQR                      bool              // Suppress terminal QR output
	Debug                     bool              // Enable HTTP access logging
	Version                   string            // LANBeam version string
	AutoUpdateDisabled        bool              // Disable idle background update checks (false = enabled by default)
	SkippedUpdateVersion      string            // Latest version explicitly skipped by the user
	LastUpdateCheckAt         int64             // Unix timestamp (seconds) of the most recent update check
	UpdateCheckDay            string            // Calendar day (YYYY-MM-DD) for UpdateCheckCountToday
	UpdateCheckCountToday     int               // Number of background/manual checks executed on UpdateCheckDay
	Portable                  bool              // True when running in portable mode (selects Portable update asset)
	UpdateCacheDir            string            // Local cache directory for downloaded verified update packages
	NetworkDecisions          map[string]string // Remembered guard choices keyed by local network fingerprint
}

// Normalize resolves paths, applies defaults, and validates options.
func (o *Options) Normalize() error {
	if strings.TrimSpace(o.RootDir) == "" {
		o.RootDir = "."
	}
	absRoot, err := filepath.Abs(o.RootDir)
	if err != nil {
		return fmt.Errorf("resolve root directory: %w", err)
	}
	if evalRoot, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = evalRoot
	}
	info, err := os.Stat(absRoot)
	if err != nil {
		return fmt.Errorf("access root directory %q: %w", o.RootDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("%q is not a directory", o.RootDir)
	}
	o.RootDir = absRoot

	storage := strings.TrimSpace(o.StorageRoot)
	if storage == "" {
		o.StorageRoot = absRoot
	} else {
		absStorage, err := filepath.Abs(storage)
		if err != nil {
			return fmt.Errorf("resolve storage directory: %w", err)
		}
		if evalStorage, err := filepath.EvalSymlinks(absStorage); err == nil {
			absStorage = evalStorage
		}
		sInfo, err := os.Stat(absStorage)
		if err != nil {
			return fmt.Errorf("access storage directory %q: %w", o.StorageRoot, err)
		}
		if !sInfo.IsDir() {
			return fmt.Errorf("%q is not a directory", o.StorageRoot)
		}
		o.StorageRoot = absStorage
	}
	if o.NoDirShare {
		o.DirPaused = true
	}

	normHost, err := ValidateAndNormalizeBindHost(o.Host)
	if err != nil {
		return err
	}
	o.Host = normHost
	if o.Port < 0 || o.Port > 65535 {
		return fmt.Errorf("invalid port %d (must be 0..65535)", o.Port)
	}
	if o.TrayIdleMinutes == 0 {
		o.TrayIdleMinutes = DefaultTrayIdlePauseMinutes
	}
	if o.TrayIdleMinutes < MinTrayIdlePauseMinutes || o.TrayIdleMinutes > MaxTrayIdlePauseMinutes {
		return fmt.Errorf("invalid tray idle minutes %d (must be %d..%d)", o.TrayIdleMinutes, MinTrayIdlePauseMinutes, MaxTrayIdlePauseMinutes)
	}
	if o.InboxMaxMB == 0 {
		o.InboxMaxMB = DefaultInboxMaxMB
	}
	if o.InboxMaxMB < MinInboxMaxMB || o.InboxMaxMB > MaxInboxMaxMB {
		return fmt.Errorf("invalid inbox max MB %d (must be %d..%d)", o.InboxMaxMB, MinInboxMaxMB, MaxInboxMaxMB)
	}
	if o.InboxRetainDays == 0 {
		o.InboxRetainDays = DefaultInboxRetainDays
	}
	if o.InboxRetainDays < MinInboxRetainDays || o.InboxRetainDays > MaxInboxRetainDays {
		return fmt.Errorf("invalid inbox retention days %d (must be %d..%d)", o.InboxRetainDays, MinInboxRetainDays, MaxInboxRetainDays)
	}

	inbox := strings.TrimSpace(strings.ReplaceAll(o.InboxDir, "\\", "/"))
	inbox = strings.Trim(inbox, "/")
	if inbox == "" || inbox == "." {
		o.InboxDir = ""
	} else {
		cleanInbox, err := ValidateRelPath(inbox)
		if err != nil {
			return fmt.Errorf("invalid inbox directory %q: %w", o.InboxDir, err)
		}
		o.InboxDir = cleanInbox
	}

	lang := strings.TrimSpace(o.Language)
	if lang == "" || strings.EqualFold(lang, "auto") {
		o.Language = ""
	} else {
		normLang, ok := i18n.Normalize(lang)
		if !ok {
			return fmt.Errorf("invalid language %q (supported: auto, zh-CN, ja, en)", o.Language)
		}
		o.Language = normLang
	}

	if strings.TrimSpace(o.Title) == "" {
		o.Title = i18n.DefaultTitle(o.Language)
	}

	certSet := strings.TrimSpace(o.TLSCertFile) != ""
	keySet := strings.TrimSpace(o.TLSKeyFile) != ""
	if certSet != keySet {
		return errors.New(i18n.T(o.EffectiveLanguage(), "server.tls.err.cert_key_pair_required"))
	}
	o.TLSCertFile = strings.TrimSpace(o.TLSCertFile)
	o.TLSKeyFile = strings.TrimSpace(o.TLSKeyFile)
	o.TLSDir = strings.TrimSpace(o.TLSDir)

	if o.ReadOnly {
		o.AllowDelete = false
	}
	o.NetworkDecisions = NormalizeNetworkDecisions(o.NetworkDecisions)
	if o.Version == "" {
		o.Version = "1.0.0"
	}
	return nil
}

// EffectiveLanguage returns the resolved canonical language code ("zh-CN", "ja", or "en").
func (o Options) EffectiveLanguage() string {
	return i18n.Resolve(o.Language)
}
