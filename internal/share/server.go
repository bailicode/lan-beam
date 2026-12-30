package share

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/bailicode/lan-beam/internal/i18n"
)

func resolveRequestLang(r *http.Request, fallback string) string {
	if r != nil {
		if qLang := strings.TrimSpace(r.URL.Query().Get("lang")); qLang != "" {
			if norm, ok := i18n.Normalize(qLang); ok {
				return norm
			}
		}
		return i18n.FromAcceptLanguage(r.Header.Get("Accept-Language"), fallback)
	}
	return i18n.Resolve(fallback)
}

// Server serves the LANBeam web UI, REST APIs, and SSE event stream.
type Server struct {
	opts            Options
	langMu          sync.RWMutex
	lang            string
	title           string
	auth            *Authenticator
	hub             *Hub
	store           *MessageStore
	accessLogs      *AccessLogStore
	resumables      *resumableManager
	urlsMu          sync.RWMutex
	urls            []AddressInfo
	fwMu            sync.RWMutex
	fwReport        FirewallReport
	hooksMu         sync.RWMutex
	hostChecker     func(*http.Request) bool
	pausedFn        func() bool
	dirPausedFn     func() bool
	tlsInfoFn       func() (enabled bool, caAvailable bool, fingerprint string)
	caCertFn        func() []byte
	inboxUploadFn   func()
	streamFoldersMu sync.Mutex
	streamFolders   map[string]time.Time
	qrCacheMu       sync.RWMutex
	qrCache         map[string]string
}

// NewServer initializes a Server from opts.
func NewServer(opts Options) (*Server, error) {
	return NewServerWithStore(opts, nil)
}

// NewServerWithStore initializes a Server, optionally reusing an existing live
// MessageStore so hot configuration updates never discard chat history.
func NewServerWithStore(opts Options, store *MessageStore) (*Server, error) {
	if err := opts.Normalize(); err != nil {
		return nil, err
	}
	auth, err := NewAuthenticator(opts.PIN)
	if err != nil {
		return nil, err
	}
	if store == nil {
		store, err = NewMessageStore(opts.StorageRoot, opts.Persist)
		if err != nil {
			return nil, err
		}
	} else {
		store.SetPersistence(opts.StorageRoot, opts.Persist)
	}
	return &Server{
		opts:          opts,
		lang:          opts.EffectiveLanguage(),
		title:         opts.Title,
		auth:          auth,
		hub:           NewHub(),
		store:         store,
		accessLogs:    NewAccessLogStore(),
		resumables:    newResumableManager(opts.StorageRoot),
		streamFolders: make(map[string]time.Time),
		qrCache:       make(map[string]string),
	}, nil
}

// Options returns the normalized server options.
func (s *Server) Options() Options {
	return s.opts
}

// GetLanguage returns the server's current effective canonical language ("zh-CN", "ja", or "en").
func (s *Server) GetLanguage() string {
	s.langMu.RLock()
	lang := s.lang
	s.langMu.RUnlock()
	if lang == "" {
		return s.opts.EffectiveLanguage()
	}
	return lang
}

// GetTitle returns the server's current display title.
func (s *Server) GetTitle() string {
	s.langMu.RLock()
	title := s.title
	s.langMu.RUnlock()
	if title == "" {
		return s.opts.Title
	}
	return title
}

// SetLanguage updates the server's live language and display title in place without disconnecting SSE clients.
func (s *Server) SetLanguage(lang, title string) {
	resolved := i18n.Resolve(lang)
	trimmedTitle := strings.TrimSpace(title)
	s.langMu.Lock()
	s.lang = resolved
	if trimmedTitle != "" {
		s.title = trimmedTitle
	} else if i18n.IsDefaultTitle(s.title) {
		s.title = i18n.DefaultTitle(resolved)
	}
	s.langMu.Unlock()
}

// SetURLs updates the advertised LAN addresses displayed in /api/info.
func (s *Server) SetURLs(urls []AddressInfo) {
	s.urlsMu.Lock()
	s.urls = append([]AddressInfo(nil), urls...)
	s.urlsMu.Unlock()
}

