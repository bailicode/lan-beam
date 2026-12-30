package share

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bailicode/lan-beam/internal/i18n"
)

const hostCookieName = "lanbeam_host"

// HostActions provides optional OS-level hooks used by the host control API and tray menu.
type HostActions struct {
	PickFolder       func(initialDir string) (string, error)
	OpenFolder       func(dir string) error
	OpenInBrowser    func(url string) error
	AllowFirewall    func(exePath string, port int, rep FirewallReport) error
	DiagnoseFirewall func(exePath string, port int) FirewallReport
	OnConfigChanged  func(opts Options)
	OnStatusChanged  func(status HostStatus)
	OnAutoPaused     func(idleMinutes int)
	InstallUpdate    func(req UpdateInstallRequest) error
}

// HostConfigPatch describes a partial update to the running server configuration.
type HostConfigPatch struct {
	RootDir             *string `json:"rootDir,omitempty"`
	Host                *string `json:"host,omitempty"`
	Port                *int    `json:"port,omitempty"`
	InboxDir            *string `json:"inboxDir,omitempty"`
	InboxCleanupEnabled *bool   `json:"inboxCleanupEnabled,omitempty"`
	InboxMaxMB          *int    `json:"inboxMaxMB,omitempty"`
	InboxRetainDays     *int    `json:"inboxRetainDays,omitempty"`
	PIN                 *string `json:"pin,omitempty"`
	ReadOnly            *bool   `json:"readOnly,omitempty"`
	DirPaused           *bool   `json:"dirPaused,omitempty"`
	NoDirShare          *bool   `json:"noDirShare,omitempty"`
	AllowDelete         *bool   `json:"allowDelete,omitempty"`
	Persist             *bool   `json:"persist,omitempty"`
	ShowSenderIP        *bool   `json:"showSenderIP,omitempty"`
	TrayIdleAutoPause   *bool   `json:"trayIdleAutoPause,omitempty"`
	TrayIdleMinutes     *int    `json:"trayIdleMinutes,omitempty"`
	Title               *string `json:"title,omitempty"`
	Language            *string `json:"language,omitempty"`
	HTTPS               *bool   `json:"https,omitempty"`
	TLSCertFile         *string `json:"tlsCertFile,omitempty"`
	TLSKeyFile          *string `json:"tlsKeyFile,omitempty"`
	AutoUpdate          *bool   `json:"autoUpdate,omitempty"`
}

func (p HostConfigPatch) isLanguageOnly() bool {
	return p.Language != nil &&
		p.RootDir == nil &&
		p.Host == nil &&
		p.Port == nil &&
		p.InboxDir == nil &&
		p.InboxCleanupEnabled == nil &&
		p.InboxMaxMB == nil &&
		p.InboxRetainDays == nil &&
		p.PIN == nil &&
		p.ReadOnly == nil &&
		p.DirPaused == nil &&
		p.NoDirShare == nil &&
		p.AllowDelete == nil &&
		p.Persist == nil &&
		p.ShowSenderIP == nil &&
		p.TrayIdleAutoPause == nil &&
		p.TrayIdleMinutes == nil &&
		p.Title == nil &&
		p.HTTPS == nil &&
		p.TLSCertFile == nil &&
		p.TLSKeyFile == nil &&
		p.AutoUpdate == nil
}

// HostStatus summarizes the live server state exposed only to the authorized local host UI.
type HostStatus struct {
	RootDir             string         `json:"rootDir"`
	Host                string         `json:"host"`
	Port                int            `json:"port"`
	InboxDir            string         `json:"inboxDir"`
	InboxCleanupEnabled bool           `json:"inboxCleanupEnabled"`
	InboxMaxMB          int            `json:"inboxMaxMB"`
	InboxRetainDays     int            `json:"inboxRetainDays"`
	PIN                 string         `json:"pin"`
	ReadOnly            bool           `json:"readOnly"`
	AllowDelete         bool           `json:"allowDelete"`
	Persist             bool           `json:"persist"`
	ShowSenderIP        bool           `json:"showSenderIP"`
	TrayIdleAutoPause   bool           `json:"trayIdleAutoPause"`
	TrayIdleMinutes     int            `json:"trayIdleMinutes"`
	Title               string         `json:"title"`
	Language            string         `json:"language"`
	Version             string         `json:"version"`
	HTTPS               bool           `json:"https"`
	TLSCertFile         string         `json:"tlsCertFile,omitempty"`
	TLSKeyFile          string         `json:"tlsKeyFile,omitempty"`
	TLSMode             string         `json:"tlsMode"`
	TLSFingerprint      string         `json:"tlsFingerprint,omitempty"`
	TLSCAAvailable      bool           `json:"tlsCaAvailable"`
	Paused              bool           `json:"paused"`
	DirPaused           bool           `json:"dirPaused"`
	NoDirShare          bool           `json:"noDirShare"`
	URLs                []AddressInfo  `json:"urls"`
	PrimaryURL          string         `json:"primaryUrl"`
	BoundIPs            []string       `json:"boundIps,omitempty"`
	Firewall            FirewallReport `json:"firewall"`
	CanPickFolder       bool           `json:"canPickFolder"`
	CanOpenFolder       bool           `json:"canOpenFolder"`
	CanAllowFW          bool           `json:"canAllowFirewall"`
	AutoUpdate          bool           `json:"autoUpdate"`
}

// Manager supervises a live LANBeam Server with hot-reloadable config and loopback-only host controls.
type Manager struct {
	mu                 sync.RWMutex
	opts               Options
	server             *Server
	serverHandler      http.Handler
	httpSrv            *http.Server
	tlsMgr             *TLSManager
	listeners          map[string]net.Listener
	boundOrder         []string
	port               int
	urls               []AddressInfo
	fw                 FirewallReport
	paused             bool
	dirPaused          bool
	inTray             bool
	inFlightActivity   int
	lastActivity       time.Time
	idleTimer          *time.Timer
	idleTimerGen       uint64
	nowFn              func() time.Time
	idleUnit           time.Duration
	hostToken          string
	enableHostAPI      bool
	actions            HostActions
	statusHook         func(HostStatus)
	baseCtx            context.Context
	closed             bool
	exePath            string
	updater            *UpdateService
	cleanupMu          sync.Mutex
	cleanupTimer       *time.Timer
	cleanupGen         uint64
	cleanupDebounce    *time.Timer
	cleanupDebounceGen uint64
	cleanupInterval    time.Duration
	cleanupStats       InboxCleanupSnapshot
	startupCleanupDone chan struct{}
}

// NewManager creates a Manager with normalized initial options.
func NewManager(opts Options, enableHostAPI bool, actions HostActions) (*Manager, error) {
	norm := opts
	if err := norm.Normalize(); err != nil {
		return nil, err
	}
	var token string
	if enableHostAPI {
		raw := make([]byte, 32)
		if _, err := rand.Read(raw); err != nil {
			return nil, fmt.Errorf("generate host token: %w", err)
		}
		token = hex.EncodeToString(raw)
	}
	exePath, _ := os.Executable()
	m := &Manager{
		opts:               norm,
		dirPaused:          norm.DirPaused || norm.NoDirShare,
		lastActivity:       time.Now(),
		hostToken:          token,
		enableHostAPI:      enableHostAPI,
		actions:            actions,
		exePath:            exePath,
		startupCleanupDone: make(chan struct{}),
	}
	if m.actions.DiagnoseFirewall == nil {
		m.actions.DiagnoseFirewall = func(exePath string, port int) FirewallReport {
			return DiagnoseLANFirewallForLang(exePath, port, m.effectiveLang())
		}
	}
	if m.actions.AllowFirewall == nil {
		m.actions.AllowFirewall = func(exePath string, port int, rep FirewallReport) error {
			return ApplyFirewallAllowForLang(exePath, port, rep, m.effectiveLang())
		}
	}
	if m.actions.OpenInBrowser == nil {
		m.actions.OpenInBrowser = OpenBrowser
	}
	if enableHostAPI {
		m.updater = NewUpdateService(UpdateServiceConfig{
			Enabled:         !norm.AutoUpdateDisabled,
			Portable:        norm.Portable,
			CurrentVersion:  norm.Version,
			CacheDir:        norm.UpdateCacheDir,
			SkippedVersion:  norm.SkippedUpdateVersion,
			LastCheckAt:     norm.LastUpdateCheckAt,
			CheckDay:        norm.UpdateCheckDay,
			CheckCountToday: norm.UpdateCheckCountToday,
			LanguageFn:      m.effectiveLang,
			ActivityFn:      m.activitySnapshot,
			OnStateChanged: func(st UpdateState) {
				m.mu.RLock()
				srv := m.server
				m.mu.RUnlock()
				if srv != nil {
					srv.BroadcastHostOnly("host.update", st)
				}
			},
			OnMetaChanged: func(meta UpdateMeta) {
				m.mu.Lock()
				m.opts.LastUpdateCheckAt = meta.LastCheckAt
				m.opts.UpdateCheckDay = meta.CheckDay
				m.opts.UpdateCheckCountToday = meta.CheckCountToday
				m.opts.SkippedUpdateVersion = meta.SkippedVersion
				savedOpts := m.opts
				cb := m.actions.OnConfigChanged
				m.mu.Unlock()
				if cb != nil {
					cb(savedOpts)
				}
			},
		})
	}
	return m, nil
}

