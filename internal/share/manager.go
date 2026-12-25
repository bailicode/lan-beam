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
	RootDir           *string `json:"rootDir,omitempty"`
	Host              *string `json:"host,omitempty"`
	Port              *int    `json:"port,omitempty"`
	InboxDir          *string `json:"inboxDir,omitempty"`
	PIN               *string `json:"pin,omitempty"`
	ReadOnly          *bool   `json:"readOnly,omitempty"`
	DirPaused         *bool   `json:"dirPaused,omitempty"`
	AllowDelete       *bool   `json:"allowDelete,omitempty"`
	Persist           *bool   `json:"persist,omitempty"`
	TrayIdleAutoPause *bool   `json:"trayIdleAutoPause,omitempty"`
	TrayIdleMinutes   *int    `json:"trayIdleMinutes,omitempty"`
	Title             *string `json:"title,omitempty"`
	HTTPS             *bool   `json:"https,omitempty"`
	TLSCertFile       *string `json:"tlsCertFile,omitempty"`
	TLSKeyFile        *string `json:"tlsKeyFile,omitempty"`
	AutoUpdate        *bool   `json:"autoUpdate,omitempty"`
}

// HostStatus summarizes the live server state exposed only to the authorized local host UI.
type HostStatus struct {
	RootDir           string         `json:"rootDir"`
	Host              string         `json:"host"`
	Port              int            `json:"port"`
	InboxDir          string         `json:"inboxDir"`
	PIN               string         `json:"pin"`
	ReadOnly          bool           `json:"readOnly"`
	AllowDelete       bool           `json:"allowDelete"`
	Persist           bool           `json:"persist"`
	TrayIdleAutoPause bool           `json:"trayIdleAutoPause"`
	TrayIdleMinutes   int            `json:"trayIdleMinutes"`
	Title             string         `json:"title"`
	Version           string         `json:"version"`
	HTTPS             bool           `json:"https"`
	TLSCertFile       string         `json:"tlsCertFile,omitempty"`
	TLSKeyFile        string         `json:"tlsKeyFile,omitempty"`
	TLSMode           string         `json:"tlsMode"`
	TLSFingerprint    string         `json:"tlsFingerprint,omitempty"`
	TLSCAAvailable    bool           `json:"tlsCaAvailable"`
	Paused            bool           `json:"paused"`
	DirPaused         bool           `json:"dirPaused"`
	URLs              []AddressInfo  `json:"urls"`
	PrimaryURL        string         `json:"primaryUrl"`
	BoundIPs          []string       `json:"boundIps,omitempty"`
	Firewall          FirewallReport `json:"firewall"`
	CanPickFolder     bool           `json:"canPickFolder"`
	CanOpenFolder     bool           `json:"canOpenFolder"`
	CanAllowFW        bool           `json:"canAllowFirewall"`
	AutoUpdate        bool           `json:"autoUpdate"`
}