func (s *Server) getURLs() []AddressInfo {
	s.urlsMu.RLock()
	defer s.urlsMu.RUnlock()
	out := make([]AddressInfo, len(s.urls))
	copy(out, s.urls)
	return out
}

// SetFirewallReport records the latest host firewall check result for display in /api/info.
func (s *Server) SetFirewallReport(rep FirewallReport) {
	s.fwMu.Lock()
	s.fwReport = rep
	s.fwMu.Unlock()
}

func (s *Server) getFirewallReport() FirewallReport {
	s.fwMu.RLock()
	defer s.fwMu.RUnlock()
	return s.fwReport
}

// SetHostHooks configures optional host-mode authorization and pause status callbacks.
func (s *Server) SetHostHooks(hostChecker func(*http.Request) bool, pausedFn func() bool) {
	s.hooksMu.Lock()
	s.hostChecker = hostChecker
	s.pausedFn = pausedFn
	s.hooksMu.Unlock()
}

// SetDirPausedHook configures an optional callback reporting whether shared directory access is independently paused.
func (s *Server) SetDirPausedHook(dirPausedFn func() bool) {
	s.hooksMu.Lock()
	s.dirPausedFn = dirPausedFn
	s.hooksMu.Unlock()
}

// SetInboxUploadHook configures the callback fired after an inbox upload completes.
func (s *Server) SetInboxUploadHook(fn func()) {
	s.hooksMu.Lock()
	s.inboxUploadFn = fn
	s.hooksMu.Unlock()
}

func (s *Server) notifyInboxUpload() {
	s.hooksMu.RLock()
	fn := s.inboxUploadFn
	s.hooksMu.RUnlock()
	if fn != nil {
		fn()
	}
}

// SetTLSHooks configures optional callbacks exposing public TLS status and root CA certificate PEM (never private keys).
func (s *Server) SetTLSHooks(infoFn func() (enabled bool, caAvailable bool, fingerprint string), caCertFn func() []byte) {
	s.hooksMu.Lock()
	s.tlsInfoFn = infoFn
	s.caCertFn = caCertFn
	s.hooksMu.Unlock()
}

func (s *Server) getTLSInfo() (enabled bool, caAvailable bool, fingerprint string) {
	s.hooksMu.RLock()
	fn := s.tlsInfoFn
	s.hooksMu.RUnlock()
	if fn != nil {
		return fn()
	}
	return s.opts.HTTPS, false, ""
}

func (s *Server) isHostRequest(r *http.Request) bool {
	s.hooksMu.RLock()
	fn := s.hostChecker
	s.hooksMu.RUnlock()
	return fn != nil && fn(r)
}

func (s *Server) isPaused() bool {
	s.hooksMu.RLock()
	fn := s.pausedFn
	s.hooksMu.RUnlock()
	return fn != nil && fn()
}

func (s *Server) isDirPaused() bool {
	s.hooksMu.RLock()
	fn := s.dirPausedFn
	s.hooksMu.RUnlock()
	if fn != nil {
		return fn()
	}
	return s.opts.DirPaused || s.opts.NoDirShare
}

func (s *Server) isDirBlockedForRequest(r *http.Request) bool {
	return s.isDirPaused() && !s.isHostRequest(r)
}

func normalizeStreamFolderKey(cleanRel string) string {
	k := strings.Trim(path.Clean(strings.ReplaceAll(cleanRel, "\\", "/")), "/")
	if k == "." {
		return ""
	}
	return k
}

func (s *Server) registerStreamFolder(cleanRel string) {
	key := normalizeStreamFolderKey(cleanRel)
	if key == "" {
		return
	}
	now := time.Now()
	s.streamFoldersMu.Lock()
	defer s.streamFoldersMu.Unlock()
	for k, ts := range s.streamFolders {
		if now.Sub(ts) > 24*time.Hour {
			delete(s.streamFolders, k)
		}
	}
	s.streamFolders[key] = now
}

func (s *Server) isActiveStreamFolder(cleanRel string) bool {
	key := normalizeStreamFolderKey(cleanRel)
	if key == "" {
		return false
	}
	s.streamFoldersMu.Lock()
	defer s.streamFoldersMu.Unlock()
	_, ok := s.streamFolders[key]
	return ok
}