func (m *Manager) effectiveLang() string {
	m.mu.RLock()
	lang := m.opts.EffectiveLanguage()
	m.mu.RUnlock()
	return lang
}

// SetStatusChangedHook sets or clears an additional observer invoked on host status updates
// (used by the desktop shell to refresh native window titles, tray tooltips, and WebView2 TLS state live).
func (m *Manager) SetStatusChangedHook(fn func(HostStatus)) {
	m.mu.Lock()
	m.statusHook = fn
	m.mu.Unlock()
}

func (m *Manager) notifyStatusChanged(status HostStatus) {
	m.mu.RLock()
	actionFn := m.actions.OnStatusChanged
	hookFn := m.statusHook
	m.mu.RUnlock()
	if actionFn != nil {
		actionFn(status)
	}
	if hookFn != nil {
		hookFn(status)
	}
}

// ConfigureUpdaterForTest redirects the updater to a local mock Release server for tests.
func (m *Manager) ConfigureUpdaterForTest(apiBase string, schedule UpdateScheduleConfig, targetOS, targetArch string, portable bool, nowFn func() time.Time) {
	if m.updater == nil {
		return
	}
	m.updater.ConfigureForTest(apiBase, schedule, targetOS, targetArch, portable, nowFn)
}

// UpdateService returns the manager's updater instance (nil when host API is disabled).
func (m *Manager) UpdateService() *UpdateService {
	return m.updater
}

func isLoopbackRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	host, _, err := net.SplitHostPort(strings.TrimSpace(r.RemoteAddr))
	if err != nil {
		host = strings.TrimSpace(r.RemoteAddr)
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func isLoopbackHostAddr(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func (m *Manager) isValidToken(candidate string) bool {
	if !m.enableHostAPI || m.hostToken == "" || candidate == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(candidate), []byte(m.hostToken)) == 1
}

// isHostAuthorized requires both a loopback peer address and the random startup host token.
func (m *Manager) isHostAuthorized(r *http.Request) bool {
	if !m.enableHostAPI || !isLoopbackRequest(r) {
		return false
	}
	if c, err := r.Cookie(hostCookieName); err == nil && m.isValidToken(c.Value) {
		return true
	}
	if hdr := r.Header.Get("X-LanBeam-Host-Token"); m.isValidToken(hdr) {
		return true
	}
	return false
}

// IsPaused reports whether LAN sharing is currently paused by the host.
func (m *Manager) IsPaused() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.paused
}

// IsDirPaused reports whether shared directory access is independently paused by the host.
func (m *Manager) IsDirPaused() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.dirPaused
}

// HostToken returns the random loopback host management token.
func (m *Manager) HostToken() string {
	return m.hostToken
}

// Port returns the currently bound TCP port.
func (m *Manager) Port() int {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.port
}

// IsHTTPS reports whether HTTPS mode is currently active.
func (m *Manager) IsHTTPS() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.opts.HTTPS && m.tlsMgr != nil && m.tlsMgr.Mode() != "off"
}

// ActiveTLSSPKIHashes returns SPKI SHA-256 Base64 pins for the active TLS certificates.
func (m *Manager) ActiveTLSSPKIHashes() []string {
	m.mu.RLock()
	tm := m.tlsMgr
	enabled := m.opts.HTTPS
	m.mu.RUnlock()
	if !enabled || tm == nil || tm.Mode() == "off" {
		return nil
	}
	return tm.SPKISHA256Base64()
}

func (m *Manager) activeTLSConfig() *tls.Config {
	m.mu.RLock()
	tm := m.tlsMgr
	enabled := m.opts.HTTPS
	m.mu.RUnlock()
	if !enabled || tm == nil || tm.Mode() == "off" {
		return nil
	}
	return tm.TLSConfig()
}

func (m *Manager) scheme() string {
	if m.IsHTTPS() {
		return "https"
	}
	return "http"
}

func (m *Manager) schemeLocked() string {
	if m.opts.HTTPS && m.tlsMgr != nil && m.tlsMgr.Mode() != "off" {
		return "https"
	}
	return "http"
}

// PrimaryURL returns the recommended LAN URL for clients.
func (m *Manager) PrimaryURL() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.urls) > 0 {
		return m.urls[0].URL
	}
	return fmt.Sprintf("%s://127.0.0.1:%d", m.schemeLocked(), m.port)
}

// HostLocalURL returns the loopback bootstrap URL that authorizes the local desktop or browser UI.
func (m *Manager) HostLocalURL() string {
	m.mu.RLock()
	port := m.port
	host := m.opts.Host
	scheme := m.schemeLocked()
	m.mu.RUnlock()
	localHost := "127.0.0.1"
	if host == "::1" {
		localHost = "::1"
	}
	base := scheme + "://" + net.JoinHostPort(localHost, strconv.Itoa(port))
	if m.enableHostAPI && m.hostToken != "" {
		return fmt.Sprintf("%s/?host_token=%s", base, m.hostToken)
	}
	return base + "/"
}

func (m *Manager) newConfiguredServer(opts Options, urls []AddressInfo, fw FirewallReport, tm *TLSManager, prev *Server) (*Server, error) {
	var store *MessageStore
	if prev != nil {
		store = prev.store
	}
	srv, err := NewServerWithStore(opts, store)
	if err != nil {
		return nil, err
	}
	srv.SetURLs(urls)
	srv.SetFirewallReport(fw)
	srv.SetDirPausedHook(m.IsDirPaused)
	srv.SetTLSHooks(func() (bool, bool, string) {
		if tm == nil || tm.Mode() == "off" {
			return false, false, ""
		}
		return true, len(tm.CACertPEM()) > 0, tm.FingerprintSHA256()
	}, func() []byte {
		if tm == nil || tm.Mode() == "off" {
			return nil
		}
		return tm.CACertPEM()
	})
	if m.enableHostAPI {
		srv.SetHostHooks(m.isHostAuthorized, m.IsPaused)
	}
	srv.SetInboxUploadHook(m.scheduleInboxCleanup)
	return srv, nil
}

func (m *Manager) diagnoseFirewall(host string, port int) FirewallReport {
	if isLoopbackHostAddr(host) {
		return FirewallReport{}
	}
	if m.actions.DiagnoseFirewall == nil {
		return FirewallReport{}
	}
	return m.actions.DiagnoseFirewall(m.exePath, port)
}

func (m *Manager) newHTTPServer() *http.Server {
	return &http.Server{
		Handler:           m.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		// Keep ReadTimeout and WriteTimeout disabled so GB-scale transfers and SSE never drop.
		ReadTimeout:  0,
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}
}

// Start binds the listener, starts the HTTP server, and returns the initial status.
func (m *Manager) Start(ctx context.Context) (HostStatus, error) {
	m.mu.Lock()
	if m.closed {
		lang := m.opts.EffectiveLanguage()
		m.mu.Unlock()
		return HostStatus{}, errors.New(i18n.T(lang, "server.err.manager_closed"))
	}
	m.baseCtx = ctx
	opts := m.opts
	m.mu.Unlock()

	res, err := ListenLANWithFallback(opts.Host, opts.Port, DefaultPortFallbackAttempts, m.enableHostAPI || opts.Host == DefaultHost)
	if err != nil {
		return HostStatus{}, err
	}
	order := make([]string, 0, len(res.Listeners))
	for _, bl := range res.Listeners {
		order = append(order, bl.IP)
	}
	tm, err := NewTLSManager(opts, order)
	if err != nil {
		res.Close()
		return HostStatus{}, err
	}
	urls := ApplyURLScheme(res.URLs, tm.Mode() != "off")
	fw := m.diagnoseFirewall(opts.Host, res.Port)

	srv, err := m.newConfiguredServer(opts, urls, fw, tm, nil)
	if err != nil {
		res.Close()
		return HostStatus{}, err
	}
	httpSrv := m.newHTTPServer()

	listenersMap := make(map[string]net.Listener, len(res.Listeners))
	for _, bl := range res.Listeners {
		listenersMap[bl.IP] = bl.Listener
	}

	m.mu.Lock()
	m.opts = srv.Options()
	m.tlsMgr = tm
	m.server = srv
	m.serverHandler = srv.Handler()
	m.httpSrv = httpSrv
	m.listeners = listenersMap
	m.boundOrder = order
	m.port = res.Port
	m.urls = urls
	m.fw = fw
	status := m.statusLocked()
	m.mu.Unlock()

	for _, bl := range res.Listeners {
		wrapped := newDynamicTLSListener(bl.Listener, m.activeTLSConfig)
		go func(l net.Listener) {
			_ = httpSrv.Serve(l)
		}(wrapped)
	}

	if m.updater != nil {
		m.updater.Start(ctx)
	}
	m.startInboxCleanupLoop()
	m.notifyStatusChanged(status)
	return status, nil
}

