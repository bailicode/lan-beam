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
	"strings"
	"sync"
	"time"
)

// Server serves the LANBeam web UI, REST APIs, and SSE event stream.
type Server struct {
	opts     Options
	auth     *Authenticator
	hub      *Hub
	store    *MessageStore
	urlsMu   sync.RWMutex
	urls     []AddressInfo
	fwMu     sync.RWMutex
	fwReport FirewallReport
}

// NewServer initializes a Server from opts.
func NewServer(opts Options) (*Server, error) {
	if err := opts.Normalize(); err != nil {
		return nil, err
	}
	auth, err := NewAuthenticator(opts.PIN)
	if err != nil {
		return nil, err
	}
	store, err := NewMessageStore(opts.RootDir, opts.Persist)
	if err != nil {
		return nil, err
	}
	return &Server{
		opts:  opts,
		auth:  auth,
		hub:   NewHub(),
		store: store,
	}, nil
}

// Options returns the normalized server options.
func (s *Server) Options() Options {
	return s.opts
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

// Handler builds the HTTP router.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Public endpoints
	mux.HandleFunc("GET /api/info", s.handleInfo)
	mux.HandleFunc("POST /api/auth", s.handleAuth)
	mux.HandleFunc("POST /api/logout", s.handleLogout)

	// Protected endpoints
	protect := func(h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !s.auth.IsAuthenticated(r) {
				writeJSONError(w, http.StatusUnauthorized, "PIN authentication required")
				return
			}
			h(w, r)
		}
	}

	mux.HandleFunc("GET /api/qr", protect(s.handleQR))
	mux.HandleFunc("GET /api/events", protect(s.handleEvents))
	mux.HandleFunc("POST /api/peer", protect(s.handlePeerRename))

	mux.HandleFunc("GET /api/messages", protect(s.handleListMessages))
	mux.HandleFunc("POST /api/messages", protect(s.handleCreateMessage))
	mux.HandleFunc("DELETE /api/messages/{id}", protect(s.handleDeleteMessage))
	mux.HandleFunc("DELETE /api/messages", protect(s.handleClearMessages))

	mux.HandleFunc("GET /api/files", protect(s.handleListFiles))
	mux.HandleFunc("POST /api/upload", protect(s.handleUploadMultipart))
	mux.HandleFunc("PUT /api/upload/raw", protect(s.handleUploadRaw))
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

	if s.opts.Debug {
		return withAccessLog(mux)
	}
	return mux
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

// Serve runs the HTTP server on ln until ctx is canceled.
func (s *Server) Serve(ctx context.Context, ln net.Listener, urls []AddressInfo) error {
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
		err := srv.Serve(ln)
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
	authenticated := s.auth.IsAuthenticated(r)
	info := map[string]any{
		"title":         s.opts.Title,
		"version":       s.opts.Version,
		"readOnly":      s.opts.ReadOnly,
		"allowDelete":   s.opts.AllowDelete,
		"persist":       s.opts.Persist,
		"inboxDir":      s.opts.InboxDir,
		"authRequired":  s.auth.Enabled(),
		"authenticated": authenticated,
	}
	if authenticated {
		info["urls"] = s.getURLs()
		info["firewall"] = s.getFirewallReport()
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
		writeJSONError(w, http.StatusUnauthorized, "invalid PIN")
		return
	}
	s.auth.SetCookie(w)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": true})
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
	qr, err := EncodeQR(target)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = io.WriteString(w, qr.RenderSVG())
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

	client := s.hub.Register(name, clientIP(r))
	defer func() {
		s.hub.Unregister(client.Info.ID)
		s.hub.Broadcast("peers", s.hub.Peers())
	}()

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	// Send initial connection payload directly to this client
	initPayload, _ := json.Marshal(map[string]any{
		"clientId": client.Info.ID,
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

func (s *Server) handleListMessages(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"messages": s.store.List(),
	})
}

func (s *Server) handleCreateMessage(w http.ResponseWriter, r *http.Request) {
	if s.opts.ReadOnly {
		writeJSONError(w, http.StatusForbidden, "server is running in read-only mode")
		return
	}
	var text, sender string
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		var req struct {
			Text   string `json:"text"`
			Sender string `json:"sender"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 4<<20)).Decode(&req); err != nil {
			writeJSONError(w, http.StatusBadRequest, "invalid json body")
			return
		}
		text = req.Text
		sender = strings.TrimSpace(req.Sender)
	} else {
		// Allow `curl -d "hello from curl" http://ip:port/api/messages`
		raw, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "failed to read body")
			return
		}
		text = string(raw)
		sender = strings.TrimSpace(r.URL.Query().Get("sender"))
	}

	if strings.TrimSpace(text) == "" {
		writeJSONError(w, http.StatusBadRequest, "message text cannot be empty")
		return
	}
	if sender == "" {
		sender = "Anonymous"
	}
	msg, err := s.store.Add(Message{
		Type:     "text",
		Sender:   sender,
		SenderIP: clientIP(r),
		Text:     text,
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
		writeJSONError(w, http.StatusForbidden, "server is running in read-only mode")
		return
	}
	id := r.PathValue("id")
	if !s.store.Delete(id) {
		writeJSONError(w, http.StatusNotFound, "message not found")
		return
	}
	s.hub.Broadcast("message.deleted", map[string]any{"id": id})
	writeJSON(w, http.StatusOK, map[string]any{"deleted": id})
}

func (s *Server) handleClearMessages(w http.ResponseWriter, _ *http.Request) {
	if s.opts.ReadOnly {
		writeJSONError(w, http.StatusForbidden, "server is running in read-only mode")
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

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeJSONError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]any{"error": message})
}