func (s *Server) isActiveStreamFolderChild(cleanRel string) bool {
	key := normalizeStreamFolderKey(cleanRel)
	if key == "" {
		return false
	}
	s.streamFoldersMu.Lock()
	defer s.streamFoldersMu.Unlock()
	for root := range s.streamFolders {
		if strings.HasPrefix(key, root+"/") {
			return true
		}
	}
	return false
}

func (s *Server) unregisterStreamFolder(cleanRel string) {
	key := normalizeStreamFolderKey(cleanRel)
	if key == "" {
		return
	}
	s.streamFoldersMu.Lock()
	delete(s.streamFolders, key)
	s.streamFoldersMu.Unlock()
}

func (s *Server) isStreamAccessiblePath(cleanRel string) bool {
	return s.store.AllowsPath(cleanRel)
}

// Broadcast sends an SSE event to all connected clients.
func (s *Server) Broadcast(event string, payload any) {
	s.hub.Broadcast(event, payload)
}

// NotifyPausedAndDisconnectRemote notifies all connected clients that sharing is paused
// and cleanly disconnects remote SSE clients while keeping host clients and the hub alive.
func (s *Server) NotifyPausedAndDisconnectRemote(dirPaused bool) {
	s.hub.BroadcastAndDisconnectRemote("host.status", map[string]any{
		"paused":    true,
		"dirPaused": dirPaused,
		"message":   i18n.T(s.GetLanguage(), "server.msg.host_paused"),
	})
}

// AccessLogSnapshot returns the current in-memory file access logs and cumulative per-path stats.
func (s *Server) AccessLogSnapshot() AccessLogSnapshot {
	if s.accessLogs == nil {
		return AccessLogSnapshot{Logs: []AccessLogEntry{}, Stats: map[string]FileAccessStats{}}
	}
	return s.accessLogs.Snapshot()
}

// ClearAccessLogs empties the in-memory file access logs and notifies authorized host clients.
func (s *Server) ClearAccessLogs() {
	if s.accessLogs == nil {
		return
	}
	s.accessLogs.Clear()
	s.hub.BroadcastHostOnly("host.access.cleared", map[string]any{})
}

// BroadcastHostUIAction pushes a UI navigation command exclusively to authorized host clients.
func (s *Server) BroadcastHostUIAction(action string) {
	s.hub.BroadcastHostOnly("host.ui", map[string]any{"action": action})
}

// BroadcastHostOnly sends an SSE event exclusively to authorized host clients.
func (s *Server) BroadcastHostOnly(event string, payload any) {
	s.hub.BroadcastHostOnly(event, payload)
}

func (s *Server) recordFileAccess(r *http.Request, action AccessAction, relPath string, paths []string, name string, size int64) {
	if r == nil || s.accessLogs == nil {
		return
	}
	if s.isHostRequest(r) || isLoopbackRequest(r) {
		return
	}
	peerIP := clientIP(r)
	peerName := s.hub.PeerNameByIP(peerIP)
	hasRange := strings.TrimSpace(r.Header.Get("Range")) != ""
	entry, affected, recorded := s.accessLogs.Record(AccessLogEntry{
		Action:   action,
		Path:     relPath,
		Paths:    paths,
		Name:     name,
		Size:     size,
		PeerIP:   peerIP,
		PeerName: peerName,
	}, hasRange)
	if !recorded {
		return
	}
	s.hub.BroadcastHostOnly("host.access", map[string]any{
		"entry":         entry,
		"affectedStats": affected,
	})
}

// CloseHub disconnects all active SSE subscribers.
func (s *Server) CloseHub() {
	s.hub.Close()
}