// Close gracefully stops the active HTTP server and disconnects SSE subscribers.
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	m.stopIdleTimerLocked()
	m.stopCleanupTimersLocked()
	updater := m.updater
	srv := m.server
	httpSrv := m.httpSrv
	listeners := m.listeners
	m.listeners = nil
	m.boundOrder = nil
	m.mu.Unlock()

	if updater != nil {
		updater.Close()
	}
	if srv != nil {
		srv.CloseHub()
	}
	for _, ln := range listeners {
		if ln != nil {
			_ = ln.Close()
		}
	}
	if httpSrv != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(ctx)
	}
}

// Status returns a snapshot of the current host status.
func (m *Manager) Status() HostStatus {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.statusLocked()
}

func (m *Manager) statusLocked() HostStatus {
	urls := make([]AddressInfo, len(m.urls))
	copy(urls, m.urls)
	scheme := m.schemeLocked()
	primary := fmt.Sprintf("%s://127.0.0.1:%d", scheme, m.port)
	if len(urls) > 0 {
		primary = urls[0].URL
	}
	tlsMode := "off"
	tlsFP := ""
	caAvail := false
	if m.tlsMgr != nil && m.opts.HTTPS {
		tlsMode = m.tlsMgr.Mode()
		tlsFP = m.tlsMgr.FingerprintSHA256()
		caAvail = len(m.tlsMgr.CACertPEM()) > 0
	}
	rootDir := m.opts.RootDir
	if m.opts.NoDirShare {
		rootDir = ""
	}
	return HostStatus{
		RootDir:             rootDir,
		Host:                m.opts.Host,
		Port:                m.port,
		InboxDir:            m.opts.InboxDir,
		InboxCleanupEnabled: !m.opts.InboxCleanupDisabled,
		InboxMaxMB:          m.opts.InboxMaxMB,
		InboxRetainDays:     m.opts.InboxRetainDays,
		PIN:                 m.opts.PIN,
		ReadOnly:            m.opts.ReadOnly,
		AllowDelete:         m.opts.AllowDelete,
		Persist:             m.opts.Persist,
		ShowSenderIP:        m.opts.ShowSenderIP,
		TrayIdleAutoPause:   !m.opts.TrayIdleAutoPauseDisabled,
		TrayIdleMinutes:     m.opts.TrayIdleMinutes,
		Title:               m.opts.Title,
		Language:            m.opts.EffectiveLanguage(),
		Version:             m.opts.Version,
		HTTPS:               m.opts.HTTPS && tlsMode != "off",
		TLSCertFile:         m.opts.TLSCertFile,
		TLSKeyFile:          m.opts.TLSKeyFile,
		TLSMode:             tlsMode,
		TLSFingerprint:      tlsFP,
		TLSCAAvailable:      caAvail,
		Paused:              m.paused,
		DirPaused:           m.dirPaused,
		NoDirShare:          m.opts.NoDirShare,
		URLs:                urls,
		PrimaryURL:          primary,
		BoundIPs:            append([]string(nil), m.boundOrder...),
		Firewall:            m.fw,
		CanPickFolder:       m.actions.PickFolder != nil,
		CanOpenFolder:       m.actions.OpenFolder != nil,
		CanAllowFW:          m.actions.AllowFirewall != nil,
		AutoUpdate:          !m.opts.AutoUpdateDisabled,
	}
}