// Manager supervises a live LANBeam Server with hot-reloadable config and loopback-only host controls.
type Manager struct {
	mu               sync.RWMutex
	opts             Options
	server           *Server
	serverHandler    http.Handler
	httpSrv          *http.Server
	tlsMgr           *TLSManager
	listeners        map[string]net.Listener
	boundOrder       []string
	port             int
	urls             []AddressInfo
	fw               FirewallReport
	paused           bool
	dirPaused        bool
	inTray           bool
	inFlightActivity int
	lastActivity     time.Time
	idleTimer        *time.Timer
	idleTimerGen     uint64
	nowFn            func() time.Time
	idleUnit         time.Duration
	hostToken        string
	enableHostAPI    bool
	actions          HostActions
	baseCtx          context.Context
	closed           bool
	exePath          string
	updater          *UpdateService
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
		opts:          norm,
		dirPaused:     norm.DirPaused,
		lastActivity:  time.Now(),
		hostToken:     token,
		enableHostAPI: enableHostAPI,
		actions:       actions,
		exePath:       exePath,
	}
	if m.actions.DiagnoseFirewall == nil {
		m.actions.DiagnoseFirewall = DiagnoseLANFirewall
	}
	if m.actions.AllowFirewall == nil {
		m.actions.AllowFirewall = ApplyFirewallAllow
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

func (m *Manager) newConfiguredServer(opts Options, urls []AddressInfo, fw FirewallReport, tm *TLSManager) (*Server, error) {
	srv, err := NewServer(opts)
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
		m.mu.Unlock()
		return HostStatus{}, errors.New("manager is closed")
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

	srv, err := m.newConfiguredServer(opts, urls, fw, tm)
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
	if m.actions.OnStatusChanged != nil {
		m.actions.OnStatusChanged(status)
	}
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
	return HostStatus{
		RootDir:           m.opts.RootDir,
		Host:              m.opts.Host,
		Port:              m.port,
		InboxDir:          m.opts.InboxDir,
		PIN:               m.opts.PIN,
		ReadOnly:          m.opts.ReadOnly,
		AllowDelete:       m.opts.AllowDelete,
		Persist:           m.opts.Persist,
		TrayIdleAutoPause: !m.opts.TrayIdleAutoPauseDisabled,
		TrayIdleMinutes:   m.opts.TrayIdleMinutes,
		Title:             m.opts.Title,
		Version:           m.opts.Version,
		HTTPS:             m.opts.HTTPS && tlsMode != "off",
		TLSCertFile:       m.opts.TLSCertFile,
		TLSKeyFile:        m.opts.TLSKeyFile,
		TLSMode:           tlsMode,
		TLSFingerprint:    tlsFP,
		TLSCAAvailable:    caAvail,
		Paused:            m.paused,
		DirPaused:         m.dirPaused,
		URLs:              urls,
		PrimaryURL:        primary,
		BoundIPs:          append([]string(nil), m.boundOrder...),
		Firewall:          m.fw,
		CanPickFolder:     m.actions.PickFolder != nil,
		CanOpenFolder:     m.actions.OpenFolder != nil,
		CanAllowFW:        m.actions.AllowFirewall != nil,
		AutoUpdate:        !m.opts.AutoUpdateDisabled,
	}
}

// UpdateConfig validates and applies partial configuration updates without dropping connections when port is unchanged.
func (m *Manager) UpdateConfig(patch HostConfigPatch) (HostStatus, bool, error) {
	m.mu.RLock()
	if m.closed {
		m.mu.RUnlock()
		return HostStatus{}, false, errors.New("manager is closed")
	}
	next := m.opts
	next.DirPaused = m.dirPaused
	curPort := m.port
	curHost := m.opts.Host
	curURLs := append([]AddressInfo(nil), m.urls...)
	curFW := m.fw
	m.mu.RUnlock()

	if patch.RootDir != nil {
		next.RootDir = strings.TrimSpace(*patch.RootDir)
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
	if patch.PIN != nil {
		next.PIN = *patch.PIN
	}
	if patch.ReadOnly != nil {
		next.ReadOnly = *patch.ReadOnly
	}
	if patch.DirPaused != nil {
		next.DirPaused = *patch.DirPaused
	}
	if patch.AllowDelete != nil {
		next.AllowDelete = *patch.AllowDelete
	}
	if patch.Persist != nil {
		next.Persist = *patch.Persist
	}
	if patch.TrayIdleAutoPause != nil {
		next.TrayIdleAutoPauseDisabled = !*patch.TrayIdleAutoPause
	}
	if patch.TrayIdleMinutes != nil {
		if *patch.TrayIdleMinutes < MinTrayIdlePauseMinutes || *patch.TrayIdleMinutes > MaxTrayIdlePauseMinutes {
			return HostStatus{}, false, fmt.Errorf("空闲暂停时间须为 %d~%d 分钟", MinTrayIdlePauseMinutes, MaxTrayIdlePauseMinutes)
		}
		next.TrayIdleMinutes = *patch.TrayIdleMinutes
	}
	if patch.Title != nil {
		next.Title = *patch.Title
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
		srv, err := m.newConfiguredServer(next, nextURLs, curFW, nextTM)
		if err != nil {
			return HostStatus{}, false, err
		}

		m.mu.Lock()
		oldSrv := m.server
		m.opts = srv.Options()
		m.tlsMgr = nextTM
		m.urls = nextURLs
		m.dirPaused = m.opts.DirPaused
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
		if m.actions.OnConfigChanged != nil {
			m.actions.OnConfigChanged(savedOpts)
		}
		if m.actions.OnStatusChanged != nil {
			m.actions.OnStatusChanged(status)
		}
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
	srv, err := m.newConfiguredServer(next, nextURLs, fw, nextTM)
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
	m.dirPaused = m.opts.DirPaused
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
	if m.actions.OnStatusChanged != nil {
		m.actions.OnStatusChanged(status)
	}
	return status, true, nil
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
				"message":           hostResumedMessage,
			})
		}
	}
	if m.actions.OnStatusChanged != nil {
		m.actions.OnStatusChanged(status)
	}
	return status
}