// Handler builds the HTTP router.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public endpoints
	mux.HandleFunc("GET /api/info", s.handleInfo)
	mux.HandleFunc("GET /api/tls/ca.crt", s.handleTLSCACert)
	mux.HandleFunc("POST /api/auth", s.handleAuth)
	mux.HandleFunc("POST /api/logout", s.handleLogout)

	// Protected endpoints
	protect := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !s.isHostRequest(r) && !s.auth.IsAuthenticated(r) {
				writeJSONError(w, http.StatusUnauthorized, "PIN authentication required")
				return
			}
			h(w, r)
		}
	}

	mux.HandleFunc("GET /api/qr", protect(s.handleQR))
	mux.HandleFunc("GET /api/events", protect(s.handleEvents))
	mux.HandleFunc("POST /api/peer", protect(s.handlePeerRename))
	mux.HandleFunc("POST /api/rtc/signal", protect(s.handleRTCSignal))

	mux.HandleFunc("GET /api/messages", protect(s.handleListMessages))
	mux.HandleFunc("POST /api/messages", protect(s.handleCreateMessage))
	mux.HandleFunc("DELETE /api/messages/{id}", protect(s.handleDeleteMessage))
	mux.HandleFunc("DELETE /api/messages", protect(s.handleClearMessages))

	mux.HandleFunc("GET /api/files", protect(s.handleListFiles))
	mux.HandleFunc("GET /api/stream/files", protect(s.handleStreamListFiles))
	mux.HandleFunc("POST /api/upload", protect(s.handleUploadMultipart))
	mux.HandleFunc("PUT /api/upload/raw", protect(s.handleUploadRaw))
	mux.HandleFunc("POST /api/upload/resumable/init", protect(s.handleResumableInit))
	mux.HandleFunc("GET /api/upload/resumable/{id}", protect(s.handleResumableStatus))
	mux.HandleFunc("PUT /api/upload/resumable/{id}", protect(s.handleResumableChunk))
	mux.HandleFunc("POST /api/upload/resumable/{id}/complete", protect(s.handleResumableComplete))
	mux.HandleFunc("DELETE /api/upload/resumable/{id}", protect(s.handleResumableDelete))
	mux.HandleFunc("POST /api/upload/folder/init", protect(s.handleFolderInit))
	mux.HandleFunc("POST /api/upload/folder/complete", protect(s.handleFolderComplete))
	mux.HandleFunc("GET /api/download", protect(s.handleDownload))
	mux.HandleFunc("GET /api/preview", protect(s.handlePreview))
	mux.HandleFunc("GET /api/zip", protect(s.handleZipGet))
	mux.HandleFunc("POST /api/zip", protect(s.handleZipPost))
	mux.HandleFunc("POST /api/mkdir", protect(s.handleMkdir))
	mux.HandleFunc("DELETE /api/files", protect(s.handleDeleteFile))

	// Static embedded Web UI
	sub, err := fs.Sub(webFS, "web")
	if err == nil {
		fileServer := http.FileServer(http.FS(sub))
		mux.Handle("GET /", fileServer)
	}

	var handler http.Handler = withLANOnlyGuard(mux)
	if s.opts.Debug {
		handler = withAccessLog(handler)
	}
	return handler
}

// withLANOnlyGuard blocks any HTTP client outside loopback/RFC1918/ULA/link-local LAN subnets.
func withLANOnlyGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !IsAllowedLANClientRequest(r) {
			writeJSONError(w, http.StatusForbidden, "forbidden: LAN access only")
			return
		}
		next.ServeHTTP(w, r)
	})
}

type statusResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusResponseWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func withAccessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		log.Printf("[share] %s %s %s -> %d (%s)", clientIP(r), r.Method, r.URL.Path, sw.status, time.Since(start).Round(time.Millisecond))
	})
}

// Serve runs the HTTP/HTTPS server on ln until ctx is canceled.
func (s *Server) Serve(ctx context.Context, ln net.Listener, urls []AddressInfo) error {
	serveLn := ln
	if s.opts.HTTPS {
		var boundIPs []string
		for _, u := range urls {
			if u.IP != "" {
				boundIPs = append(boundIPs, u.IP)
			}
		}
		tm, err := NewTLSManager(s.opts, boundIPs)
		if err != nil {
			return err
		}
		s.SetTLSHooks(func() (bool, bool, string) {
			return tm.Mode() != "off", len(tm.CACertPEM()) > 0, tm.FingerprintSHA256()
		}, tm.CACertPEM)
		urls = ApplyURLScheme(urls, true)
		serveLn = newDynamicTLSListener(ln, tm.TLSConfig)
	}
	s.SetURLs(urls)
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 15 * time.Second,
		// Keep ReadTimeout and WriteTimeout disabled so GB-scale transfers and SSE never drop.
		ReadTimeout:  0,
		WriteTimeout: 0,
		IdleTimeout:  120 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		err := srv.Serve(serveLn)
		if err != nil && err != http.ErrServerClosed {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		s.hub.Close()
		return err
	case <-ctx.Done():
		s.hub.Close()
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		return nil
	}
}