// UpdateConfig validates and applies partial configuration updates without dropping connections when port is unchanged.
func (m *Manager) UpdateConfig(patch HostConfigPatch) (HostStatus, bool, error) {
	if patch.isLanguageOnly() {
		status, err := m.SetLanguage(*patch.Language)
		return status, false, err
	}

	m.mu.RLock()
	if m.closed {
		lang := m.opts.EffectiveLanguage()
		m.mu.RUnlock()
		return HostStatus{}, false, errors.New(i18n.T(lang, "server.err.manager_closed"))
	}
	next := m.opts
	next.DirPaused = m.dirPaused
	curPort := m.port
	curHost := m.opts.Host
	curURLs := append([]AddressInfo(nil), m.urls...)
	curFW := m.fw
	curSrv := m.server
	m.mu.RUnlock()

	if patch.RootDir != nil {
		next.RootDir = strings.TrimSpace(*patch.RootDir)
		next.NoDirShare = false
	}
	if patch.Host != nil {
		next.Host = strings.TrimSpace(*patch.Host)
	}
	if patch.Port != nil {
		next.Port = *patch.Port
	} else {
		next.Port = curPort
	}
	if patch.InboxDir != nil {
		next.InboxDir = *patch.InboxDir
	}
	if patch.InboxCleanupEnabled != nil {
		next.InboxCleanupDisabled = !*patch.InboxCleanupEnabled
	}
	if patch.InboxMaxMB != nil {
		if *patch.InboxMaxMB < MinInboxMaxMB || *patch.InboxMaxMB > MaxInboxMaxMB {
			return HostStatus{}, false, errors.New(i18n.T(next.EffectiveLanguage(), "server.err.inbox_max_mb_range", MinInboxMaxMB, MaxInboxMaxMB))
		}
		next.InboxMaxMB = *patch.InboxMaxMB
	}
	if patch.InboxRetainDays != nil {
		if *patch.InboxRetainDays < MinInboxRetainDays || *patch.InboxRetainDays > MaxInboxRetainDays {
			return HostStatus{}, false, errors.New(i18n.T(next.EffectiveLanguage(), "server.err.inbox_retain_days_range", MinInboxRetainDays, MaxInboxRetainDays))
		}
		next.InboxRetainDays = *patch.InboxRetainDays
	}
	if patch.PIN != nil {
		next.PIN = *patch.PIN
	}
	if patch.ReadOnly != nil {
		next.ReadOnly = *patch.ReadOnly
	}
	if patch.DirPaused != nil {
		next.DirPaused = *patch.DirPaused
	}
	if patch.NoDirShare != nil {
		next.NoDirShare = *patch.NoDirShare
	}
	if patch.AllowDelete != nil {
		next.AllowDelete = *patch.AllowDelete
	}
	if patch.Persist != nil {
		next.Persist = *patch.Persist
	}
	if patch.ShowSenderIP != nil {
		next.ShowSenderIP = *patch.ShowSenderIP
	}
	if patch.TrayIdleAutoPause != nil {
		next.TrayIdleAutoPauseDisabled = !*patch.TrayIdleAutoPause
	}
	if patch.TrayIdleMinutes != nil {
		if *patch.TrayIdleMinutes < MinTrayIdlePauseMinutes || *patch.TrayIdleMinutes > MaxTrayIdlePauseMinutes {
			return HostStatus{}, false, errors.New(i18n.T(next.EffectiveLanguage(), "server.err.idle_minutes_range", MinTrayIdlePauseMinutes, MaxTrayIdlePauseMinutes))
		}
		next.TrayIdleMinutes = *patch.TrayIdleMinutes
	}
	if patch.Language != nil {
		rawLang := strings.TrimSpace(*patch.Language)
		if rawLang == "" || strings.EqualFold(rawLang, "auto") {
			next.Language = ""
			if patch.Title == nil && i18n.IsDefaultTitle(next.Title) {
				next.Title = i18n.DefaultTitle(i18n.Resolve(""))
			}
		} else {
			norm, ok := i18n.Normalize(rawLang)
			if !ok {
				return HostStatus{}, false, errors.New(i18n.T(next.EffectiveLanguage(), "server.err.invalid_language", *patch.Language))
			}
			next.Language = norm
			if patch.Title == nil && i18n.IsDefaultTitle(next.Title) {
				next.Title = i18n.DefaultTitle(norm)
			}
		}
	}
	if patch.Title != nil {
		next.Title = *patch.Title
	}
	if patch.Host != nil {
		normHost, err := ValidateAndNormalizeBindHostForLang(next.Host, next.EffectiveLanguage())
		if err != nil {
			return HostStatus{}, false, err
		}
		next.Host = normHost
	}
	if patch.HTTPS != nil {
		next.HTTPS = *patch.HTTPS
	}
	if patch.TLSCertFile != nil {
		next.TLSCertFile = strings.TrimSpace(*patch.TLSCertFile)
	}
	if patch.TLSKeyFile != nil {
		next.TLSKeyFile = strings.TrimSpace(*patch.TLSKeyFile)
	}
	if patch.AutoUpdate != nil {
		next.AutoUpdateDisabled = !*patch.AutoUpdate
	}

	if err := next.Normalize(); err != nil {
		return HostStatus{}, false, err
	}

	m.mu.RLock()
	prevHTTPS := m.opts.HTTPS
	prevCert := m.opts.TLSCertFile
	prevKey := m.opts.TLSKeyFile
	curBoundOrder := append([]string(nil), m.boundOrder...)
	curTLSMgr := m.tlsMgr
	m.mu.RUnlock()

	tlsChanged := next.HTTPS != prevHTTPS || next.TLSCertFile != prevCert || next.TLSKeyFile != prevKey
	rebind := (patch.Port != nil && next.Port != curPort) || (patch.Host != nil && next.Host != curHost)

	if !rebind {
		next.Port = curPort
		nextTM := curTLSMgr
		if tlsChanged {
			var tErr error
			nextTM, tErr = NewTLSManager(next, curBoundOrder)
			if tErr != nil {
				return HostStatus{}, false, tErr
			}
		}
		nextURLs := ApplyURLScheme(curURLs, next.HTTPS && nextTM != nil && nextTM.Mode() != "off")
		srv, err := m.newConfiguredServer(next, nextURLs, curFW, nextTM, curSrv)
		if err != nil {
			return HostStatus{}, false, err
		}

		m.mu.Lock()
		oldSrv := m.server
		m.opts = srv.Options()
		m.tlsMgr = nextTM
		m.urls = nextURLs
		m.dirPaused = m.opts.DirPaused || m.opts.NoDirShare
		m.server = srv
		m.serverHandler = srv.Handler()
		m.lastActivity = m.nowLocked()
		m.rescheduleIdleTimerLocked()
		status := m.statusLocked()
		savedOpts := m.opts
		m.mu.Unlock()

		if oldSrv != nil {
			oldSrv.CloseHub()
		}
		if patch.AutoUpdate != nil && m.updater != nil {
			m.updater.SetEnabled(*patch.AutoUpdate)
		}
		if patch.InboxCleanupEnabled != nil || patch.InboxMaxMB != nil || patch.InboxRetainDays != nil {
			m.scheduleInboxCleanup()
		}
		if m.actions.OnConfigChanged != nil {
			m.actions.OnConfigChanged(savedOpts)
		}
		m.notifyStatusChanged(status)
		return status, false, nil
	}

	res, err := ListenLANWithFallback(next.Host, next.Port, DefaultPortFallbackAttempts, m.enableHostAPI || next.Host == DefaultHost)
	if err != nil {
		return HostStatus{}, false, err
	}
	newOrder := make([]string, 0, len(res.Listeners))
	for _, bl := range res.Listeners {
		newOrder = append(newOrder, bl.IP)
	}
	nextTM := curTLSMgr
	if tlsChanged || nextTM == nil || next.HTTPS {
		var tErr error
		nextTM, tErr = NewTLSManager(next, newOrder)
		if tErr != nil {
			res.Close()
			return HostStatus{}, false, tErr
		}
	}
	nextURLs := ApplyURLScheme(res.URLs, next.HTTPS && nextTM != nil && nextTM.Mode() != "off")
	fw := m.diagnoseFirewall(next.Host, res.Port)
	srv, err := m.newConfiguredServer(next, nextURLs, fw, nextTM, curSrv)
	if err != nil {
		res.Close()
		return HostStatus{}, false, err
	}
	newHTTPSrv := m.newHTTPServer()

	newListeners := make(map[string]net.Listener, len(res.Listeners))
	for _, bl := range res.Listeners {
		newListeners[bl.IP] = bl.Listener
	}

	m.mu.Lock()
	oldSrv := m.server
	oldHTTPSrv := m.httpSrv
	oldListeners := m.listeners
	m.opts = srv.Options()
	m.opts.Port = res.Port
	m.tlsMgr = nextTM
	m.dirPaused = m.opts.DirPaused || m.opts.NoDirShare
	m.server = srv
	m.serverHandler = srv.Handler()
	m.httpSrv = newHTTPSrv
	m.listeners = newListeners
	m.boundOrder = newOrder
	m.port = res.Port
	m.urls = nextURLs
	m.fw = fw
	m.lastActivity = m.nowLocked()
	m.rescheduleIdleTimerLocked()
	status := m.statusLocked()
	savedOpts := m.opts
	m.mu.Unlock()

	for _, bl := range res.Listeners {
		wrapped := newDynamicTLSListener(bl.Listener, m.activeTLSConfig)
		go func(l net.Listener) {
			_ = newHTTPSrv.Serve(l)
		}(wrapped)
	}

	// Delay old server shutdown briefly so the caller's HTTP response finishes cleanly.
	go func() {
		time.Sleep(250 * time.Millisecond)
		if oldSrv != nil {
			oldSrv.CloseHub()
		}
		for _, ln := range oldListeners {
			if ln != nil {
				_ = ln.Close()
			}
		}
		if oldHTTPSrv != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			_ = oldHTTPSrv.Shutdown(ctx)
		}
	}()

	if m.actions.OnConfigChanged != nil {
		m.actions.OnConfigChanged(savedOpts)
	}
	if patch.AutoUpdate != nil && m.updater != nil {
		m.updater.SetEnabled(*patch.AutoUpdate)
	}
	if patch.InboxCleanupEnabled != nil || patch.InboxMaxMB != nil || patch.InboxRetainDays != nil {
		m.scheduleInboxCleanup()
	}
	m.notifyStatusChanged(status)
	return status, true, nil
}

// SetLanguage updates the host language in-place without recreating the Server or dropping SSE clients.
func (m *Manager) SetLanguage(lang string) (HostStatus, error) {
	norm, ok := i18n.Normalize(lang)
	if !ok {
		return HostStatus{}, errors.New(i18n.T(m.effectiveLang(), "server.err.invalid_language", lang))
	}

	m.mu.Lock()
	if m.closed {
		curLang := m.opts.EffectiveLanguage()
		m.mu.Unlock()
		return HostStatus{}, errors.New(i18n.T(curLang, "server.err.manager_closed"))
	}
	m.opts.Language = norm
	if i18n.IsDefaultTitle(m.opts.Title) {
		m.opts.Title = i18n.DefaultTitle(norm)
	}
	srv := m.server
	tm := m.tlsMgr
	title := m.opts.Title
	if srv != nil {
		srv.SetLanguage(norm, title)
	}
	status := m.statusLocked()
	savedOpts := m.opts
	onConfigChanged := m.actions.OnConfigChanged
	m.mu.Unlock()

	if tm != nil {
		tm.SetLanguage(norm)
	}

	if srv != nil {
		srv.Broadcast("host.status", map[string]any{
			"paused":            status.Paused,
			"dirPaused":         status.DirPaused,
			"showSenderIP":      status.ShowSenderIP,
			"trayIdleAutoPause": status.TrayIdleAutoPause,
			"trayIdleMinutes":   status.TrayIdleMinutes,
			"language":          status.Language,
			"title":             status.Title,
			"customTitle":       !i18n.IsDefaultTitle(status.Title),
		})
	}
	if onConfigChanged != nil {
		onConfigChanged(savedOpts)
	}
	m.notifyStatusChanged(status)
	return status, nil
}

// SetPaused pauses or resumes non-loopback LAN traffic while keeping host controls online.
func (m *Manager) SetPaused(paused bool) HostStatus {
	m.mu.Lock()
	changed := m.paused != paused
	m.paused = paused
	if paused {
		m.stopIdleTimerLocked()
	} else {
		m.lastActivity = m.nowLocked()
		m.rescheduleIdleTimerLocked()
	}
	srv := m.server
	status := m.statusLocked()
	m.mu.Unlock()

	if changed && srv != nil {
		if paused {
			srv.NotifyPausedAndDisconnectRemote(status.DirPaused)
		} else {
			srv.Broadcast("host.status", map[string]any{
				"paused":            false,
				"dirPaused":         status.DirPaused,
				"trayIdleAutoPause": status.TrayIdleAutoPause,
				"trayIdleMinutes":   status.TrayIdleMinutes,
				"message":           i18n.T(status.Language, "server.msg.host_resumed"),
			})
		}
	}
	m.notifyStatusChanged(status)
	return status
}