// SetDirPaused independently pauses or resumes shared directory access without interrupting the live stream.
func (m *Manager) SetDirPaused(paused bool) HostStatus {
	m.mu.Lock()
	changed := m.dirPaused != paused
	m.dirPaused = paused
	m.opts.DirPaused = paused
	srv := m.server
	status := m.statusLocked()
	savedOpts := m.opts
	m.mu.Unlock()

	if changed && srv != nil {
		srv.Broadcast("host.status", map[string]any{"paused": status.Paused, "dirPaused": paused})
	}
	if changed && m.actions.OnConfigChanged != nil {
		m.actions.OnConfigChanged(savedOpts)
	}
	if m.actions.OnStatusChanged != nil {
		m.actions.OnStatusChanged(status)
	}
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
	"https://github.com/bailicode/lan-beam":          true,
	"https://github.com/bailicode/lan-beam/releases": true,
	"https://github.com/bailicode/lan-beam/issues":   true,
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
	if m.actions.OnStatusChanged != nil {
		m.actions.OnStatusChanged(status)
	}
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
	m.mu.RUnlock()

	if allowFn == nil {
		return m.Status(), errors.New("当前系统不支持自动放行防火墙")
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
	if m.actions.OnStatusChanged != nil {
		m.actions.OnStatusChanged(status)
	}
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

func writePausedJSON(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusServiceUnavailable, map[string]any{
		"error":  hostPausedMessage,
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

func writePausedHTML(w http.ResponseWriter, r *http.Request, title string) {
	t := strings.TrimSpace(title)
	if t == "" {
		t = "LanBeam · 局域网快传"
	}
	escapedTitle := html.EscapeString(t)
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
<html lang="zh-CN">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover" />
  <title>%s - 共享已暂停</title>
  %s
  <style>
    :root {
      --bg: #f4f5f7;
      --surface: #ffffff;
      --border: #e5e7eb;
      --text: #111827;
      --text-muted: #6b7280;
      --primary: #2563eb;
      --primary-hover: #1d4ed8;
      --warning: #d97706;
      --warning-soft: #fffbeb;
      --shadow-md: 0 8px 24px rgba(15, 23, 42, 0.12);
    }
    @media (prefers-color-scheme: dark) {
      :root {
        --bg: #0b0f17;
        --surface: #131926;
        --border: #232c40;
        --text: #f3f4f6;
        --text-muted: #9ca3af;
        --primary: #3b82f6;
        --primary-hover: #60a5fa;
        --warning: #fbbf24;
        --warning-soft: rgba(245, 158, 11, 0.15);
        --shadow-md: 0 12px 32px rgba(0, 0, 0, 0.55);
      }
    }
    *, *::before, *::after { box-sizing: border-box; }
    html, body {
      margin: 0;
      padding: 0;
      min-height: 100%%;
      background: var(--bg);
      color: var(--text);
      font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", Roboto, sans-serif;
      font-size: 14px;
      line-height: 1.5;
      -webkit-font-smoothing: antialiased;
    }
    .screen {
      min-height: 100dvh;
      display: flex;
      align-items: center;
      justify-content: center;
      padding: 20px;
    }
    .card {
      width: 100%%;
      max-width: 400px;
      background: var(--surface);
      border: 1px solid var(--border);
      border-radius: 14px;
      padding: 32px 28px;
      box-shadow: var(--shadow-md);
      text-align: center;
    }
    .logo-wrap {
      width: 60px;
      height: 60px;
      margin: 0 auto 14px;
      filter: drop-shadow(0 3px 8px rgba(15, 23, 42, 0.14));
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
      padding: 4px 12px;
      border-radius: 999px;
      background: var(--warning-soft);
      color: var(--warning);
      font-size: 12.5px;
      font-weight: 600;
      margin-bottom: 12px;
    }
    .dot {
      width: 8px;
      height: 8px;
      border-radius: 50%%;
      background: var(--warning);
      animation: pulse 1.6s ease-in-out infinite;
    }
    @keyframes pulse {
      0%%, 100%% { opacity: 1; transform: scale(1); }
      50%% { opacity: 0.45; transform: scale(0.85); }
    }
    h1 {
      margin: 0 0 8px;
      font-size: 20px;
      font-weight: 600;
    }
    .desc {
      margin: 0 0 14px;
      color: var(--text-muted);
      font-size: 13.5px;
    }
    .status {
      margin: 0 0 20px;
      font-size: 12.5px;
      color: var(--text-muted);
    }
    .btn {
      width: 100%%;
      padding: 9px 14px;
      border-radius: 8px;
      border: none;
      background: var(--primary);
      color: #fff;
      font-size: 14px;
      font-weight: 500;
      cursor: pointer;
      transition: background 0.15s;
    }
    .btn:hover:not(:disabled) { background: var(--primary-hover); }
    .btn:disabled { opacity: 0.6; cursor: not-allowed; }
  </style>
</head>
<body>
  <main class="screen">
    <section class="card" role="status" aria-live="polite">
      %s
      <div class="badge"><span class="dot"></span><span>共享已暂停</span></div>
      <h1>%s</h1>
      <p class="desc">宿主机当前已暂停局域网共享，请稍后再试或联系对方恢复共享。</p>
      <p id="status-text" class="status">正在等待宿主机恢复共享，恢复后将自动刷新进入…</p>
      <button id="retry-btn" type="button" class="btn">立即刷新检查</button>
    </section>
  </main>
  <script>
    (function () {
      var statusEl = document.getElementById('status-text');
      var btn = document.getElementById('retry-btn');
      var checking = false;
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
              statusEl.textContent = '共享已恢复，正在进入工作台…';
              window.location.reload();
              return;
            }
            if (manual) {
              statusEl.textContent = '宿主机仍处于暂停状态（' + fmtTime() + ' 检查），请稍后再试';
            }
          })
          .catch(function () {
            if (manual) {
              statusEl.textContent = '暂无法连接宿主机（' + fmtTime() + ' 检查），正在继续等待…';
            }
          })
          .finally(function () {
            checking = false;
            if (manual) btn.disabled = false;
          });
      }
      btn.addEventListener('click', function () { check(true); });
      document.addEventListener('visibilitychange', function () {
        if (document.visibilityState === 'visible') check(false);
      });
      setInterval(function () { check(false); }, 3000);
    })();
  </script>
</body>
</html>`, escapedTitle, faviconTag, logoBlock, escapedTitle)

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
		h := m.serverHandler
		m.mu.RUnlock()

		if paused && !isLoopbackRequest(r) {
			if r.Method == http.MethodGet && r.URL.Path == "/api/info" {
				w.Header().Set("Cache-Control", "no-store")
				writeJSON(w, http.StatusOK, map[string]any{
					"title":   title,
					"version": version,
					"paused":  true,
					"message": hostPausedMessage,
				})
				return
			}
			if shouldServePausedHTML(r) {
				writePausedHTML(w, r, title)
				return
			}
			writePausedJSON(w)
			return
		}
		if h == nil {
			writeJSONError(w, http.StatusServiceUnavailable, "server not ready")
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
				writeJSONError(w, http.StatusBadRequest, fmt.Sprintf("空闲暂停时间须为 %d~%d 分钟", MinTrayIdlePauseMinutes, MaxTrayIdlePauseMinutes))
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
			writeJSONError(w, http.StatusNotImplemented, "当前环境不支持原生文件夹选择框")
			return
		}
		curDir := m.Status().RootDir
		picked, err := m.actions.PickFolder(curDir)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "cancel") || strings.Contains(err.Error(), "取消") {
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
			status, _, err := m.UpdateConfig(HostConfigPatch{RootDir: &picked})
			if err != nil {
				writeJSONError(w, http.StatusBadRequest, err.Error())
				return
			}
			resp["status"] = status
		}
		writeJSON(w, http.StatusOK, resp)

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/open-folder":
		if m.actions.OpenFolder == nil {
			writeJSONError(w, http.StatusNotImplemented, "当前环境不支持打开本地目录")
			return
		}
		if err := m.actions.OpenFolder(m.Status().RootDir); err != nil {
			writeJSONError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/open-browser":
		if m.actions.OpenInBrowser == nil {
			writeJSONError(w, http.StatusNotImplemented, "当前环境不支持唤起浏览器")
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
			writeJSONError(w, http.StatusNotImplemented, "当前环境不支持唤起浏览器")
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

	case r.Method == http.MethodGet && r.URL.Path == "/api/host/access-logs":
		writeJSON(w, http.StatusOK, m.AccessLogs())

	case r.Method == http.MethodDelete && r.URL.Path == "/api/host/access-logs":
		m.ClearAccessLogs()
		writeJSON(w, http.StatusOK, map[string]any{"cleared": true})

	case r.Method == http.MethodGet && r.URL.Path == "/api/host/update/status":
		if m.updater == nil {
			writeJSONError(w, http.StatusNotImplemented, "update service unavailable")
			return
		}
		writeJSON(w, http.StatusOK, m.updater.State())

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/update/check":
		if m.updater == nil {
			writeJSONError(w, http.StatusNotImplemented, "update service unavailable")
			return
		}
		writeJSON(w, http.StatusOK, m.updater.Check(r.Context(), true))

	case r.Method == http.MethodPost && r.URL.Path == "/api/host/update/download":
		if m.updater == nil {
			writeJSONError(w, http.StatusNotImplemented, "update service unavailable")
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
			writeJSONError(w, http.StatusNotImplemented, "update service unavailable")
			return
		}
		req, err := m.updater.PreparedInstallRequest()
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		if m.actions.InstallUpdate == nil {
			writeJSONError(w, http.StatusNotImplemented, "当前环境不支持自动安装更新")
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
			writeJSONError(w, http.StatusNotImplemented, "update service unavailable")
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