func (s *Server) handleInfo(w http.ResponseWriter, r *http.Request) {
	hostMode := s.isHostRequest(r)
	authenticated := hostMode || s.auth.IsAuthenticated(r)
	title := s.GetTitle()
	httpsEnabled, caAvail, tlsFP := s.getTLSInfo()
	info := map[string]any{
		"title":          title,
		"customTitle":    !i18n.IsDefaultTitle(title),
		"language":       s.GetLanguage(),
		"version":        s.opts.Version,
		"readOnly":       s.opts.ReadOnly,
		"paused":         s.isPaused(),
		"dirPaused":      s.isDirPaused(),
		"noDirShare":     s.opts.NoDirShare,
		"allowDelete":    s.opts.AllowDelete,
		"persist":        s.opts.Persist,
		"showSenderIP":   s.opts.ShowSenderIP,
		"inboxDir":       s.opts.InboxDir,
		"authRequired":   s.auth.Enabled(),
		"authenticated":  authenticated,
		"https":          httpsEnabled,
		"tlsCaAvailable": caAvail,
		"tlsFingerprint": tlsFP,
	}
	if authenticated {
		info["urls"] = s.getURLs()
		info["firewall"] = s.getFirewallReport()
	}
	if hostMode {
		info["hostMode"] = true
		if !s.opts.NoDirShare {
			info["rootDir"] = s.opts.RootDir
		}
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) handleAuth(w http.ResponseWriter, r *http.Request) {
	if !s.auth.Enabled() {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
		return
	}
	var req struct {
		PIN string `json:"pin"`
	}
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "application/json") {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
	} else {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 4096))
		req.PIN = strings.TrimSpace(string(body))
	}
	if !s.auth.VerifyPIN(req.PIN) {
		writeJSONErrorCode(w, http.StatusUnauthorized, "INVALID_PIN", "invalid PIN")
		return
	}
	s.auth.SetCookieForRequest(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
}

func (s *Server) handleTLSCACert(w http.ResponseWriter, r *http.Request) {
	reqLang := resolveRequestLang(r, s.GetLanguage())
	s.hooksMu.RLock()
	fn := s.caCertFn
	s.hooksMu.RUnlock()
	if fn == nil {
		writeJSONError(w, http.StatusNotFound, i18n.T(reqLang, "server.tls.err.ca_unavailable"))
		return
	}
	pemBytes := fn()
	if len(pemBytes) == 0 {
		writeJSONError(w, http.StatusNotFound, i18n.T(reqLang, "server.tls.err.ca_unavailable"))
		return
	}
	w.Header().Set("Content-Type", "application/x-x509-ca-cert")
	w.Header().Set("Content-Disposition", `attachment; filename="LanBeam-Local-CA.crt"`)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pemBytes)
}

func (s *Server) handleLogout(w http.ResponseWriter, _ *http.Request) {
	s.auth.ClearCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": !s.auth.Enabled()})
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	target := r.URL.Query().Get("url")
	if target == "" {
		urls := s.getURLs()
		if len(urls) > 0 {
			target = urls[0].URL
		} else {
			target = "http://" + r.Host
		}
	}
	svg, err := s.cachedQRSVG(target)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, svg)
}