// SetDirPaused independently pauses or resumes shared directory access without interrupting the live stream.
func (m *Manager) SetDirPaused(paused bool) HostStatus {
	m.mu.Lock()
	// When no directory is shared, resuming via the pause toggle must not expose
	// the private storage root; the user has to explicitly pick a folder first.
	if !paused && m.opts.NoDirShare {
		status := m.statusLocked()
		m.mu.Unlock()
		return status
	}
	changed := m.dirPaused != paused
	m.dirPaused = paused
	m.opts.DirPaused = paused
	srv := m.server
	status := m.statusLocked()
	savedOpts := m.opts
	m.mu.Unlock()

	if changed && srv != nil {
		srv.Broadcast("host.status", map[string]any{"paused": status.Paused, "dirPaused": status.DirPaused, "noDirShare": status.NoDirShare})
	}
	if changed && m.actions.OnConfigChanged != nil {
		m.actions.OnConfigChanged(savedOpts)
	}
	m.notifyStatusChanged(status)
	return status
}

// AccessLogs returns the current in-memory file access logs and cumulative per-path stats.
func (m *Manager) AccessLogs() AccessLogSnapshot {
	m.mu.RLock()
	srv := m.server
	m.mu.RUnlock()
	if srv == nil {
		return AccessLogSnapshot{Logs: []AccessLogEntry{}, Stats: map[string]FileAccessStats{}}
	}
	return srv.AccessLogSnapshot()
}

var allowedExternalURLs = map[string]bool{
	"https://lanbeam.bailicode.com/":                 true,
	"https://github.com/bailicode/lan-beam":          true,
	"https://github.com/bailicode/lan-beam/releases": true,
	"https://github.com/bailicode/lan-beam/issues":   true,
	"https://x.com/bailicode":                        true,
}

// ClearAccessLogs clears all in-memory file access logs and notifies host SSE clients.
func (m *Manager) ClearAccessLogs() {
	m.mu.RLock()
	srv := m.server
	m.mu.RUnlock()
	if srv != nil {
		srv.ClearAccessLogs()
	}
}

// TriggerHostUIAction pushes a UI action exclusively to authorized host clients.
func (m *Manager) TriggerHostUIAction(action string) {
	m.mu.RLock()
	srv := m.server
	m.mu.RUnlock()
	if srv != nil {
		srv.BroadcastHostUIAction(action)
	}
}

// NetworkAssessment returns the local-only network environment classification and guard prompt state.
func (m *Manager) NetworkAssessment() NetworkAssessment {
	m.mu.RLock()
	decisions := make(map[string]string, len(m.opts.NetworkDecisions))
	for k, v := range m.opts.NetworkDecisions {
		decisions[k] = v
	}
	hardened := m.opts.PIN != "" && m.opts.HTTPS
	m.mu.RUnlock()
	return networkDetectorFn(decisions, hardened)
}

// SetNetworkDecision remembers or clears the guard choice for a local network fingerprint.
func (m *Manager) SetNetworkDecision(fingerprint, decision string) (NetworkAssessment, bool, error) {
	fp := strings.ToLower(strings.TrimSpace(fingerprint))
	if !fpKeyRe.MatchString(fp) {
		return NetworkAssessment{}, false, errors.New("invalid network fingerprint")
	}
	norm := NormalizeNetworkDecision(decision)
	if decision != "" && norm == "" {
		return NetworkAssessment{}, false, errors.New("invalid network decision")
	}
	m.mu.Lock()
	if m.closed {
		lang := m.opts.EffectiveLanguage()
		m.mu.Unlock()
		return NetworkAssessment{}, false, errors.New(i18n.T(lang, "server.err.manager_closed"))
	}
	changed := false
	if norm == "" {
		if _, ok := m.opts.NetworkDecisions[fp]; ok {
			delete(m.opts.NetworkDecisions, fp)
			changed = true
		}
	} else {
		if m.opts.NetworkDecisions == nil {
			m.opts.NetworkDecisions = make(map[string]string)
		}
		if m.opts.NetworkDecisions[fp] != norm {
			m.opts.NetworkDecisions[fp] = norm
			changed = true
		}
	}
	decisions := make(map[string]string, len(m.opts.NetworkDecisions))
	for k, v := range m.opts.NetworkDecisions {
		decisions[k] = v
	}
	hardened := m.opts.PIN != "" && m.opts.HTTPS
	savedOpts := m.opts
	cb := m.actions.OnConfigChanged
	m.mu.Unlock()
	if changed && cb != nil {
		cb(savedOpts)
	}
	return networkDetectorFn(decisions, hardened), changed, nil
}

// RefreshNetwork re-scans LAN interfaces, syncs bound private LAN listeners in "lan" mode, and refreshes firewall rules.
func (m *Manager) RefreshNetwork() HostStatus {
	m.mu.RLock()
	host := m.opts.Host
	port := m.port
	httpSrv := m.httpSrv
	closed := m.closed
	existing := make(map[string]net.Listener, len(m.listeners))
	for ip, ln := range m.listeners {
		existing[ip] = ln
	}
	m.mu.RUnlock()

	discovered := DiscoverLANAddresses(port)

	if !closed && httpSrv != nil && host == DefaultHost && port > 0 {
		reqIPs, optIPs, err := bindTargetsForHost(host, true, discovered)
		if err == nil {
			desired := make(map[string]bool, len(reqIPs)+len(optIPs))
			for _, ip := range reqIPs {
				desired[ip] = true
			}
			for _, ip := range optIPs {
				desired[ip] = true
			}

			var toClose []net.Listener
			m.mu.Lock()
			if !m.closed && m.httpSrv == httpSrv && m.port == port {
				for ip, ln := range m.listeners {
					parsed := net.ParseIP(ip)
					if parsed != nil && parsed.IsLoopback() {
						continue
					}
					if !desired[ip] {
						delete(m.listeners, ip)
						toClose = append(toClose, ln)
					}
				}
			}
			m.mu.Unlock()
			for _, ln := range toClose {
				if ln != nil {
					_ = ln.Close()
				}
			}

			for _, ip := range optIPs {
				if _, ok := existing[ip]; ok {
					continue
				}
				ln, _, bErr := listenSingleIP(ip, port)
				if bErr != nil {
					continue
				}
				attached := false
				m.mu.Lock()
				if !m.closed && m.httpSrv == httpSrv && m.port == port {
					if m.listeners == nil {
						m.listeners = make(map[string]net.Listener)
					}
					if _, dup := m.listeners[ip]; !dup {
						m.listeners[ip] = ln
						attached = true
					}
				}
				m.mu.Unlock()
				if attached {
					wrapped := newDynamicTLSListener(ln, m.activeTLSConfig)
					go func(l net.Listener) {
						_ = httpSrv.Serve(l)
					}(wrapped)
				} else {
					_ = ln.Close()
				}
			}
		}
	}

	fw := m.diagnoseFirewall(host, port)

	m.mu.Lock()
	activeBound := make([]BoundListener, 0, len(m.listeners))
	order := make([]string, 0, len(m.listeners))
	for ip, ln := range m.listeners {
		activeBound = append(activeBound, BoundListener{IP: ip, Listener: ln})
		order = append(order, ip)
	}
	urls := buildBoundAddressInfos(activeBound, port, discovered)
	tm := m.tlsMgr
	httpsOn := m.opts.HTTPS && tm != nil && tm.Mode() != "off"
	if httpsOn {
		_ = tm.RefreshIPs(order)
	}
	urls = ApplyURLScheme(urls, httpsOn)
	m.boundOrder = order
	m.urls = urls
	m.fw = fw
	srv := m.server
	status := m.statusLocked()
	m.mu.Unlock()

	if srv != nil {
		srv.SetURLs(urls)
		srv.SetFirewallReport(fw)
	}
	m.notifyStatusChanged(status)
	return status
}

// AllowFirewall invokes the platform firewall allow action and refreshes the firewall report.
func (m *Manager) AllowFirewall() (HostStatus, error) {
	m.mu.RLock()
	host := m.opts.Host
	port := m.port
	fw := m.fw
	exePath := m.exePath
	allowFn := m.actions.AllowFirewall
	lang := m.opts.EffectiveLanguage()
	m.mu.RUnlock()

	if allowFn == nil {
		return m.Status(), errors.New(i18n.T(lang, "firewall.err.unsupported"))
	}
	if err := allowFn(exePath, port, fw); err != nil {
		return m.Status(), err
	}
	nextFW := m.diagnoseFirewall(host, port)
	m.mu.Lock()
	m.fw = nextFW
	srv := m.server
	status := m.statusLocked()
	m.mu.Unlock()

	if srv != nil {
		srv.SetFirewallReport(nextFW)
	}
	m.notifyStatusChanged(status)
	return status, nil
}

var (
	pausedLogoOnce sync.Once
	pausedLogoSVG  string
)