func (s *Server) cachedQRSVG(target string) (string, error) {
	s.qrCacheMu.RLock()
	if s.qrCache != nil {
		if svg, ok := s.qrCache[target]; ok {
			s.qrCacheMu.RUnlock()
			return svg, nil
		}
	}
	s.qrCacheMu.RUnlock()

	qr, err := EncodeQR(target)
	if err != nil {
		return "", err
	}
	svg := qr.RenderSVG()

	s.qrCacheMu.Lock()
	if s.qrCache == nil {
		s.qrCache = make(map[string]string)
	} else if len(s.qrCache) >= 16 {
		clear(s.qrCache)
	}
	s.qrCache[target] = svg
	s.qrCacheMu.Unlock()
	return svg, nil
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	name := strings.TrimSpace(r.URL.Query().Get("name"))
	if len(name) > 64 {
		name = name[:64]
	}

	client := s.hub.RegisterWithRole(name, clientIP(r), s.isHostRequest(r))
	defer func() {
		s.hub.Unregister(client.Info.ID)
		s.hub.Broadcast("peers", s.hub.Peers())
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Close any race where a remote SSE request enters handleEvents as the host pauses sharing.
	if s.isPaused() && !isLoopbackRequest(r) {
		reqLang := resolveRequestLang(r, s.GetLanguage())
		pausePayload, _ := json.Marshal(map[string]any{
			"paused":    true,
			"dirPaused": s.isDirPaused(),
			"message":   i18n.T(reqLang, "server.msg.host_paused"),
		})
		_, _ = fmt.Fprintf(w, "event: host.status\ndata: %s\n\n", pausePayload)
		flusher.Flush()
		return
	}

	// Send initial connection payload directly to this client
	initPayload, _ := json.Marshal(map[string]any{
		"clientId": client.Info.ID,
		"ip":       client.Info.IP,
		"peers":    s.hub.Peers(),
	})
	_, _ = fmt.Fprintf(w, "event: connected\ndata: %s\n\n", initPayload)
	flusher.Flush()

	// Notify everyone else of updated peer list
	s.hub.Broadcast("peers", s.hub.Peers())

	ticker := time.NewTicker(25 * time.Second)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case frame, open := <-client.Events():
			if !open {
				return
			}
			if _, err := w.Write(frame); err != nil {
				return
			}
			flusher.Flush()
		case <-ticker.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handlePeerRename(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClientID string `json:"clientId"`
		Name     string `json:"name"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" || len(name) > 64 {
		writeJSONError(w, http.StatusBadRequest, "name must be 1..64 characters")
		return
	}
	if s.hub.Rename(req.ClientID, name) {
		s.hub.Broadcast("peers", s.hub.Peers())
	}
	writeJSON(w, http.StatusOK, map[string]any{"peers": s.hub.Peers()})
}

const maxRTCSignalBodyBytes = 64 * 1024

var allowedRTCSignalTypes = map[string]bool{
	"invite":    true,
	"accept":    true,
	"reject":    true,
	"offer":     true,
	"answer":    true,
	"candidate": true,
	"bye":       true,
}

func (s *Server) handleRTCSignal(w http.ResponseWriter, r *http.Request) {
	if s.isPaused() && !isLoopbackRequest(r) {
		writePausedJSON(w, r, s.GetLanguage())
		return
	}
	reqLang := resolveRequestLang(r, s.GetLanguage())
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxRTCSignalBodyBytes+1))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, i18n.T(reqLang, "server.rtc.err.read_body"))
		return
	}
	if len(raw) > maxRTCSignalBodyBytes {
		writeJSONError(w, http.StatusRequestEntityTooLarge, i18n.T(reqLang, "server.rtc.err.payload_too_large"))
		return
	}
	var req struct {
		From    string          `json:"from"`
		To      string          `json:"to"`
		Type    string          `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(raw, &req); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid json body")
		return
	}
	req.From = strings.TrimSpace(req.From)
	req.To = strings.TrimSpace(req.To)
	req.Type = strings.TrimSpace(req.Type)
	if req.From == "" || req.To == "" || req.From == req.To {
		writeJSONError(w, http.StatusBadRequest, i18n.T(reqLang, "server.rtc.err.invalid_peers"))
		return
	}
	if !allowedRTCSignalTypes[req.Type] {
		writeJSONError(w, http.StatusBadRequest, i18n.T(reqLang, "server.rtc.err.unsupported_type"))
		return
	}
	fromPeer, ok := s.hub.PeerByID(req.From)
	if !ok {
		writeJSONError(w, http.StatusForbidden, i18n.T(reqLang, "server.rtc.err.unknown_sender"))
		return
	}
	reqIP := clientIP(r)
	if fromPeer.IP != "" && reqIP != "" && fromPeer.IP != reqIP {
		writeJSONError(w, http.StatusForbidden, i18n.T(reqLang, "server.rtc.err.sender_ip_mismatch"))
		return
	}
	if _, ok := s.hub.PeerByID(req.To); !ok {
		writeJSONError(w, http.StatusNotFound, i18n.T(reqLang, "server.rtc.err.peer_offline"))
		return
	}
	envelope := map[string]any{
		"from":     fromPeer.ID,
		"fromName": fromPeer.Name,
		"fromIP":   fromPeer.IP,
		"to":       req.To,
		"type":     req.Type,
		"payload":  req.Payload,
		"sentAt":   time.Now(),
	}
	if !s.hub.SendToPeer(req.To, "rtc.signal", envelope) {
		writeJSONError(w, http.StatusNotFound, i18n.T(reqLang, "server.rtc.err.peer_unavailable"))
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleListMessages(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"messages": s.store.List(),
	})
}

func (s *Server) handleCreateMessage(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	var text, sender string
	var sensitive bool
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		var req struct {
			Text      string `json:"text"`
			Sender    string `json:"sender"`
			Sensitive bool   `json:"sensitive"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		text = req.Text
		sender = strings.TrimSpace(req.Sender)
		sensitive = req.Sensitive
	} else {
		// Allow `curl -d "hello from curl" http://ip:port/api/messages`
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "failed to read body")
			return
		}
		text = string(raw)
		sender = strings.TrimSpace(r.URL.Query().Get("sender"))
		qSens := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("sensitive")))
		sensitive = qSens == "1" || qSens == "true" || qSens == "yes"
	}

	if strings.TrimSpace(text) == "" {
		writeJSONError(w, http.StatusBadRequest, "message text cannot be empty")
		return
	}
	if sender == "" {
		sender = "Anonymous"
	}
	msg, err := s.store.Add(Message{
		Type:      "text",
		Sender:    sender,
		SenderIP:  clientIP(r),
		ClientID:  s.senderClientID(r),
		Text:      text,
		Sensitive: sensitive,
	})
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.hub.Broadcast("message.created", msg)
	writeJSON(w, http.StatusCreated, msg)
}