func embeddedLogoSVG() string {
	pausedLogoOnce.Do(func() {
		if data, err := webFS.ReadFile("web/logo.svg"); err == nil {
			pausedLogoSVG = string(data)
		}
	})
	return pausedLogoSVG
}

func writePausedJSON(w http.ResponseWriter, r *http.Request, hostLang string) {
	reqLang := resolveRequestLang(r, hostLang)
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{
		"error":  i18n.T(reqLang, "server.msg.host_paused"),
		"code":   "HOST_PAUSED",
		"paused": true,
	})
}

func shouldServePausedHTML(r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if strings.HasPrefix(r.URL.Path, "/api/") {
		return false
	}
	accept := strings.ToLower(r.Header.Get("Accept"))
	if strings.Contains(accept, "application/json") && !strings.Contains(accept, "text/html") {
		return false
	}
	return true
}

type pausedLangPack struct {
	Title       string `json:"title"`
	PageTitle   string `json:"pageTitle"`
	Badge       string `json:"badge"`
	Desc        string `json:"desc"`
	Waiting     string `json:"waiting"`
	RetryBtn    string `json:"retryBtn"`
	Resumed     string `json:"resumed"`
	StillPaused string `json:"stillPaused"`
	Unreachable string `json:"unreachable"`
}

func buildPausedLangPacks(title string) map[string]pausedLangPack {
	packs := make(map[string]pausedLangPack, len(i18n.Supported))
	for _, code := range i18n.Supported {
		t := i18n.ResolveTitle(title, code)
		packs[code] = pausedLangPack{
			Title:       t,
			PageTitle:   i18n.T(code, "server.paused.page_title", t),
			Badge:       i18n.T(code, "server.paused.badge"),
			Desc:        i18n.T(code, "server.paused.desc"),
			Waiting:     i18n.T(code, "server.paused.waiting"),
			RetryBtn:    i18n.T(code, "server.paused.retry_btn"),
			Resumed:     i18n.T(code, "server.paused.resumed"),
			StillPaused: i18n.T(code, "server.paused.still_paused"),
			Unreachable: i18n.T(code, "server.paused.unreachable"),
		}
	}
	return packs
}

func writePausedHTML(w http.ResponseWriter, r *http.Request, title, hostLang string) {
	lang := resolveRequestLang(r, hostLang)
	packs := buildPausedLangPacks(title)
	cur := packs[lang]
	if cur.Badge == "" {
		lang = i18n.LangEN
		cur = packs[lang]
	}

	hasReqLang := false
	if r != nil {
		if qLang := strings.TrimSpace(r.URL.Query().Get("lang")); qLang != "" {
			if _, ok := i18n.Normalize(qLang); ok {
				hasReqLang = true
			}
		}
		if !hasReqLang && strings.TrimSpace(r.Header.Get("Accept-Language")) != "" {
			hasReqLang = true
		}
	}

	// Go's encoding/json escapes '<', '>', '&' as \u003c/\u003e/\u0026 so inline script injection is impossible.
	packsJSON, _ := json.Marshal(packs)
	initialLangJSON, _ := json.Marshal(lang)

	escapedTitle := html.EscapeString(cur.Title)
	escapedPageTitle := html.EscapeString(cur.PageTitle)
	escapedBadge := html.EscapeString(cur.Badge)
	escapedDesc := html.EscapeString(cur.Desc)
	escapedWaiting := html.EscapeString(cur.Waiting)
	escapedRetryBtn := html.EscapeString(cur.RetryBtn)

	langBtnClass := func(code string) string {
		if code == lang {
			return "lang-btn active"
		}
		return "lang-btn"
	}
	langBtnPressed := func(code string) string {
		if code == lang {
			return "true"
		}
		return "false"
	}

	logo := embeddedLogoSVG()
	logoBlock := ""
	faviconTag := ""
	if logo != "" {
		logoBlock = `<div class="logo-wrap" aria-hidden="true">` + logo + `</div>`
		faviconTag = `<link rel="icon" type="image/svg+xml" href="data:image/svg+xml,` + url.PathEscape(logo) + `" />`
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Retry-After", "3")
	w.WriteHeader(http.StatusServiceUnavailable)
	if r.Method == http.MethodHead {
		return
	}

	page := fmt.Sprintf(`<!DOCTYPE html>
<html lang="%s">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover" />
  <title>%s</title>
  %s
  <style>
    :root {
      color-scheme: light;
      --bg: #EFF3F1;
      --surface: #F7FAF8;
      --border: rgba(30, 42, 43, 0.24);
      --text: #1E2A2B;
      --text-muted: #4E5F60;
      --primary: #1F5E63;
      --action-bg: #1F5E63;
      --action-bg-hover: #184B4F;
      --action-fg: #F7FAF8;
      --warning: #825718;
      --warning-soft: rgba(130, 87, 24, 0.11);
      --shadow-sm: 0 2px 10px rgba(30, 42, 43, 0.08);
      --shadow-md: 0 14px 36px -14px rgba(30, 42, 43, 0.18);
      --font: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", "Hiragino Kaku Gothic ProN", "Yu Gothic UI", "Meiryo", sans-serif;
    }
    :root:lang(ja) {
      --font: -apple-system, BlinkMacSystemFont, "Hiragino Kaku Gothic ProN", "Hiragino Sans", "Yu Gothic UI", "Meiryo", "Segoe UI", sans-serif;
    }
    @media (prefers-color-scheme: dark) {
      :root {
        color-scheme: dark;
        --bg: #0E1414;
        --surface: #171E1E;
        --border: rgba(244, 238, 228, 0.26);
        --text: #F4EEE4;
        --text-muted: #A5B5B4;
        --primary: #74CBD2;
        --action-bg: #74CBD2;
        --action-bg-hover: #92DBE0;
        --action-fg: #071615;
        --warning: #E0AE5D;
        --warning-soft: rgba(224, 174, 93, 0.14);
        --shadow-sm: 0 2px 12px rgba(5, 2, 10, 0.36);
        --shadow-md: 0 18px 42px -14px rgba(4, 2, 8, 0.62);
      }
      .logo-wrap { border-radius: 13px; box-shadow: inset 0 0 0 1px rgba(244, 238, 228, 0.16); }
    }
    *, *::before, *::after { box-sizing: border-box; }
    @media (prefers-reduced-motion: reduce) {
      *, *::before, *::after {
        animation-duration: 0.01ms !important;
        animation-iteration-count: 1 !important;
        transition-duration: 0.01ms !important;
      }
    }
    html, body {
      margin: 0;
      padding: 0;
      min-height: 100%%;
      background: var(--bg);
      color: var(--text);
      font-family: var(--font);
      font-size: 14px;
      line-height: 1.5;
      -webkit-font-smoothing: antialiased;
    }
    button:focus-visible {
      outline: 2px solid var(--primary);
      outline-offset: 2px;
    }
    .lang-switcher {
      position: fixed;
      top: 14px;
      right: 16px;
      display: inline-flex;
      align-items: center;
      gap: 2px;
      padding: 3px;
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 999px;
      box-shadow: 0 2px 8px rgba(22, 24, 29, 0.08);
      z-index: 10;
    }
    .lang-btn {
      border: none;
      background: transparent;
      color: var(--text-muted);
      font-family: inherit;
      font-size: 12px;
      font-weight: 500;
      padding: 4px 9px;
      border-radius: 999px;
      cursor: pointer;
      transition: background 0.14s, color 0.14s;
    }
    .lang-btn:hover { color: var(--text); }
    .lang-btn.active {
      background: var(--action-bg);
      color: var(--action-fg);
    }
    .screen {
      min-height: 100dvh;
      display: flex;
      align-items: center;
      justify-content: center;
      padding: 56px 20px 20px;
    }
    .card {
      width: 100%%;
      max-width: 390px;
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 12px;
      padding: 32px 28px;
      box-shadow: var(--shadow-md);
      text-align: center;
    }
    .logo-wrap {
      width: 56px;
      height: 56px;
      margin: 0 auto 14px;
      border-radius: 13px;
      overflow: hidden;
    }
    .logo-wrap svg {
      display: block;
      width: 100%%;
      height: 100%%;
    }
    .badge {
      display: inline-flex;
      align-items: center;
      gap: 7px;
      padding: 3px 11px;
      border-radius: 999px;
      background: var(--warning-soft);
      color: var(--warning);
      font-size: 12px;
      font-weight: 600;
      margin-bottom: 12px;
    }
    .dot {
      width: 7px;
      height: 7px;
      border-radius: 50%%;
      background: var(--warning);
    }
    h1 {
      margin: 0 0 8px;
      font-size: 19px;
      font-weight: 630;
      letter-spacing: -0.02em;
    }
    .desc {
      margin: 0 0 14px;
      color: var(--text-muted);
      font-size: 13px;
    }
    .status {
      margin: 0 0 20px;
      font-size: 12.5px;
      color: var(--text-muted);
    }
    .btn {
      width: 100%%;
      padding: 9px 14px;
      border-radius: 7px;
      border: 1px solid var(--action-bg);
      background: var(--action-bg);
      color: var(--action-fg);
      font-family: inherit;
      font-size: 14px;
      font-weight: 500;
      cursor: pointer;
      transition: background 0.14s, border-color 0.14s;
    }
    .btn:hover:not(:disabled) {
      background: var(--action-bg-hover);
      border-color: var(--action-bg-hover);
    }
    .btn:disabled { opacity: 0.55; cursor: not-allowed; }
  </style>
</head>
<body oncontextmenu="return false">
  <nav class="lang-switcher" aria-label="Language">
    <button type="button" class="%s" data-lang="zh-CN" aria-pressed="%s">中文</button>
    <button type="button" class="%s" data-lang="ja" aria-pressed="%s">日本語</button>
    <button type="button" class="%s" data-lang="en" aria-pressed="%s">EN</button>
  </nav>
  <main class="screen">
    <section class="card" role="status" aria-live="polite">
      %s
      <div class="badge"><span class="dot"></span><span id="badge-text">%s</span></div>
      <h1 id="page-heading">%s</h1>
      <p id="desc-text" class="desc">%s</p>
      <p id="status-text" class="status">%s</p>
      <button id="retry-btn" type="button" class="btn">%s</button>
    </section>
  </main>
  <script>
    (function () {
      var PACKS = %s;
      var SERVER_LANG = %s;
      var HAS_REQ_LANG = %t;
      var STORAGE_KEY = 'lanbeam_lang';
      var badgeEl = document.getElementById('badge-text');
      var headingEl = document.getElementById('page-heading');
      var descEl = document.getElementById('desc-text');
      var statusEl = document.getElementById('status-text');
      var btn = document.getElementById('retry-btn');
      var langBtns = document.querySelectorAll('.lang-btn');
      var curLang = SERVER_LANG;
      var statusMode = 'waiting';
      var lastCheckTime = '';
      var checking = false;

      function normLang(raw) {
        if (!raw) return '';
        var s = String(raw).trim().toLowerCase().replace(/_/g, '-');
        if (s === 'zh' || s.indexOf('zh-') === 0) return 'zh-CN';
        if (s === 'ja' || s === 'jp' || s.indexOf('ja-') === 0) return 'ja';
        if (s === 'en' || s.indexOf('en-') === 0) return 'en';
        return '';
      }

      function readStoredLang() {
        try { return normLang(localStorage.getItem(STORAGE_KEY)); } catch (e) { return ''; }
      }

      function saveStoredLang(code) {
        try { localStorage.setItem(STORAGE_KEY, code); } catch (e) {}
      }

      function readQueryLang() {
        try {
          var params = new URLSearchParams(window.location.search);
          return normLang(params.get('lang'));
        } catch (e) {
          return '';
        }
      }

      function renderStatus() {
        var pack = PACKS[curLang] || PACKS['en'];
        if (statusMode === 'resumed') {
          statusEl.textContent = pack.resumed;
        } else if (statusMode === 'still_paused') {
          statusEl.textContent = pack.stillPaused.replace('%%s', lastCheckTime);
        } else if (statusMode === 'unreachable') {
          statusEl.textContent = pack.unreachable.replace('%%s', lastCheckTime);
        } else {
          statusEl.textContent = pack.waiting;
        }
      }

      function applyLang(code, persist) {
        var next = PACKS[code] ? code : 'en';
        curLang = next;
        if (persist) saveStoredLang(next);
        var pack = PACKS[next];
        document.documentElement.lang = next;
        document.title = pack.pageTitle;
        badgeEl.textContent = pack.badge;
        headingEl.textContent = pack.title;
        descEl.textContent = pack.desc;
        btn.textContent = pack.retryBtn;
        renderStatus();
        for (var i = 0; i < langBtns.length; i++) {
          var active = langBtns[i].getAttribute('data-lang') === next;
          langBtns[i].classList.toggle('active', active);
          langBtns[i].setAttribute('aria-pressed', active ? 'true' : 'false');
        }
      }

      function fmtTime() {
        var d = new Date();
        var pad = function (n) { return String(n).padStart(2, '0'); };
        return pad(d.getHours()) + ':' + pad(d.getMinutes()) + ':' + pad(d.getSeconds());
      }

      function check(manual) {
        if (checking) return;
        checking = true;
        if (manual) btn.disabled = true;
        fetch('/api/info', { cache: 'no-store' })
          .then(function (res) {
            if (!res.ok) return null;
            return res.json();
          })
          .then(function (data) {
            if (data && data.paused === false) {
              statusMode = 'resumed';
              renderStatus();
              window.location.reload();
              return;
            }
            if (manual) {
              statusMode = 'still_paused';
              lastCheckTime = fmtTime();
              renderStatus();
            }
          })
          .catch(function () {
            if (manual) {
              statusMode = 'unreachable';
              lastCheckTime = fmtTime();
              renderStatus();
            }
          })
          .finally(function () {
            checking = false;
            if (manual) btn.disabled = false;
          });
      }

      for (var i = 0; i < langBtns.length; i++) {
        langBtns[i].addEventListener('click', function () {
          applyLang(this.getAttribute('data-lang'), true);
        });
      }

      var initialLang = readQueryLang() || readStoredLang() || (!HAS_REQ_LANG ? normLang(navigator.language) : '') || SERVER_LANG;
      if (initialLang && initialLang !== curLang) {
        applyLang(initialLang, false);
      }

      btn.addEventListener('click', function () { check(true); });
      document.addEventListener('visibilitychange', function () {
        if (document.visibilityState === 'visible') check(false);
      });
      setInterval(function () { check(false); }, 3000);
    })();
  </script>
</body>
</html>`,
		html.EscapeString(lang),
		escapedPageTitle,
		faviconTag,
		langBtnClass(i18n.LangZH), langBtnPressed(i18n.LangZH),
		langBtnClass(i18n.LangJA), langBtnPressed(i18n.LangJA),
		langBtnClass(i18n.LangEN), langBtnPressed(i18n.LangEN),
		logoBlock,
		escapedBadge,
		escapedTitle,
		escapedDesc,
		escapedWaiting,
		escapedRetryBtn,
		string(packsJSON),
		string(initialLangJSON),
		hasReqLang,
	)

	_, _ = io.WriteString(w, page)
}

// Handler returns the root HTTP handler enforcing LAN-only access, host token isolation, and pause semantics.
func (m *Manager) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !IsAllowedLANClientRequest(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden: LAN access only")
			return
		}
		if m.enableHostAPI && r.Method == http.MethodGet && r.URL.Path == "/" {
			if tok := r.URL.Query().Get("host_token"); tok != "" {
				if isLoopbackRequest(r) && m.isValidToken(tok) {
					http.SetCookie(w, &http.Cookie{
						Name:     hostCookieName,
						Value:    m.hostToken,
						Path:     "/",
						HttpOnly: true,
						Secure:   r.TLS != nil,
						SameSite: http.SameSiteStrictMode,
						MaxAge:   86400 * 30,
					})
					target := "/"
					if r.URL.Query().Get("open") == "about" {
						target = "/#about"
					}
					http.Redirect(w, r, target, http.StatusFound)
					return
				}
			}
		}

		if strings.HasPrefix(r.URL.Path, "/api/host/") {
			if !m.isHostAuthorized(r) {
				writeJSONError(w, http.StatusForbidden, "host management requires authorized loopback session")
				return
			}
			if isTrackableActivityRequest(r) {
				finish := m.beginActivity()
				defer finish()
			}
			m.handleHostAPI(w, r)
			return
		}

		m.mu.RLock()
		paused := m.paused
		title := m.opts.Title
		version := m.opts.Version
		lang := m.opts.EffectiveLanguage()
		h := m.serverHandler
		m.mu.RUnlock()

		if paused && !isLoopbackRequest(r) {
			if r.Method == http.MethodGet && r.URL.Path == "/api/info" {
				reqLang := resolveRequestLang(r, lang)
				w.Header().Set("Cache-Control", "no-store")
				writeJSON(w, http.StatusOK, map[string]any{
					"title":    title,
					"language": lang,
					"version":  version,
					"paused":   true,
					"message":  i18n.T(reqLang, "server.msg.host_paused"),
				})
				return
			}
			if shouldServePausedHTML(r) {
				writePausedHTML(w, r, title, lang)
				return
			}
			writePausedJSON(w, r, lang)
			return
		}
		if h == nil {
			writeJSONError(w, http.StatusServiceUnavailable, i18n.T(lang, "server.err.not_ready"))
			return
		}
		if isTrackableActivityRequest(r) {
			finish := m.beginActivity()
			defer finish()
		}
		h.ServeHTTP(w, r)
	})
}