func (s *Server) handleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	id := r.PathValue("id")
	deleted, exists := s.store.DeleteOwned(id, func(msg Message) bool {
		return s.canDeleteMessage(r, msg)
	})
	if !exists {
		writeJSONError(w, http.StatusNotFound, "message not found")
		return
	}
	if !deleted {
		writeJSONErrorCode(w, http.StatusForbidden, "FORBIDDEN", "only the sender can delete this message")
		return
	}
	s.hub.Broadcast("message.deleted", map[string]any{"id": id})
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

// canDeleteMessage restricts single-card deletion to the verified sender:
// matching active SSE client ID, or matching sender IP (survives page reload).
func (s *Server) canDeleteMessage(r *http.Request, msg Message) bool {
	ip := clientIP(r)
	if msg.SenderIP != "" && strings.EqualFold(msg.SenderIP, ip) {
		return true
	}
	clientID := s.senderClientID(r)
	return clientID != "" && msg.ClientID != "" && msg.ClientID == clientID
}

func (s *Server) handleClearMessages(w http.ResponseWriter, _ *http.Request) {
	if s.opts.ReadOnly {
		writeJSONErrorCode(w, http.StatusForbidden, "READ_ONLY", "server is running in read-only mode")
		return
	}
	if err := s.store.Clear(); err != nil {
		writeJSONError(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.hub.Broadcast("message.cleared", map[string]any{})
	writeJSON(w, http.StatusOK, map[string]any{"cleared": true})
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// senderClientID resolves the caller's SSE client ID so the UI can reliably
// distinguish its own stream messages from other people's messages. A claimed
// ID is only accepted when an active SSE peer with that ID shares the caller's IP.
func (s *Server) senderClientID(r *http.Request) string {
	id := strings.TrimSpace(r.Header.Get("X-LanBeam-Client-Id"))
	if id == "" {
		return ""
	}
	peer, ok := s.hub.PeerByID(id)
	if !ok || !strings.EqualFold(peer.IP, clientIP(r)) {
		return ""
	}
	return id
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}

func writeJSONErrorCode(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]any{
		"error": msg,
		"code":  code,
	})
}