func (m *Manager) handleHostAPI(w http.ResponseWriter, r *http.Request) {
	switch {
	case r.Method == http.MethodGet && r.URL.Path == "/api/host/status":
		writeJSON(w, http.StatusOK, m.Status())

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/config":
		var patch HostConfigPatch
		if err := json.NewDecoder(r.Body).Decode(&patch); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		prevHTTPS := m.IsHTTPS()
		status, portChanged, err := m.UpdateConfig(patch)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		schemeChanged := status.HTTPS != prevHTTPS
		if schemeChanged || portChanged {
			w.Header().Set("Connection", "close")
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status":        status,
			"portChanged":   portChanged,
			"schemeChanged": schemeChanged,
			"bootstrapUrl":  m.HostLocalURL(),
		})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/language":
		var req struct {
			Language string `json:"language"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		status, err := m.SetLanguage(req.Language)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": status,
		})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/pause":
		var req struct {
			Paused bool `json:"paused"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": m.SetPaused(req.Paused),
		})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/dir-pause":
		var req struct {
			Paused bool `json:"paused"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": m.SetDirPaused(req.Paused),
		})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/tray-idle":
		var req struct {
			Enabled *bool `json:"enabled"`
			Minutes *int  `json:"minutes"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		enabled := m.Status().TrayIdleAutoPause
		if req.Enabled != nil {
			enabled = *req.Enabled
		}
		mins := 0
		if req.Minutes != nil {
			if *req.Minutes < MinTrayIdlePauseMinutes || *req.Minutes > MaxTrayIdlePauseMinutes {
				writeJSONError(w, http.StatusBadRequest, i18n.T(m.effectiveLang(), "server.err.idle_minutes_range", MinTrayIdlePauseMinutes, MaxTrayIdlePauseMinutes))
				return
			}
			mins = *req.Minutes
		}
		status, err := m.SetTrayIdleAutoPause(enabled, mins)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"status": status,
		})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/pick-folder":
		var req struct {
			Apply bool `json:"apply"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if m.actions.PickFolder == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.pick_folder_unsupported"))
			return
		}
		m.mu.RLock()
		curDir := m.opts.RootDir
		m.mu.RUnlock()
		picked, err := m.actions.PickFolder(curDir)
		if err != nil {
			if errors.Is(err, context.Canceled) ||
				strings.Contains(strings.ToLower(err.Error()), "cancel") ||
				strings.Contains(err.Error(), "取消") ||
				strings.Contains(err.Error(), "キャンセル") {
				writeJSON(w, http.StatusOK, map[string]any{"canceled": true})
				return
			}
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		resp := map[string]any{
			"canceled": false,
			"path":     picked,
		}
		if req.Apply && strings.TrimSpace(picked) != "" {
			off, unset := false, false
			status, _, err := m.UpdateConfig(HostConfigPatch{RootDir: &picked, NoDirShare: &off, DirPaused: &unset})
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			resp["status"] = status
		}
		writeJSON(w, http.StatusOK, resp)

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/upload-folder":
		if m.server == nil {
			writeJSONError(w, http.StatusServiceUnavailable, i18n.T(m.effectiveLang(), "server.err.not_ready"))
			return
		}
		m.server.handleHostUploadFolder(w, r)

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/open-folder":
		if m.actions.OpenFolder == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.open_folder_unsupported"))
			return
		}
		var req struct {
			Path string `json:"path"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		openDir := ""
		if target := strings.TrimSpace(req.Path); target != "" {
			if m.server == nil {
				writeJSONError(w, http.StatusServiceUnavailable, i18n.T(m.effectiveLang(), "server.err.not_ready"))
				return
			}
			abs, cleanRel, err := SafeResolve(m.opts.StorageRoot, target)
			if err != nil || (!m.server.isStreamAccessiblePath(cleanRel) && !m.server.isActiveStreamFolderChild(cleanRel)) {
				writeJSONErrorCode(w, http.StatusForbidden, "STREAM_PATH_FORBIDDEN", "stream folder not accessible")
				return
			}
			if info, statErr := os.Stat(abs); statErr != nil || !info.IsDir() {
				writeJSONError(w, http.StatusNotFound, "folder not found")
				return
			}
			openDir = abs
		} else {
			m.mu.RLock()
			openDir = m.opts.RootDir
			noDirShare := m.opts.NoDirShare
			m.mu.RUnlock()
			if noDirShare {
				writeJSONError(w, http.StatusBadRequest, "no shared directory")
				return
			}
		}
		if err := m.actions.OpenFolder(openDir); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": openDir})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/open-browser":
		if m.actions.OpenInBrowser == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.open_browser_unsupported"))
			return
		}
		if err := m.actions.OpenInBrowser(m.HostLocalURL()); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/open-external":
		var req struct {
			URL string `json:"url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		target := strings.TrimSpace(req.URL)
		if !allowedExternalURLs[target] {
			writeJSONError(w, http.StatusBadRequest, "url not in allowlist")
			return
		}
		if m.actions.OpenInBrowser == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.open_browser_unsupported"))
			return
		}
		if err := m.actions.OpenInBrowser(target); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/firewall/allow":
		status, err := m.AllowFirewall()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": status})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/refresh-network":
		writeJSON(w, http.StatusOK, map[string]any{"status": m.RefreshNetwork()})

	case r.Method == http.MethodGet && r.URL.Path == "/api/host/network":
		writeJSON(w, http.StatusOK, m.NetworkAssessment())

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/network/decision":
		var req struct {
			Fingerprint string `json:"fingerprint"`
			Decision    string `json:"decision"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		assess, _, err := m.SetNetworkDecision(req.Fingerprint, req.Decision)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, assess)

	case r.Method == http.MethodGet && r.URL.Path == "/api/host/inbox-cleanup":
		writeJSON(w, http.StatusOK, m.InboxCleanupStatus())

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/inbox-cleanup/run":
		var req struct {
			Force bool `json:"force"`
		}
		if r.Body != nil && r.ContentLength != 0 {
			if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
				writeJSONError(w, http.StatusBadRequest, "invalid json body")
				return
			}
		}
		if req.Force {
			writeJSON(w, http.StatusOK, m.ClearInboxNow())
		} else {
			writeJSON(w, http.StatusOK, m.RunInboxCleanup())
		}

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/open-inbox":
		if m.actions.OpenFolder == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.open_folder_unsupported"))
			return
		}
		inboxDir, err := m.inboxDir()
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := os.MkdirAll(inboxDir, 0o755); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		if err := m.actions.OpenFolder(inboxDir); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "path": inboxDir})

	case r.Method == http.MethodGet && r.URL.Path == "/api/host/access-logs":
		writeJSON(w, http.StatusOK, m.AccessLogs())

	case r.Method == http.MethodDelete && r.URL.Path == "/api/host/access-logs":
		m.ClearAccessLogs()
		writeJSON(w, http.StatusOK, map[string]any{"cleared": true})

	case r.Method == http.MethodGet && r.URL.Path == "/api/host/update/status":
		if m.updater == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.update_unavailable"))
			return
		}
		writeJSON(w, http.StatusOK, m.updater.State())

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/update/check":
		if m.updater == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.update_unavailable"))
			return
		}
		writeJSON(w, http.StatusOK, m.updater.Check(r.Context(), true))

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/update/download":
		if m.updater == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.update_unavailable"))
			return
		}
		baseCtx := m.baseCtx
		if baseCtx == nil {
			baseCtx = context.Background()
		}
		st, err := m.updater.StartDownload(baseCtx)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, st)

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/update/install":
		if m.updater == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.update_unavailable"))
			return
		}
		req, err := m.updater.PreparedInstallRequest()
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if m.actions.InstallUpdate == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.install_update_unsupported"))
			return
		}
		st := m.updater.MarkInstalling()
		installFn := m.actions.InstallUpdate
		go func() {
			time.Sleep(150 * time.Millisecond)
			_ = installFn(req)
		}()
		writeJSON(w, http.StatusOK, st)

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/update/skip":
		if m.updater == nil {
			writeJSONError(w, http.StatusNotImplemented, i18n.T(m.effectiveLang(), "server.err.update_unavailable"))
			return
		}
		var req struct {
			Version string `json:"version"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		writeJSON(w, http.StatusOK, m.updater.SkipVersion(req.Version))

	default:
		writeJSONError(w, http.StatusNotFound, "host endpoint not found")
	}
}
