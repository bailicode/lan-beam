package share

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/bailicode/lan-beam/internal/i18n"
)

func newTestManager(t *testing.T, root string, optsMod func(*Options), actions HostActions) *Manager {
	t.Helper()
	opts := Options{
		RootDir: root,
		Host:    "127.0.0.1",
		Port:    0,
	}
	if optsMod != nil {
		optsMod(&opts)
	}
	if actions.DiagnoseFirewall == nil {
		actions.DiagnoseFirewall = func(_ string, _ int) FirewallReport {
			return FirewallReport{Blocked: false}
		}
	}
	m, err := NewManager(opts, true, actions)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if _, err := m.Start(context.Background()); err != nil {
		t.Fatalf("Manager.Start: %v", err)
	}
	select {
	case <-m.startupCleanupDone:
	case <-time.After(5 * time.Second):
		t.Fatal("startup inbox cleanup did not finish")
	}
	t.Cleanup(m.Close)
	return m
}

func TestManagerHostAuthAndIsolation(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir, func(o *Options) {
		o.PIN = "2468"
	}, HostActions{})
	h := m.Handler()

	// 1. Remote client cannot call /api/host/status even with valid token.
	req := httptest.NewRequest(http.MethodGet, "/api/host/status", nil)
	req.RemoteAddr = "192.168.1.55:54321"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("remote /api/host/status = %d, want 403", rec.Code)
	}

	// 2. Loopback client without token gets 403.
	req = httptest.NewRequest(http.MethodGet, "/api/host/status", nil)
	req.RemoteAddr = "127.0.0.1:54321"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("loopback no-token /api/host/status = %d, want 403", rec.Code)
	}

	// 3. Remote /api/info never leaks hostMode or rootDir.
	req = httptest.NewRequest(http.MethodGet, "/api/info", nil)
	req.RemoteAddr = "192.168.1.55:54321"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var remoteInfo map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &remoteInfo); err != nil {
		t.Fatalf("decode remote info: %v", err)
	}
	if _, ok := remoteInfo["hostMode"]; ok {
		t.Fatal("remote /api/info leaked hostMode")
	}
	if _, ok := remoteInfo["rootDir"]; ok {
		t.Fatal("remote /api/info leaked rootDir")
	}
	if remoteInfo["authenticated"] != false {
		t.Fatalf("remote should require PIN auth, got %v", remoteInfo["authenticated"])
	}

	// 4. Loopback bootstrap /?host_token=... sets HttpOnly cookie and redirects to /.
	req = httptest.NewRequest(http.MethodGet, "/?host_token="+m.HostToken(), nil)
	req.RemoteAddr = "127.0.0.1:54322"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/" {
		t.Fatalf("bootstrap redirect = %d loc=%q, want 302 /", rec.Code, rec.Header().Get("Location"))
	}
	cookies := rec.Result().Cookies()
	var hostCookie *http.Cookie
	for _, c := range cookies {
		if c.Name == hostCookieName {
			hostCookie = c
			break
		}
	}
	if hostCookie == nil || !hostCookie.HttpOnly {
		t.Fatal("expected HttpOnly host cookie")
	}

	// 5. Authorized host bypasses PIN and sees hostMode=true & rootDir.
	req = httptest.NewRequest(http.MethodGet, "/api/info", nil)
	req.RemoteAddr = "127.0.0.1:54323"
	req.AddCookie(hostCookie)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var hostInfo map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &hostInfo); err != nil {
		t.Fatalf("decode host info: %v", err)
	}
	if hostInfo["hostMode"] != true || hostInfo["authenticated"] != true {
		t.Fatalf("unexpected host info: %+v", hostInfo)
	}
	if hostInfo["rootDir"] == "" {
		t.Fatal("expected rootDir in host /api/info")
	}
}

func TestManagerHotReloadPauseAndActions(t *testing.T) {
	dir1 := t.TempDir()
	dir2 := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir1, "one.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir2, "two.txt"), []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}

	fwFixed := false
	var savedRoot string
	m := newTestManager(t, dir1, nil, HostActions{
		PickFolder: func(_ string) (string, error) {
			return dir2, nil
		},
		AllowFirewall: func(_ string, _ int, _ FirewallReport) error {
			fwFixed = true
			return nil
		},
		DiagnoseFirewall: func(_ string, _ int) FirewallReport {
			return FirewallReport{Blocked: !fwFixed, Reason: "blocked test"}
		},
		OnConfigChanged: func(opts Options) {
			savedRoot = opts.RootDir
		},
	})
	h := m.Handler()

	// Pick folder with apply=true switches RootDir live without changing port.
	origPort := m.Port()
	req := httptest.NewRequest(http.MethodPost, "/api/host/pick-folder", bytes.NewBufferString(`{"apply":true}`))
	req.RemoteAddr = "127.0.0.1:50001"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pick-folder = %d body=%s", rec.Code, rec.Body.String())
	}
	if m.Port() != origPort {
		t.Fatalf("port changed unexpectedly: %d -> %d", origPort, m.Port())
	}
	if savedRoot == "" || !strings.EqualFold(filepath.Base(savedRoot), filepath.Base(dir2)) {
		t.Fatalf("OnConfigChanged got %q, want %q", savedRoot, dir2)
	}

	// Verify /api/files serves dir2 content now.
	req = httptest.NewRequest(http.MethodGet, "/api/files", nil)
	req.RemoteAddr = "192.168.1.99:50002"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "two.txt") {
		t.Fatalf("expected two.txt after hot reload, got %d %s", rec.Code, rec.Body.String())
	}

	// Pause blocks non-loopback requests with 503 while host API stays accessible.
	req = httptest.NewRequest(http.MethodPost, "/api/host/pause", bytes.NewBufferString(`{"paused":true}`))
	req.RemoteAddr = "127.0.0.1:50003"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pause = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/files", nil)
	req.RemoteAddr = "192.168.1.99:50004"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("remote while paused = %d, want 503", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/host/status", nil)
	req.RemoteAddr = "127.0.0.1:50005"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("host status while paused = %d, want 200", rec.Code)
	}

	// Firewall allow updates report.
	req = httptest.NewRequest(http.MethodPost, "/api/host/firewall/allow", nil)
	req.RemoteAddr = "127.0.0.1:50006"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !fwFixed {
		t.Fatalf("firewall/allow = %d fwFixed=%v body=%s", rec.Code, fwFixed, rec.Body.String())
	}
	if m.Status().Firewall.Blocked {
		t.Fatal("expected firewall blocked=false after allow")
	}

	// Canceled pick folder returns canceled=true.
	m.actions.PickFolder = func(_ string) (string, error) {
		return "", errors.New("dialog canceled")
	}
	req = httptest.NewRequest(http.MethodPost, "/api/host/pick-folder", bytes.NewBufferString(`{"apply":true}`))
	req.RemoteAddr = "127.0.0.1:50007"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"canceled":true`) {
		t.Fatalf("canceled pick-folder = %d body=%s", rec.Code, rec.Body.String())
	}

	// Verify embedded web UI contains host control bar & persistent QR panel.
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "127.0.0.1:50009"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	html := rec.Body.String()
	for _, needle := range []string{`id="host-bar"`, `id="host-qr-panel"`, `id="host-settings-modal"`} {
		if !strings.Contains(html, needle) {
			t.Fatalf("embedded index.html missing %s", needle)
		}
	}

	_ = m.SetPaused(false)
	req = httptest.NewRequest(http.MethodGet, "/api/files", nil)
	req.RemoteAddr = "192.168.1.99:50008"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("remote after resume = %d, want 200", rec.Code)
	}
}

func newFakeRemoteTestServer(t *testing.T, handler http.Handler) *httptest.Server {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cloned := r.Clone(r.Context())
		if fakeIP := r.Header.Get("X-Test-Remote-IP"); fakeIP != "" {
			cloned.RemoteAddr = fakeIP
		}
		handler.ServeHTTP(w, cloned)
	}))
	t.Cleanup(ts.Close)
	return ts
}

func buildMultipartBody(t *testing.T, fields [][2]string, fileField, fileName, fileContent string) (string, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, kv := range fields {
		if err := mw.WriteField(kv[0], kv[1]); err != nil {
			t.Fatal(err)
		}
	}
	if fileField != "" {
		fw, err := mw.CreateFormFile(fileField, fileName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(fw, fileContent); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return mw.FormDataContentType(), &buf
}

func TestManagerIndependentDirPauseKeepsLiveStreamRunning(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "secret.txt"), []byte("top-secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "private_dir"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "private_dir", "secret2.txt"), []byte("hidden"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := newTestManager(t, dir, func(o *Options) {
		o.InboxDir = "received"
		o.AllowDelete = true
	}, HostActions{})
	ts := newFakeRemoteTestServer(t, m.Handler())

	const remoteIP = "192.168.1.88:50000"
	const hostIP = "127.0.0.1:50000"

	doReq := func(method, target, remoteAddr, contentType string, body io.Reader, hostAuth bool) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+target, body)
		if err != nil {
			t.Fatal(err)
		}
		if remoteAddr != "" {
			req.Header.Set("X-Test-Remote-IP", remoteAddr)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		if hostAuth {
			req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Upload a file via stream BEFORE pausing directory.
	resp := doReq(http.MethodPut, "/api/upload/raw?target=stream&name=pre.txt", remoteIP, "text/plain", strings.NewReader("before-pause"), false)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pre-pause stream upload = %d, want 200", resp.StatusCode)
	}

	// Open a live remote SSE connection before pausing directory.
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer sseCancel()
	sseReq, err := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/api/events?name=Phone", nil)
	if err != nil {
		t.Fatal(err)
	}
	sseReq.Header.Set("X-Test-Remote-IP", remoteIP)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp.Body.Close()

	type sseEvent struct {
		name string
		data string
	}
	events := make(chan sseEvent, 32)
	sseClosed := make(chan struct{})
	go func() {
		defer close(sseClosed)
		scanner := bufio.NewScanner(sseResp.Body)
		var curName string
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "event: ") {
				curName = strings.TrimPrefix(line, "event: ")
			} else if strings.HasPrefix(line, "data: ") {
				events <- sseEvent{name: curName, data: strings.TrimPrefix(line, "data: ")}
			}
		}
	}()

	waitEvent := func(wantName, wantSubstr string) sseEvent {
		t.Helper()
		deadline := time.After(4 * time.Second)
		for {
			select {
			case ev := <-events:
				if ev.name == wantName && (wantSubstr == "" || strings.Contains(ev.data, wantSubstr)) {
					return ev
				}
			case <-sseClosed:
				t.Fatalf("SSE connection closed unexpectedly while waiting for %q", wantName)
			case <-deadline:
				t.Fatalf("timed out waiting for SSE event %q containing %q", wantName, wantSubstr)
			}
		}
	}

	waitEvent("connected", "")

	// Remote caller cannot toggle dir-pause.
	resp = doReq(http.MethodPost, "/api/host/dir-pause", remoteIP, "application/json", strings.NewReader(`{"paused":true}`), true)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("remote /api/host/dir-pause = %d, want 403", resp.StatusCode)
	}

	// Host pauses shared directory independently.
	resp = doReq(http.MethodPost, "/api/host/dir-pause", hostIP, "application/json", strings.NewReader(`{"paused":true}`), true)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("host /api/host/dir-pause = %d, want 200", resp.StatusCode)
	}

	// SSE must stay open and deliver host.status with dirPaused=true.
	waitEvent("host.status", `"dirPaused":true`)

	// Remote /api/info reports dirPaused=true without leaking hostMode or rootDir.
	resp = doReq(http.MethodGet, "/api/info", remoteIP, "", nil, false)
	var remoteInfo map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&remoteInfo); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if remoteInfo["dirPaused"] != true {
		t.Fatalf("remote /api/info dirPaused = %v, want true", remoteInfo["dirPaused"])
	}
	if _, ok := remoteInfo["hostMode"]; ok {
		t.Fatal("remote /api/info leaked hostMode")
	}
	if _, ok := remoteInfo["rootDir"]; ok {
		t.Fatal("remote /api/info leaked rootDir")
	}

	// All remote shared-directory operations must return 503.
	ctDir, bodyDir := buildMultipartBody(t, [][2]string{{"sender", "Phone"}}, "file", "bad.txt", "nope")
	ctFieldDir, bodyFieldDir := buildMultipartBody(t, [][2]string{{"target", "dir"}}, "file", "bad2.txt", "nope")
	dirBlockedCases := []struct {
		name        string
		method      string
		target      string
		contentType string
		body        func() io.Reader
	}{
		{"list", http.MethodGet, "/api/files", "", nil},
		{"download", http.MethodGet, "/api/download?path=secret.txt", "", nil},
		{"preview", http.MethodGet, "/api/preview?path=secret.txt", "", nil},
		{"zip root", http.MethodGet, "/api/zip?path=", "", nil},
		{"zip private_dir", http.MethodGet, "/api/zip?path=private_dir", "", nil},
		{"zip post", http.MethodPost, "/api/zip", "application/json", func() io.Reader { return strings.NewReader(`{"paths":["secret.txt"]}`) }},
		{"mkdir", http.MethodPost, "/api/mkdir", "application/json", func() io.Reader { return strings.NewReader(`{"path":"","name":"blocked"}`) }},
		{"delete", http.MethodDelete, "/api/files?path=secret.txt", "", nil},
		{"raw dir", http.MethodPut, "/api/upload/raw?target=dir&name=x.txt", "text/plain", func() io.Reader { return strings.NewReader("nope") }},
		{"raw exact", http.MethodPut, "/api/upload/raw?exact=1&path=secret.txt", "text/plain", func() io.Reader { return strings.NewReader("overwrite") }},
		{"multipart query dir", http.MethodPost, "/api/upload?target=dir", ctDir, func() io.Reader { return bytes.NewReader(bodyDir.Bytes()) }},
		{"multipart field dir", http.MethodPost, "/api/upload", ctFieldDir, func() io.Reader { return bytes.NewReader(bodyFieldDir.Bytes()) }},
		{"folder init dir", http.MethodPost, "/api/upload/folder/init", "application/json", func() io.Reader { return strings.NewReader(`{"folderName":"d","target":"dir"}`) }},
		{"folder complete private_dir", http.MethodPost, "/api/upload/folder/complete", "application/json", func() io.Reader { return strings.NewReader(`{"rootRelPath":"private_dir","target":"stream"}`) }},
	}
	for _, tc := range dirBlockedCases {
		var rdr io.Reader
		if tc.body != nil {
			rdr = tc.body()
		}
		resp = doReq(tc.method, tc.target, remoteIP, tc.contentType, rdr, false)
		respBody, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusServiceUnavailable {
			t.Errorf("dir-paused %s = %d body=%s, want 503", tc.name, resp.StatusCode, strings.TrimSpace(string(respBody)))
		}
	}

	// secret.txt must remain untouched.
	gotSecret, err := os.ReadFile(filepath.Join(dir, "secret.txt"))
	if err != nil || string(gotSecret) != "top-secret" {
		t.Fatalf("secret.txt altered while dir paused: %q err=%v", gotSecret, err)
	}

	// Unauthenticated loopback gets 503; authorized host still gets 200.
	resp = doReq(http.MethodGet, "/api/files", hostIP, "", nil, false)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("unauth loopback /api/files while dir paused = %d, want 503", resp.StatusCode)
	}
	resp = doReq(http.MethodGet, "/api/files", hostIP, "", nil, true)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("authorized host /api/files while dir paused = %d, want 200", resp.StatusCode)
	}

	// Live stream messaging works over the SAME SSE connection.
	resp = doReq(http.MethodPost, "/api/messages", remoteIP, "application/json", strings.NewReader(`{"text":"live while paused","sender":"Phone"}`), false)
	var createdMsg Message
	if err := json.NewDecoder(resp.Body).Decode(&createdMsg); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/messages while dir paused = %d, want 201", resp.StatusCode)
	}
	waitEvent("message.created", "live while paused")

	// Stream raw upload + download + preview succeed while dir paused.
	resp = doReq(http.MethodPut, "/api/upload/raw?target=stream&name=live.txt", remoteIP, "text/plain", strings.NewReader("stream-content"), false)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("raw stream upload while dir paused = %d, want 200", resp.StatusCode)
	}
	for _, p := range []string{"received/live.txt", "received/pre.txt"} {
		resp = doReq(http.MethodGet, "/api/download?path="+url.QueryEscape(p), remoteIP, "", nil, false)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("download stream attachment %s = %d, want 200", p, resp.StatusCode)
		}
		resp = doReq(http.MethodGet, "/api/preview?path="+url.QueryEscape(p), remoteIP, "", nil, false)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("preview stream attachment %s = %d, want 200", p, resp.StatusCode)
		}
	}

	// Default multipart stream upload succeeds.
	ctStream, bodyStream := buildMultipartBody(t, [][2]string{{"sender", "Phone"}}, "file", "mp.txt", "multipart-ok")
	resp = doReq(http.MethodPost, "/api/upload", remoteIP, ctStream, bodyStream, false)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("multipart stream upload while dir paused = %d, want 200", resp.StatusCode)
	}

	// Stream folder upload (init -> exact=1 -> complete) + zip + child download succeed.
	resp = doReq(http.MethodPost, "/api/upload/folder/init", remoteIP, "application/json", strings.NewReader(`{"folderName":"livefolder","target":"stream"}`), false)
	var initRes struct {
		RootRelPath string `json:"rootRelPath"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&initRes); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || initRes.RootRelPath == "" {
		t.Fatalf("folder init stream while dir paused = %d init=%+v", resp.StatusCode, initRes)
	}
	childRel := initRes.RootRelPath + "/a.txt"
	resp = doReq(http.MethodPut, "/api/upload/raw?exact=1&announce=0&path="+url.QueryEscape(childRel), remoteIP, "text/plain", strings.NewReader("inside-folder"), false)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("folder child upload while dir paused = %d, want 200", resp.StatusCode)
	}
	compBody, _ := json.Marshal(map[string]string{"rootRelPath": initRes.RootRelPath, "sender": "Phone", "target": "stream"})
	resp = doReq(http.MethodPost, "/api/upload/folder/complete", remoteIP, "application/json", bytes.NewReader(compBody), false)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("folder complete stream while dir paused = %d, want 200", resp.StatusCode)
	}
	resp = doReq(http.MethodGet, "/api/download?path="+url.QueryEscape(childRel), remoteIP, "", nil, false)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("download child of stream folder = %d, want 200", resp.StatusCode)
	}
	resp = doReq(http.MethodGet, "/api/zip?path="+url.QueryEscape(initRes.RootRelPath), remoteIP, "", nil, false)
	zipBytes, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("zip stream folder = %d, want 200", resp.StatusCode)
	}
	if _, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes))); err != nil {
		t.Fatalf("invalid stream folder zip: %v", err)
	}

	// GET /api/messages lists both pre-pause and new messages; DELETE message works.
	resp = doReq(http.MethodGet, "/api/messages", remoteIP, "", nil, false)
	msgBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(msgBody), "pre.txt") || !strings.Contains(string(msgBody), "live while paused") {
		t.Fatalf("GET /api/messages missing expected content: %d %s", resp.StatusCode, msgBody)
	}
	resp = doReq(http.MethodDelete, "/api/messages/"+createdMsg.ID, remoteIP, "", nil, false)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("DELETE /api/messages while dir paused = %d, want 200", resp.StatusCode)
	}

	// Updating unrelated config preserves dirPaused=true.
	resp = doReq(http.MethodPost, "/api/host/config", hostIP, "application/json", strings.NewReader(`{"title":"UpdatedTitle"}`), true)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !m.IsDirPaused() {
		t.Fatalf("config update did not preserve dirPaused: status=%d dirPaused=%v", resp.StatusCode, m.IsDirPaused())
	}

	// Re-open SSE (since UpdateConfig without rebind closes old hub) and resume directory.
	sseCancel()
	sseCtx2, sseCancel2 := context.WithTimeout(context.Background(), 10*time.Second)
	defer sseCancel2()
	sseReq2, _ := http.NewRequestWithContext(sseCtx2, http.MethodGet, ts.URL+"/api/events?name=Phone2", nil)
	sseReq2.Header.Set("X-Test-Remote-IP", remoteIP)
	sseResp2, err := http.DefaultClient.Do(sseReq2)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp2.Body.Close()
	events2 := make(chan sseEvent, 16)
	go func() {
		sc := bufio.NewScanner(sseResp2.Body)
		var name string
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				name = strings.TrimPrefix(line, "event: ")
			} else if strings.HasPrefix(line, "data: ") {
				events2 <- sseEvent{name: name, data: strings.TrimPrefix(line, "data: ")}
			}
		}
	}()
	waitEvent2 := func(wantName, wantSubstr string) {
		t.Helper()
		deadline := time.After(4 * time.Second)
		for {
			select {
			case ev := <-events2:
				if ev.name == wantName && (wantSubstr == "" || strings.Contains(ev.data, wantSubstr)) {
					return
				}
			case <-deadline:
				t.Fatalf("timed out waiting for %q (%q)", wantName, wantSubstr)
			}
		}
	}
	waitEvent2("connected", "")

	resp = doReq(http.MethodPost, "/api/host/dir-pause", hostIP, "application/json", strings.NewReader(`{"paused":false}`), true)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("resume dir-pause = %d, want 200", resp.StatusCode)
	}
	waitEvent2("host.status", `"dirPaused":false`)

	for _, ep := range []string{"/api/files", "/api/download?path=secret.txt"} {
		resp = doReq(http.MethodGet, ep, remoteIP, "", nil, false)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("remote %s after dir resume = %d, want 200", ep, resp.StatusCode)
		}
	}

	// Verify embedded index.html contains independent dir-pause UI elements.
	resp = doReq(http.MethodGet, "/", hostIP, "", nil, false)
	htmlBytes, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	html := string(htmlBytes)
	for _, needle := range []string{`id="host-dir-pause-btn"`, `id="pane-dir-pause-btn"`, `id="dir-host-paused-banner"`, `id="files-paused-state"`} {
		if !strings.Contains(html, needle) {
			t.Fatalf("embedded index.html missing %s", needle)
		}
	}
}

func TestDirPauseWithInboxAtRootDoesNotLeakSiblingFiles(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "root_secret.txt"), []byte("do-not-leak"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newTestManager(t, dir, func(o *Options) {
		o.InboxDir = "."
		o.DirPaused = true
	}, HostActions{})
	h := m.Handler()

	// Stream upload writes into root.
	req := httptest.NewRequest(http.MethodPut, "/api/upload/raw?target=stream&name=stream_ok.txt", strings.NewReader("allowed"))
	req.RemoteAddr = "192.168.1.50:51001"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("stream upload = %d body=%s, want 200", rec.Code, rec.Body.String())
	}

	// Stream attachment is accessible.
	req = httptest.NewRequest(http.MethodGet, "/api/download?path=stream_ok.txt", nil)
	req.RemoteAddr = "192.168.1.50:51002"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || rec.Body.String() != "allowed" {
		t.Fatalf("download stream_ok.txt = %d body=%q, want 200 allowed", rec.Code, rec.Body.String())
	}

	// Sibling file and root zip are blocked.
	for _, ep := range []string{"/api/download?path=root_secret.txt", "/api/zip?path="} {
		req = httptest.NewRequest(http.MethodGet, ep, nil)
		req.RemoteAddr = "192.168.1.50:51003"
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET %s = %d, want 503", ep, rec.Code)
		}
	}
}

func TestDirPauseMidStreamFolderUpload(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir, nil, HostActions{})
	h := m.Handler()

	// Start stream folder upload while directory sharing is active.
	req := httptest.NewRequest(http.MethodPost, "/api/upload/folder/init", strings.NewReader(`{"folderName":"midfolder","target":"stream"}`))
	req.RemoteAddr = "192.168.1.60:52001"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("folder init = %d body=%s", rec.Code, rec.Body.String())
	}
	var initRes struct {
		RootRelPath string `json:"rootRelPath"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &initRes); err != nil {
		t.Fatal(err)
	}

	// Pause shared directory mid-upload.
	m.SetDirPaused(true)

	// Upload child file and complete folder upload.
	childRel := initRes.RootRelPath + "/part.txt"
	req = httptest.NewRequest(http.MethodPut, "/api/upload/raw?exact=1&announce=0&path="+url.QueryEscape(childRel), strings.NewReader("chunk"))
	req.RemoteAddr = "192.168.1.60:52002"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mid-pause child upload = %d body=%s, want 200", rec.Code, rec.Body.String())
	}

	compBody, _ := json.Marshal(map[string]string{"rootRelPath": initRes.RootRelPath, "sender": "Peer", "target": "stream"})
	req = httptest.NewRequest(http.MethodPost, "/api/upload/folder/complete", bytes.NewReader(compBody))
	req.RemoteAddr = "192.168.1.60:52003"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("mid-pause folder complete = %d body=%s, want 200", rec.Code, rec.Body.String())
	}

	// Zip download of the completed stream folder succeeds.
	req = httptest.NewRequest(http.MethodGet, "/api/zip?path="+url.QueryEscape(initRes.RootRelPath), nil)
	req.RemoteAddr = "192.168.1.60:52004"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("zip completed stream folder = %d, want 200", rec.Code)
	}
	if _, err := zip.NewReader(bytes.NewReader(rec.Body.Bytes()), int64(rec.Body.Len())); err != nil {
		t.Fatalf("invalid zip: %v", err)
	}
}

func TestManagerPausedFriendlyHTMLAndAPISemantics(t *testing.T) {
	dir := t.TempDir()
	const rawTitle = "LANBeam <Test> & Share"
	m := newTestManager(t, dir, func(o *Options) {
		o.Title = rawTitle
	}, HostActions{})
	h := m.Handler()

	// Pause via loopback host API.
	req := httptest.NewRequest(http.MethodPost, "/api/host/pause", bytes.NewBufferString(`{"paused":true}`))
	req.RemoteAddr = "127.0.0.1:53001"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("pause = %d body=%s, want 200", rec.Code, rec.Body.String())
	}

	// Remote browser GET / receives friendly self-contained HTML with escaped title.
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.44:53002"
	req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("remote GET / while paused = %d, want 503", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("remote GET / Content-Type = %q, want text/html", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("remote GET / Cache-Control = %q, want no-store", cc)
	}
	htmlBody := rec.Body.String()
	if strings.HasPrefix(strings.TrimSpace(htmlBody), "{") {
		t.Fatalf("remote GET / returned raw JSON instead of friendly HTML: %s", htmlBody)
	}
	for _, needle := range []string{
		"<!DOCTYPE html>",
		`<body oncontextmenu="return false">`,
		"共享已暂停",
		"<svg",
		"LANBeam &lt;Test&gt; &amp; Share",
		"/api/info",
	} {
		if !strings.Contains(htmlBody, needle) {
			t.Errorf("paused HTML missing %q", needle)
		}
	}
	if strings.Contains(htmlBody, "<Test>") {
		t.Fatal("paused HTML did not escape title metacharacters")
	}

	// Remote HEAD / returns 503 text/html with empty body.
	req = httptest.NewRequest(http.MethodHead, "/", nil)
	req.RemoteAddr = "192.168.1.44:53003"
	req.Header.Set("Accept", "text/html")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("remote HEAD / while paused = %d, want 503", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("remote HEAD / Content-Type = %q, want text/html", ct)
	}
	if rec.Body.Len() != 0 {
		t.Fatalf("remote HEAD / expected empty body, got %d bytes", rec.Body.Len())
	}

	// Remote GET /api/info returns minimal 200 JSON with paused=true and no host leaks.
	req = httptest.NewRequest(http.MethodGet, "/api/info", nil)
	req.RemoteAddr = "192.168.1.44:53004"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("remote GET /api/info while paused = %d, want 200", rec.Code)
	}
	var info map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decode /api/info: %v", err)
	}
	if info["paused"] != true || info["title"] != rawTitle {
		t.Fatalf("unexpected paused /api/info: %+v", info)
	}
	for _, forbidden := range []string{"hostMode", "rootDir", "urls", "firewall"} {
		if _, leaked := info[forbidden]; leaked {
			t.Fatalf("paused /api/info leaked %q", forbidden)
		}
	}

	// Remote API endpoints return structured 503 JSON with HOST_PAUSED.
	apiCases := []struct {
		method string
		target string
	}{
		{http.MethodGet, "/api/files"},
		{http.MethodGet, "/api/messages"},
		{http.MethodGet, "/api/download?path=x.txt"},
		{http.MethodPut, "/api/upload/raw?name=x.txt"},
	}
	for _, tc := range apiCases {
		req = httptest.NewRequest(tc.method, tc.target, nil)
		req.RemoteAddr = "192.168.1.44:53005"
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Errorf("%s %s while paused = %d, want 503", tc.method, tc.target, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
			t.Errorf("%s %s Content-Type = %q, want application/json", tc.method, tc.target, ct)
		}
		body := rec.Body.String()
		if !strings.Contains(body, `"code":"HOST_PAUSED"`) || !strings.Contains(body, `"paused":true`) {
			t.Errorf("%s %s missing HOST_PAUSED payload: %s", tc.method, tc.target, body)
		}
	}

	// Authorized host still accesses GET / and /api/host/status with 200.
	for _, target := range []string{"/", "/api/host/status"} {
		req = httptest.NewRequest(http.MethodGet, target, nil)
		req.RemoteAddr = "127.0.0.1:53006"
		req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("host GET %s while paused = %d, want 200", target, rec.Code)
		}
	}

	// After resume, remote GET / serves the app and /api/info reports paused=false.
	_ = m.SetPaused(false)
	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "192.168.1.44:53007"
	req.Header.Set("Accept", "text/html")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `id="app"`) {
		t.Fatalf("remote GET / after resume = %d len=%d, want 200 with app", rec.Code, rec.Body.Len())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/info", nil)
	req.RemoteAddr = "192.168.1.44:53008"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("remote GET /api/info after resume = %d, want 200", rec.Code)
	}
	info = nil
	if err := json.Unmarshal(rec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decode /api/info after resume: %v", err)
	}
	if info["paused"] != false {
		t.Fatalf("remote /api/info paused after resume = %v, want false", info["paused"])
	}
}

func TestManagerPauseBroadcastsToAllClientsAndAllowsResumeReconnect(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir, nil, HostActions{})
	ts := newFakeRemoteTestServer(t, m.Handler())

	type sseEvent struct {
		name string
		data string
	}
	type sseClient struct {
		label  string
		events chan sseEvent
		closed chan struct{}
		cancel context.CancelFunc
	}

	openSSE := func(label, name, remoteAddr string, hostAuth bool) *sseClient {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events?name="+url.QueryEscape(name), nil)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		req.Header.Set("X-Test-Remote-IP", remoteAddr)
		if hostAuth {
			req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			t.Fatalf("%s SSE connect status = %d, want 200", label, resp.StatusCode)
		}
		c := &sseClient{
			label:  label,
			events: make(chan sseEvent, 32),
			closed: make(chan struct{}),
			cancel: cancel,
		}
		t.Cleanup(func() {
			cancel()
			_ = resp.Body.Close()
		})
		go func() {
			defer close(c.closed)
			defer resp.Body.Close()
			sc := bufio.NewScanner(resp.Body)
			var curName string
			for sc.Scan() {
				line := sc.Text()
				if strings.HasPrefix(line, "event: ") {
					curName = strings.TrimPrefix(line, "event: ")
				} else if strings.HasPrefix(line, "data: ") {
					c.events <- sseEvent{name: curName, data: strings.TrimPrefix(line, "data: ")}
				}
			}
		}()
		return c
	}

	waitEvent := func(c *sseClient, wantName, wantSubstr string) {
		t.Helper()
		deadline := time.After(4 * time.Second)
		for {
			select {
			case ev := <-c.events:
				if ev.name == wantName && (wantSubstr == "" || strings.Contains(ev.data, wantSubstr)) {
					return
				}
			case <-c.closed:
				// Drain any buffered events already parsed before closing.
				for {
					select {
					case ev := <-c.events:
						if ev.name == wantName && (wantSubstr == "" || strings.Contains(ev.data, wantSubstr)) {
							return
						}
					default:
						t.Fatalf("%s SSE closed before receiving %q containing %q", c.label, wantName, wantSubstr)
					}
				}
			case <-deadline:
				t.Fatalf("%s timed out waiting for SSE event %q containing %q", c.label, wantName, wantSubstr)
			}
		}
	}

	waitClosed := func(c *sseClient) {
		t.Helper()
		select {
		case <-c.closed:
		case <-time.After(4 * time.Second):
			t.Fatalf("%s SSE did not close cleanly after pause", c.label)
		}
	}

	postPause := func(paused bool) {
		t.Helper()
		body := `{"paused":false}`
		if paused {
			body = `{"paused":true}`
		}
		req, err := http.NewRequest(http.MethodPost, ts.URL+"/api/host/pause", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Remote-IP", "127.0.0.1:54000")
		req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("POST /api/host/pause(%v) = %d, want 200", paused, resp.StatusCode)
		}
	}

	// Open 3 simultaneous SSE connections.
	phoneA := openSSE("PhoneA", "PhoneA", "192.168.1.10:50001", false)
	phoneB := openSSE("PhoneB", "PhoneB", "192.168.1.11:50002", false)
	host := openSSE("Host", "Host", "127.0.0.1:50003", true)

	waitEvent(phoneA, "connected", "")
	waitEvent(phoneB, "connected", "")
	waitEvent(host, "connected", "")

	// Host pauses sharing: all 3 clients receive host.status paused=true; remote streams close, host stays open.
	postPause(true)
	waitEvent(phoneA, "host.status", `"paused":true`)
	waitEvent(phoneB, "host.status", `"paused":true`)
	waitEvent(host, "host.status", `"paused":true`)
	waitClosed(phoneA)
	waitClosed(phoneB)
	select {
	case <-host.closed:
		t.Fatal("host SSE closed unexpectedly when pausing LAN sharing")
	default:
	}

	// Host resumes sharing: same host SSE receives paused=false; remote clients reconnect and receive broadcasts.
	postPause(false)
	waitEvent(host, "host.status", `"paused":false`)

	phoneA2 := openSSE("PhoneA2", "PhoneA", "192.168.1.10:50011", false)
	phoneB2 := openSSE("PhoneB2", "PhoneB", "192.168.1.11:50012", false)
	waitEvent(phoneA2, "connected", "")
	waitEvent(phoneB2, "connected", "")

	msgReq, err := http.NewRequest(http.MethodPost, ts.URL+"/api/messages", strings.NewReader(`{"text":"after-resume","sender":"PhoneA"}`))
	if err != nil {
		t.Fatal(err)
	}
	msgReq.Header.Set("Content-Type", "application/json")
	msgReq.Header.Set("X-Test-Remote-IP", "192.168.1.10:50013")
	msgResp, err := http.DefaultClient.Do(msgReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = msgResp.Body.Close()
	if msgResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/messages after resume = %d, want 201", msgResp.StatusCode)
	}

	waitEvent(phoneA2, "message.created", "after-resume")
	waitEvent(phoneB2, "message.created", "after-resume")
	waitEvent(host, "message.created", "after-resume")

	// Second pause cycle: reconnected clients again receive host.status paused=true.
	postPause(true)
	waitEvent(phoneA2, "host.status", `"paused":true`)
	waitEvent(phoneB2, "host.status", `"paused":true`)
	waitClosed(phoneA2)
	waitClosed(phoneB2)
}

func TestEmbeddedWebUIPauseAndEnterToSendGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)
	for _, needle := range []string{
		`id="paused-screen"`,
		`id="paused-retry-btn"`,
		`enterkeyhint="send"`,
		`Enter 发送`,
		`Shift+Enter 换行`,
	} {
		if !strings.Contains(indexHTML, needle) {
			t.Errorf("embedded index.html missing %q", needle)
		}
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	for _, needle := range []string{
		`showPausedScreen`,
		`HOST_PAUSED`,
		`compositionstart`,
		`compositionend`,
		`ev.isComposing`,
		`ev.keyCode === 229`,
		`!ev.shiftKey`,
		`probePausedOnError`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("embedded app.js missing %q", needle)
		}
	}
}

func TestEmbeddedWebUIThreePaneLayoutGuardrails(t *testing.T) {
	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)
	for _, needle := range []string{
		`.workspace.host-mode:not(.qr-collapsed):not(.expand-stream):not(.expand-files)`,
		`@media (max-width: 1140px)`,
		`@media (max-width: 899px)`,
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("embedded style.css missing %q", needle)
		}
	}
	if strings.Contains(css, `@media (max-width: 1023px)`) {
		t.Errorf("embedded style.css must not use legacy 1023px mobile collapse breakpoint")
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	for _, needle := range []string{
		`MOBILE_BREAKPOINT = 900`,
		`isMobileViewport()`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("embedded app.js missing %q", needle)
		}
	}
	if strings.Contains(appJS, `window.innerWidth < 1024`) {
		t.Errorf("embedded app.js must not use legacy window.innerWidth < 1024 check")
	}
}

func TestAccessLogStoreCapAndDedupWindow(t *testing.T) {
	store := NewAccessLogStore()
	now := time.Date(2026, 12, 22, 12, 0, 0, 0, time.UTC)
	store.nowFn = func() time.Time { return now }

	base := AccessLogEntry{
		Action:   AccessActionDownload,
		Path:     "docs/report.pdf",
		Name:     "report.pdf",
		Size:     1024,
		PeerIP:   "192.168.1.20",
		PeerName: "Phone",
	}

	// Range chunk 1 records.
	if _, _, ok := store.Record(base, true); !ok {
		t.Fatal("expected first Range chunk to record")
	}
	// Range chunk 2 at +15s deduplicates and slides window.
	now = now.Add(15 * time.Second)
	if _, _, ok := store.Record(base, true); ok {
		t.Fatal("expected Range chunk within 30s to deduplicate")
	}
	// Range chunk 3 at +20s from chunk 2 (35s from chunk 1) still deduplicates due to sliding window.
	now = now.Add(20 * time.Second)
	if _, _, ok := store.Record(base, true); ok {
		t.Fatal("expected Range chunk within sliding 30s window to deduplicate")
	}
	// Range chunk 4 at +31s from chunk 3 records a new entry.
	now = now.Add(31 * time.Second)
	if _, _, ok := store.Record(base, true); !ok {
		t.Fatal("expected Range chunk after 30s window expiry to record")
	}
	// Non-Range downloads are never deduped even within the same second.
	if _, _, ok := store.Record(base, false); !ok {
		t.Fatal("expected non-Range download to record immediately")
	}

	snap := store.Snapshot()
	if len(snap.Logs) != 3 {
		t.Fatalf("logs len = %d, want 3", len(snap.Logs))
	}
	if snap.Stats["docs/report.pdf"].DownloadCount != 3 {
		t.Fatalf("DownloadCount = %d, want 3", snap.Stats["docs/report.pdf"].DownloadCount)
	}

	// Verify 200-entry log cap (newest first) while cumulative stats keep full count.
	store.Clear()
	for i := 0; i < 205; i++ {
		now = now.Add(time.Second)
		e := base
		e.Path = "batch.bin"
		if i == 204 {
			e.Name = "newest.bin"
		}
		store.Record(e, false)
	}
	snap = store.Snapshot()
	if len(snap.Logs) != maxAccessLogs {
		t.Fatalf("capped logs len = %d, want %d", len(snap.Logs), maxAccessLogs)
	}
	if snap.Logs[0].Name != "newest.bin" {
		t.Fatalf("expected newest entry first, got %q", snap.Logs[0].Name)
	}
	if snap.Stats["batch.bin"].DownloadCount != 205 {
		t.Fatalf("cumulative DownloadCount = %d, want 205", snap.Stats["batch.bin"].DownloadCount)
	}
}

func TestHostFileAccessTrackingIsolationAndRangeDedup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "doc.txt"), []byte("hello world preview & download"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "folder"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "folder", "a.txt"), []byte("aaa"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("bbb"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := newTestManager(t, dir, nil, HostActions{})
	ts := newFakeRemoteTestServer(t, m.Handler())

	type sseEvent struct {
		name string
		data string
	}
	openSSE := func(label, name, remoteAddr string, hostAuth bool) (chan sseEvent, func()) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events?name="+url.QueryEscape(name), nil)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		req.Header.Set("X-Test-Remote-IP", remoteAddr)
		if hostAuth {
			req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			t.Fatalf("%s SSE status = %d, want 200", label, resp.StatusCode)
		}
		ch := make(chan sseEvent, 64)
		done := func() {
			cancel()
			_ = resp.Body.Close()
		}
		t.Cleanup(done)
		go func() {
			defer resp.Body.Close()
			sc := bufio.NewScanner(resp.Body)
			var curName string
			for sc.Scan() {
				line := sc.Text()
				if strings.HasPrefix(line, "event: ") {
					curName = strings.TrimPrefix(line, "event: ")
				} else if strings.HasPrefix(line, "data: ") {
					ch <- sseEvent{name: curName, data: strings.TrimPrefix(line, "data: ")}
				}
			}
		}()
		return ch, done
	}

	waitEvent := func(label string, ch chan sseEvent, wantName, wantSubstr string) sseEvent {
		t.Helper()
		deadline := time.After(4 * time.Second)
		for {
			select {
			case ev := <-ch:
				if ev.name == wantName && (wantSubstr == "" || strings.Contains(ev.data, wantSubstr)) {
					return ev
				}
			case <-deadline:
				t.Fatalf("%s timed out waiting for %q (%q)", label, wantName, wantSubstr)
			}
		}
	}

	doReq := func(method, target, remoteAddr, contentType string, body io.Reader, headers map[string]string, hostAuth bool) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+target, body)
		if err != nil {
			t.Fatal(err)
		}
		if remoteAddr != "" {
			req.Header.Set("X-Test-Remote-IP", remoteAddr)
		}
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		if hostAuth {
			req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	const hostIP = "127.0.0.1:55001"
	const remoteIP = "192.168.1.88:55002"

	hostCh, _ := openSSE("Host", "HostPC", hostIP, true)
	remoteCh, _ := openSSE("Remote", "PhoneClient", remoteIP, false)
	waitEvent("Host", hostCh, "connected", "")
	waitEvent("Remote", remoteCh, "connected", "")

	// Host self-access must NOT be logged.
	for _, ep := range []string{"/api/preview?path=doc.txt", "/api/download?path=doc.txt"} {
		r := doReq(http.MethodGet, ep, hostIP, "", nil, nil, true)
		_ = r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("host %s = %d", ep, r.StatusCode)
		}
	}
	if len(m.AccessLogs().Logs) != 0 {
		t.Fatalf("expected host self-access not logged, got %+v", m.AccessLogs().Logs)
	}

	// Remote preview, inline download (preview), regular download, folder zip, multi-path zip.
	remoteOps := []struct {
		method      string
		target      string
		contentType string
		body        string
		wantSubstr  string
	}{
		{http.MethodGet, "/api/preview?path=doc.txt", "", "", `"action":"preview"`},
		{http.MethodGet, "/api/download?inline=1&path=doc.txt", "", "", `"action":"preview"`},
		{http.MethodGet, "/api/download?path=doc.txt", "", "", `"action":"download"`},
		{http.MethodGet, "/api/zip?path=folder", "", "", `"action":"zip"`},
		{http.MethodPost, "/api/zip", "application/json", `{"paths":["doc.txt","b.txt"]}`, `"action":"zip"`},
	}
	for _, op := range remoteOps {
		var rdr io.Reader
		if op.body != "" {
			rdr = strings.NewReader(op.body)
		}
		r := doReq(op.method, op.target, remoteIP, op.contentType, rdr, nil, false)
		_, _ = io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()
		if r.StatusCode != http.StatusOK {
			t.Fatalf("remote %s %s = %d, want 200", op.method, op.target, r.StatusCode)
		}
		ev := waitEvent("Host", hostCh, "host.access", op.wantSubstr)
		if !strings.Contains(ev.data, `"peerName":"PhoneClient"`) || !strings.Contains(ev.data, `"peerIP":"192.168.1.88"`) {
			t.Fatalf("host.access missing peer info: %s", ev.data)
		}
	}

	// Remote HEAD download is ignored.
	r := doReq(http.MethodHead, "/api/download?path=b.txt", remoteIP, "", nil, nil, false)
	_ = r.Body.Close()
	if r.StatusCode != http.StatusOK {
		t.Fatalf("HEAD /api/download = %d, want 200", r.StatusCode)
	}

	// Remote 3 Range requests on b.txt record only 1 download entry.
	for _, rng := range []string{"bytes=0-0", "bytes=1-1", "bytes=2-2"} {
		r = doReq(http.MethodGet, "/api/download?path=b.txt", remoteIP, "", nil, map[string]string{"Range": rng}, false)
		_, _ = io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()
		if r.StatusCode != http.StatusPartialContent {
			t.Fatalf("Range %s = %d, want 206", rng, r.StatusCode)
		}
	}
	waitEvent("Host", hostCh, "host.access", `"path":"b.txt"`)

	// Send marker message and verify Remote SSE received ZERO host.access events.
	msgResp := doReq(http.MethodPost, "/api/messages", hostIP, "application/json", strings.NewReader(`{"text":"marker-check"}`), nil, true)
	_ = msgResp.Body.Close()
	if msgResp.StatusCode != http.StatusCreated {
		t.Fatalf("marker POST /api/messages = %d, want 201", msgResp.StatusCode)
	}
	deadline := time.After(4 * time.Second)
	for {
		select {
		case ev := <-remoteCh:
			if strings.HasPrefix(ev.name, "host.access") {
				t.Fatalf("remote SSE leaked host-only event %q: %s", ev.name, ev.data)
			}
			if ev.name == "message.created" && strings.Contains(ev.data, "marker-check") {
				goto remoteVerified
			}
		case <-deadline:
			t.Fatal("timed out waiting for marker message on remote SSE")
		}
	}
remoteVerified:

	// Authorization checks on /api/host/access-logs.
	for _, tc := range []struct {
		name     string
		method   string
		ip       string
		hostAuth bool
	}{
		{"remote GET with token", http.MethodGet, remoteIP, true},
		{"remote DELETE with token", http.MethodDelete, remoteIP, true},
		{"loopback GET no token", http.MethodGet, hostIP, false},
		{"loopback DELETE no token", http.MethodDelete, hostIP, false},
	} {
		resp := doReq(tc.method, "/api/host/access-logs", tc.ip, "", nil, nil, tc.hostAuth)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s = %d, want 403", tc.name, resp.StatusCode)
		}
	}

	// Host GET verifies exact log count and cumulative stats.
	resp := doReq(http.MethodGet, "/api/host/access-logs", hostIP, "", nil, nil, true)
	var snap AccessLogSnapshot
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("host GET /api/host/access-logs = %d, want 200", resp.StatusCode)
	}
	if len(snap.Logs) != 6 {
		t.Fatalf("access logs count = %d, want 6 (got %+v)", len(snap.Logs), snap.Logs)
	}
	if snap.Stats["doc.txt"].PreviewCount != 2 || snap.Stats["doc.txt"].DownloadCount != 2 {
		t.Fatalf("doc.txt stats = %+v, want preview=2 download=2 (1 direct + 1 multi-zip)", snap.Stats["doc.txt"])
	}
	if snap.Stats["folder"].DownloadCount != 1 {
		t.Fatalf("folder stats = %+v, want download=1", snap.Stats["folder"])
	}
	if snap.Stats["b.txt"].DownloadCount != 2 {
		t.Fatalf("b.txt stats = %+v, want download=2 (1 multi-zip + 1 deduped range)", snap.Stats["b.txt"])
	}

	// Host DELETE clears logs & stats and notifies host SSE.
	resp = doReq(http.MethodDelete, "/api/host/access-logs", hostIP, "", nil, nil, true)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("host DELETE /api/host/access-logs = %d, want 200", resp.StatusCode)
	}
	waitEvent("Host", hostCh, "host.access.cleared", "")

	resp = doReq(http.MethodGet, "/api/host/access-logs", hostIP, "", nil, nil, true)
	snap = AccessLogSnapshot{}
	if err := json.NewDecoder(resp.Body).Decode(&snap); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if len(snap.Logs) != 0 || len(snap.Stats) != 0 {
		t.Fatalf("expected empty logs & stats after clear, got %+v", snap)
	}
}

func TestEmbeddedWebUIAccessLogGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)
	for _, needle := range []string{
		`id="host-access-btn"`,
		`id="host-access-badge"`,
		`id="host-access-modal"`,
		`id="host-access-list"`,
		`id="host-access-clear-btn"`,
	} {
		if !strings.Contains(indexHTML, needle) {
			t.Errorf("embedded index.html missing %q", needle)
		}
	}

	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	if !strings.Contains(string(cssBytes), `.file-access-pills`) {
		t.Errorf("embedded style.css missing .file-access-pills")
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	for _, needle := range []string{
		`/api/host/access-logs`,
		`host.access`,
		`host.access.cleared`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("embedded app.js missing %q", needle)
		}
	}
}

func TestAboutModalAssetsAndExternalOpenAllowlist(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)
	for _, needle := range []string{
		`id="about-btn"`,
		`id="about-modal"`,
		`id="about-version"`,
		`LanBeam · 局域网快传`,
		`Developed by BailiCode`,
		`https://lanbeam.bailicode.com/`,
		`data-i18n="about.websiteLabel"`,
		`data-i18n="about.websiteHint"`,
		`https://github.com/bailicode/lan-beam`,
		`https://x.com/bailicode`,
		`data-i18n="about.xHint"`,
	} {
		if !strings.Contains(indexHTML, needle) {
			t.Errorf("embedded index.html missing %q", needle)
		}
	}
	for _, forbidden := range []string{`百里工具箱`, `百里觅码`} {
		if strings.Contains(indexHTML, forbidden) {
			t.Errorf("embedded index.html must not contain removed brand %q", forbidden)
		}
	}

	dir := t.TempDir()
	var openedURL string
	m := newTestManager(t, dir, nil, HostActions{
		OpenInBrowser: func(u string) error {
			openedURL = u
			return nil
		},
	})
	h := m.Handler()

	// Bootstrap with open=about redirects to /#about.
	req := httptest.NewRequest(http.MethodGet, "/?host_token="+m.HostToken()+"&open=about", nil)
	req.RemoteAddr = "127.0.0.1:56001"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/#about" {
		t.Fatalf("bootstrap open=about = %d loc=%q, want 302 /#about", rec.Code, rec.Header().Get("Location"))
	}

	// Remote caller and unauthenticated loopback get 403.
	for _, tc := range []struct {
		name     string
		ip       string
		hostAuth bool
	}{
		{"remote with token", "192.168.1.50:56002", true},
		{"loopback no token", "127.0.0.1:56003", false},
	} {
		req = httptest.NewRequest(http.MethodPost, "/api/host/open-external", strings.NewReader(`{"url":"https://github.com/bailicode/lan-beam"}`))
		req.RemoteAddr = tc.ip
		if tc.hostAuth {
			req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		}
		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s open-external = %d, want 403", tc.name, rec.Code)
		}
	}

	// Non-allowlisted URL rejected with 400 and OpenInBrowser not called.
	req = httptest.NewRequest(http.MethodPost, "/api/host/open-external", strings.NewReader(`{"url":"https://evil.example.com"}`))
	req.RemoteAddr = "127.0.0.1:56004"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest || openedURL != "" {
		t.Fatalf("non-allowlisted open-external = %d openedURL=%q, want 400 and empty", rec.Code, openedURL)
	}

	// Allowlisted Website, GitHub and X URLs open in system browser.
	const websiteURL = "https://lanbeam.bailicode.com/"
	req = httptest.NewRequest(http.MethodPost, "/api/host/open-external", strings.NewReader(`{"url":"`+websiteURL+`"}`))
	req.RemoteAddr = "127.0.0.1:56007"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || openedURL != websiteURL {
		t.Fatalf("allowlisted Website open-external = %d openedURL=%q, want 200 %q", rec.Code, openedURL, websiteURL)
	}

	const repoURL = "https://github.com/bailicode/lan-beam"
	req = httptest.NewRequest(http.MethodPost, "/api/host/open-external", strings.NewReader(`{"url":"`+repoURL+`"}`))
	req.RemoteAddr = "127.0.0.1:56005"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || openedURL != repoURL {
		t.Fatalf("allowlisted open-external = %d openedURL=%q, want 200 %q", rec.Code, openedURL, repoURL)
	}

	const xURL = "https://x.com/bailicode"
	openedURL = ""
	req = httptest.NewRequest(http.MethodPost, "/api/host/open-external", strings.NewReader(`{"url":"`+xURL+`"}`))
	req.RemoteAddr = "127.0.0.1:56006"
	req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || openedURL != xURL {
		t.Fatalf("allowlisted X open-external = %d openedURL=%q, want 200 %q", rec.Code, openedURL, xURL)
	}
}

func TestEmbeddedWebUIPerformanceGuardrails(t *testing.T) {
	tokensBytes, err := webFS.ReadFile("web/tokens.css")
	if err != nil {
		t.Fatalf("read embedded tokens.css: %v", err)
	}
	tokensCSS := string(tokensBytes)

	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)

	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)
	tokensIdx := strings.Index(indexHTML, `href="tokens.css"`)
	styleIdx := strings.Index(indexHTML, `href="style.css"`)
	if tokensIdx < 0 || styleIdx < 0 || tokensIdx > styleIdx {
		t.Errorf("embedded index.html must link tokens.css before style.css (tokens=%d style=%d)", tokensIdx, styleIdx)
	}

	if strings.Contains(tokensCSS, "backdrop-filter:") || strings.Contains(css, "backdrop-filter:") {
		t.Errorf("embedded CSS must not use backdrop-filter (expensive offscreen compositor layers)")
	}
	if !strings.Contains(css, "content-visibility: auto;") {
		t.Errorf("embedded style.css missing content-visibility: auto optimization")
	}
	for _, needle := range []string{
		"@media (prefers-reduced-motion: reduce)",
		"@media (pointer: coarse)",
		"::view-transition-new(root)",
		".topbar-tools",
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("embedded style.css missing UX guardrail %q", needle)
		}
	}
	for name, content := range map[string]string{"tokens.css": tokensCSS, "style.css": css} {
		if strings.Contains(content, "@import url(") || strings.Contains(content, "fonts.googleapis.com") {
			t.Errorf("embedded %s must not load external font CDNs (pure LAN offline guarantee)", name)
		}
		lower := strings.ToLower(content)
		for _, forbidden := range []string{"#2563eb", "#3b82f6", "#6366f1", "#4f46e5", "#0f172a"} {
			if strings.Contains(lower, forbidden) {
				t.Errorf("embedded %s must not contain forbidden AI-blue/cold-slate hex %q", name, forbidden)
			}
		}
	}
	for _, token := range []string{"#EFF3F1", "#F7FAF8", "#1E2A2B", "#1F5E63", "#182425", "#0E1414", "#171E1E", "#F4EEE4", "#74CBD2", "Public Sans"} {
		if !strings.Contains(tokensCSS, token) {
			t.Errorf("embedded tokens.css missing baili-taste Celadon Mineral token %q", token)
		}
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	for _, needle := range []string{
		`appendMessageCard`,
		`removeMessageCard`,
		`releasePreviewMedia`,
		`lastTransferRenderAt`,
		`lastHostQRUrl`,
		`decoding: 'async'`,
		`startViewTransition`,
		`closePeersPopover`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("embedded app.js missing performance/UX guardrail %q", needle)
		}
	}
}

func TestManagerDefaultBindRedLineAndPublicIPGuard(t *testing.T) {
	dir := t.TempDir()
	m, err := NewManager(Options{
		RootDir: dir,
		Host:    DefaultHost,
		Port:    0,
	}, true, HostActions{
		DiagnoseFirewall: func(_ string, _ int) FirewallReport {
			return FirewallReport{Blocked: false}
		},
	})
	if err != nil {
		t.Fatalf("NewManager(lan): %v", err)
	}
	st, err := m.Start(context.Background())
	if err != nil {
		t.Fatalf("Manager.Start(lan): %v", err)
	}
	defer m.Close()

	if len(st.BoundIPs) == 0 {
		t.Fatal("expected at least one bound IP")
	}
	for _, ipStr := range st.BoundIPs {
		ip := net.ParseIP(ipStr)
		if ip == nil || ip.IsUnspecified() || (!ip.IsLoopback() && !isPrivateLANIP(ip)) {
			t.Fatalf("red-line violated: bound non-LAN/wildcard IP %q", ipStr)
		}
	}

	h := m.Handler()

	// Reject wildcard and public host changes via /api/host/config.
	for _, badHost := range []string{"0.0.0.0", "::", "*", "8.8.8.8", "100.64.1.2"} {
		body := `{"host":"` + badHost + `"}`
		req := httptest.NewRequest(http.MethodPost, "/api/host/config", strings.NewReader(body))
		req.RemoteAddr = "127.0.0.1:57001"
		req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("/api/host/config host=%q returned %d, want 400 (body=%s)", badHost, rec.Code, rec.Body.String())
		}
	}

	// Reject public client source IPs across root, /api/info, and /api/host/status.
	for _, target := range []string{"/", "/api/info", "/api/host/status"} {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		req.RemoteAddr = "8.8.8.8:57002"
		req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("public client GET %s returned %d, want 403", target, rec.Code)
		}
	}

	// RefreshNetwork preserves valid private/loopback bound IPs only.
	refreshed := m.RefreshNetwork()
	if len(refreshed.BoundIPs) == 0 {
		t.Fatal("expected bound IPs after RefreshNetwork")
	}
	for _, ipStr := range refreshed.BoundIPs {
		ip := net.ParseIP(ipStr)
		if ip == nil || ip.IsUnspecified() || (!ip.IsLoopback() && !isPrivateLANIP(ip)) {
			t.Fatalf("red-line violated after RefreshNetwork: bound %q", ipStr)
		}
	}
}

func TestEmbeddedWebUISettingsPinMaskedGuardrail(t *testing.T) {
	htmlBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	html := string(htmlBytes)
	if strings.Contains(html, `id="hs-pin" type="text"`) {
		t.Fatal(`#hs-pin must not use type="text" (PIN must be masked by default)`)
	}
	if !strings.Contains(html, `id="hs-pin" type="password"`) {
		t.Fatal(`#hs-pin must use type="password"`)
	}
	if !strings.Contains(html, `id="hs-pin-toggle-btn"`) {
		t.Fatal(`#hs-pin-toggle-btn missing from embedded index.html`)
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	if !strings.Contains(string(appBytes), `setHostSettingsPinVisible(false)`) {
		t.Fatal(`embedded app.js must reset PIN visibility to masked via setHostSettingsPinVisible(false)`)
	}
}

func TestEmbeddedWebUIMobileTopbarGuardrails(t *testing.T) {
	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)
	for _, needle := range []string{
		`#device-name-label`,
		`text-overflow: ellipsis;`,
		`#peers-btn, #qr-btn, #theme-btn, #about-btn, #logout-btn { flex-shrink: 0; }`,
		`@media (max-width: 780px)`,
		`@media (max-width: 640px)`,
		`@media (max-width: 360px)`,
		`.brand-title { display: none; }`,
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("embedded style.css missing mobile topbar guardrail %q", needle)
		}
	}
}

func TestEmbeddedWebUITheSVGIconsGuardrails(t *testing.T) {
	iconBytes, err := webFS.ReadFile("web/ui-icons.js")
	if err != nil {
		t.Fatalf("read embedded ui-icons.js: %v", err)
	}
	icons := string(iconBytes)
	for _, needle := range []string{
		"@thesvg/ui v5.1.0",
		"https://thesvg.org/ui?v=outline",
		"CC BY 4.0",
		"global.LanBeamIcons = { ICONS, iconEl, hydrateStaticIcons }",
	} {
		if !strings.Contains(icons, needle) {
			t.Errorf("embedded ui-icons.js missing thesvg attribution/helper %q", needle)
		}
	}

	htmlBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	html := string(htmlBytes)
	if strings.Contains(html, "<svg") {
		t.Error("embedded index.html must not hand-write UI SVG icons; use data-thesvg-icon placeholders")
	}
	iconScript := `<script src="ui-icons.js"></script>`
	appScript := `<script src="app.js"></script>`
	if !strings.Contains(html, iconScript) || !strings.Contains(html, appScript) ||
		strings.Index(html, iconScript) > strings.Index(html, appScript) {
		t.Error("embedded index.html must load ui-icons.js before app.js")
	}
	for _, part := range strings.Split(html, `data-thesvg-icon="`)[1:] {
		slug := part[:strings.Index(part, `"`)]
		if !strings.Contains(icons, `"`+slug+`": "<svg`) {
			t.Errorf("index.html references unknown @thesvg/ui icon slug %q", slug)
		}
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	app := string(appBytes)
	if !strings.Contains(app, "window.LanBeamIcons.iconEl(") {
		t.Error("embedded app.js must create icons via window.LanBeamIcons.iconEl")
	}
	for _, forbidden := range []string{"ICON_DEFS", "createElementNS(SVG_NS"} {
		if strings.Contains(app, forbidden) {
			t.Errorf("embedded app.js still contains hand-written icon definition %q", forbidden)
		}
	}
	mapStart := strings.Index(app, "const THESVG_ICON_MAP = {")
	if mapStart < 0 {
		t.Fatal("embedded app.js missing THESVG_ICON_MAP")
	}
	mapEnd := strings.Index(app[mapStart:], "\n  };")
	if mapEnd < 0 {
		t.Fatal("embedded app.js THESVG_ICON_MAP not properly closed")
	}
	for _, line := range strings.Split(app[mapStart:mapStart+mapEnd], "\n") {
		colon := strings.Index(line, ": '")
		if colon < 0 {
			continue
		}
		rest := line[colon+3:]
		quote := strings.Index(rest, "'")
		if quote < 0 {
			continue
		}
		slug := rest[:quote]
		if !strings.Contains(icons, `"`+slug+`": "<svg`) {
			t.Errorf("app.js THESVG_ICON_MAP references unknown @thesvg/ui icon slug %q", slug)
		}
	}
}

func TestManagerPausedHTMLLocalizationAndNoHostSecretLeaks(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir, func(o *Options) {
		o.Language = i18n.LangZH
	}, HostActions{})
	m.SetPaused(true)
	h := m.Handler()

	cases := []struct {
		name           string
		target         string
		acceptLanguage string
		wantHTMLLang   string
		wantTitle      string
		wantBadge      string
		wantButton     string
	}{
		{
			name:           "Accept-Language Japanese",
			target:         "/",
			acceptLanguage: "ja-JP,ja;q=0.9,en;q=0.5",
			wantHTMLLang:   `<html lang="ja">`,
			wantTitle:      "<title>LanBeam · LAN 高速共有 - 共有を一時停止中</title>",
			wantBadge:      `<span id="badge-text">共有を一時停止中</span>`,
			wantButton:     `>今すぐ再確認</button>`,
		},
		{
			name:           "Accept-Language English",
			target:         "/",
			acceptLanguage: "en-US,en;q=0.9",
			wantHTMLLang:   `<html lang="en">`,
			wantTitle:      "<title>LanBeam · LAN Fast Share - Sharing Paused</title>",
			wantBadge:      `<span id="badge-text">Sharing Paused</span>`,
			wantButton:     `>Check Now</button>`,
		},
		{
			name:           "Query param ?lang=ja overrides Accept-Language",
			target:         "/?lang=ja",
			acceptLanguage: "en-US,en;q=0.9",
			wantHTMLLang:   `<html lang="ja">`,
			wantTitle:      "<title>LanBeam · LAN 高速共有 - 共有を一時停止中</title>",
			wantBadge:      `<span id="badge-text">共有を一時停止中</span>`,
			wantButton:     `>今すぐ再確認</button>`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, tc.target, nil)
			req.RemoteAddr = "192.168.1.44:54001"
			req.Header.Set("Accept", "text/html,application/xhtml+xml,*/*")
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("GET %s status = %d, want 503", tc.target, rec.Code)
			}
			body := rec.Body.String()
			for _, needle := range []string{
				tc.wantHTMLLang,
				tc.wantTitle,
				tc.wantBadge,
				tc.wantButton,
				`:root:lang(ja)`,
				`"Hiragino Kaku Gothic ProN"`,
				`"Yu Gothic UI"`,
				`"Meiryo"`,
				`localStorage.getItem(STORAGE_KEY)`,
				`'lanbeam_lang'`,
				`navigator.language`,
				`data-lang="zh-CN"`,
				`data-lang="ja"`,
				`data-lang="en"`,
			} {
				if !strings.Contains(body, needle) {
					t.Errorf("paused HTML missing %q", needle)
				}
			}
		})
	}

	// Paused /api/info localizes message via Accept-Language and still leaks no host secrets.
	infoReq := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	infoReq.RemoteAddr = "192.168.1.44:54002"
	infoReq.Header.Set("Accept-Language", "ja-JP,ja;q=0.9")
	infoRec := httptest.NewRecorder()
	h.ServeHTTP(infoRec, infoReq)
	if infoRec.Code != http.StatusOK {
		t.Fatalf("paused /api/info status = %d, want 200", infoRec.Code)
	}
	var info map[string]any
	if err := json.Unmarshal(infoRec.Body.Bytes(), &info); err != nil {
		t.Fatalf("decode paused /api/info: %v", err)
	}
	if info["paused"] != true {
		t.Fatalf("paused /api/info paused = %v, want true", info["paused"])
	}
	if info["message"] != i18n.T(i18n.LangJA, "server.msg.host_paused") {
		t.Fatalf("paused /api/info message = %v, want %q", info["message"], i18n.T(i18n.LangJA, "server.msg.host_paused"))
	}
	for _, forbidden := range []string{"hostMode", "rootDir", "urls", "firewall"} {
		if _, leaked := info[forbidden]; leaked {
			t.Fatalf("paused /api/info leaked %q", forbidden)
		}
	}

	// Paused non-HTML API endpoint returns localized 503 HOST_PAUSED JSON.
	apiReq := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	apiReq.RemoteAddr = "192.168.1.44:54003"
	apiReq.Header.Set("Accept-Language", "en-US")
	apiRec := httptest.NewRecorder()
	h.ServeHTTP(apiRec, apiReq)
	if apiRec.Code != http.StatusServiceUnavailable {
		t.Fatalf("paused /api/files = %d, want 503", apiRec.Code)
	}
	var apiErr map[string]any
	if err := json.Unmarshal(apiRec.Body.Bytes(), &apiErr); err != nil {
		t.Fatalf("decode paused /api/files error: %v", err)
	}
	if apiErr["code"] != "HOST_PAUSED" || apiErr["error"] != i18n.T(i18n.LangEN, "server.msg.host_paused") {
		t.Fatalf("unexpected paused /api/files payload: %+v", apiErr)
	}
}

func TestLocalizedBreadcrumbsZipLogAndJapaneseCancel(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("beta"), 0o644); err != nil {
		t.Fatal(err)
	}

	m := newTestManager(t, dir, func(o *Options) {
		o.Language = i18n.LangJA
	}, HostActions{
		PickFolder: func(_ string) (string, error) {
			return "", errors.New("ユーザーがキャンセルしました")
		},
	})
	h := m.Handler()

	// Root breadcrumb localizes by Accept-Language (falling back to server language).
	for _, tc := range []struct {
		accept string
		want   string
	}{
		{"", "ルート"},
		{"en-US,en;q=0.9", "Root"},
		{"zh-CN,zh;q=0.9", "根目录"},
		{"ja-JP,ja;q=0.9", "ルート"},
	} {
		req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
		req.RemoteAddr = "192.168.1.44:54010"
		if tc.accept != "" {
			req.Header.Set("Accept-Language", tc.accept)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /api/files (%q) = %d, want 200", tc.accept, rec.Code)
		}
		var body struct {
			Breadcrumbs []breadcrumb `json:"breadcrumbs"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if len(body.Breadcrumbs) == 0 || body.Breadcrumbs[0].Name != tc.want {
			t.Errorf("Accept-Language %q root breadcrumb = %+v, want %q", tc.accept, body.Breadcrumbs, tc.want)
		}
	}

	// Multi-item zip access log display name uses host language.
	zipReq := httptest.NewRequest(http.MethodPost, "/api/zip", strings.NewReader(`{"paths":["a.txt","b.txt"]}`))
	zipReq.RemoteAddr = "192.168.1.44:54011"
	zipRec := httptest.NewRecorder()
	h.ServeHTTP(zipRec, zipReq)
	if zipRec.Code != http.StatusOK {
		t.Fatalf("POST /api/zip = %d, want 200", zipRec.Code)
	}
	logs := m.AccessLogs().Logs
	if len(logs) == 0 || logs[0].Name != "a.txt 他 1 件 (.zip)" {
		t.Fatalf("unexpected JA multi-item zip access log: %+v", logs)
	}

	// Japanese cancel error on /api/host/pick-folder is treated as canceled=true (HTTP 200).
	pickReq := httptest.NewRequest(http.MethodPost, "/api/host/pick-folder", strings.NewReader(`{"apply":false}`))
	pickReq.RemoteAddr = "127.0.0.1:54012"
	pickReq.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	pickRec := httptest.NewRecorder()
	h.ServeHTTP(pickRec, pickReq)
	if pickRec.Code != http.StatusOK || !strings.Contains(pickRec.Body.String(), `"canceled":true`) {
		t.Fatalf("JA cancel on /api/host/pick-folder = %d %s, want 200 canceled=true", pickRec.Code, pickRec.Body.String())
	}

	// SetStatusChangedHook fires on live SetLanguage alongside localized host errors and zip logs.
	var hookedStatus HostStatus
	m.SetStatusChangedHook(func(st HostStatus) {
		hookedStatus = st
	})
	defer m.SetStatusChangedHook(nil)
	if _, err := m.SetLanguage(i18n.LangEN); err != nil {
		t.Fatalf("SetLanguage(en): %v", err)
	}
	if hookedStatus.Language != i18n.LangEN || hookedStatus.Title != i18n.DefaultTitleEN {
		t.Fatalf("SetStatusChangedHook got %+v, want lang=%q title=%q", hookedStatus, i18n.LangEN, i18n.DefaultTitleEN)
	}
	if _, err := m.SetTrayIdleAutoPause(true, 9999); err == nil || !strings.Contains(err.Error(), "minutes") {
		t.Fatalf("expected English idle minutes error after SetLanguage(en), got %v", err)
	}
}

// TestEmbeddedWebUIContextMenuGuardrails locks the right-click menu prohibition
// into the embedded workbench assets so regressions are caught by go test.
func TestEmbeddedWebUIContextMenuGuardrails(t *testing.T) {
	htmlBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	html := string(htmlBytes)
	if !strings.Contains(html, `<body oncontextmenu="return false">`) {
		t.Error("embedded index.html must disable body contextmenu via oncontextmenu")
	}
	if !strings.Contains(html, `document.addEventListener('contextmenu', function (e) { e.preventDefault(); });`) {
		t.Error("embedded index.html must prevent default contextmenu events on document")
	}
}

func TestEmbeddedWebUIMessageScrollAndTransferAutoHideGuardrails(t *testing.T) {
	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)
	msgCardStart := strings.Index(css, ".msg-card {")
	if msgCardStart < 0 {
		t.Fatal("embedded style.css missing .msg-card rule")
	}
	msgCardEnd := strings.Index(css[msgCardStart:], "\n}")
	if msgCardEnd < 0 {
		t.Fatal("embedded style.css .msg-card rule is not closed")
	}
	msgCardRule := css[msgCardStart : msgCardStart+msgCardEnd]
	if strings.Contains(msgCardRule, "content-visibility:") || strings.Contains(msgCardRule, "contain-intrinsic-size:") {
		t.Error("message cards must use real heights: content-visibility/contain-intrinsic-size make scrollHeight estimated and break auto-scroll once a scrollbar appears")
	}
	if !strings.Contains(msgCardRule, "flex-shrink: 0;") {
		t.Error(".msg-card in flex-column .messages-list must set flex-shrink: 0")
	}
	if !strings.Contains(css, "content-visibility: auto;") {
		t.Error("embedded style.css must keep content-visibility optimization on non-message list rows")
	}

	jsBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	js := string(jsBytes)
	if !strings.Contains(js, "const TRANSFER_PANEL_AUTO_HIDE_MS = 1000;") {
		t.Error("embedded app.js must auto-hide the bottom-right transfer panel after 1 second")
	}
	if !strings.Contains(js, "transferHideTimer: null,") {
		t.Error("embedded app.js state must track transferHideTimer")
	}
	renderStart := strings.Index(js, "function renderTransfers() {")
	renderEnd := strings.Index(js[renderStart:], "\n  function pauseTransfer(")
	if renderStart < 0 || renderEnd < 0 {
		t.Fatal("embedded app.js missing renderTransfers function")
	}
	renderFn := js[renderStart : renderStart+renderEnd]
	for _, needle := range []string{
		"if (state.transferHideTimer) {",
		"clearTimeout(state.transferHideTimer);",
		"item.fileRef = null;",
		"const hasOngoing = state.transfers.some((item) => item.status === 'uploading' || item.status === 'paused');",
		"if (!hasOngoing) {",
		"state.transferHideTimer = setTimeout(",
		"TRANSFER_PANEL_AUTO_HIDE_MS",
		"state.transfers = [];",
		"renderTransfers();",
	} {
		if !strings.Contains(renderFn, needle) {
			t.Errorf("renderTransfers missing auto-hide/resource-release guard %q", needle)
		}
	}

	scrollStart := strings.Index(js, "function scrollMessagesToBottom() {")
	scrollEnd := strings.Index(js[scrollStart:], "\n\n  function appendMessageCard(")
	if scrollStart < 0 || scrollEnd < 0 {
		t.Fatal("embedded app.js missing scrollMessagesToBottom helper")
	}
	scrollFn := js[scrollStart : scrollStart+scrollEnd]
	if strings.Count(js, "list.scrollTop = list.scrollHeight;") != strings.Count(scrollFn, "list.scrollTop = list.scrollHeight;") {
		t.Error("all message scroll-to-bottom assignments must go through scrollMessagesToBottom")
	}
	for _, caller := range []string{"appendMessageCard", "renderMessages"} {
		fnStart := strings.Index(js, "function "+caller+"(")
		if fnStart < 0 {
			t.Fatalf("embedded app.js missing %s", caller)
		}
		fnEnd := strings.Index(js[fnStart:], "\n  }\n")
		if fnEnd < 0 {
			t.Fatalf("embedded app.js %s is not closed", caller)
		}
		if !strings.Contains(js[fnStart:fnStart+fnEnd], "scrollMessagesToBottom(") {
			t.Errorf("%s must use scrollMessagesToBottom helper", caller)
		}
	}
	for _, caller := range []string{"appendMessageCard", "renderMessages"} {
		fnStart := strings.Index(js, "function "+caller+"(")
		fnEnd := strings.Index(js[fnStart:], "\n  }\n")
		fn := js[fnStart : fnStart+fnEnd]
		if !strings.Contains(fn, "const nearBottom = list.scrollHeight - list.scrollTop - list.clientHeight < 120;") {
			t.Errorf("%s must compute nearBottom before inserting the new card", caller)
		}
		if !strings.Contains(fn, "scrollIfNearBottom && (nearBottom || state.messages.length <= 1 || state.streamStickBottom)") {
			t.Errorf("%s must scroll to bottom when previously near bottom or sticky", caller)
		}
	}
	if !strings.Contains(js, "setTimeout(() => stickMessagesToBottom(), 30)") {
		t.Error("own message send must stick to bottom and show the latest message")
	}
}

func TestEmbeddedWebUIOwnAttachmentScrollGuardrails(t *testing.T) {
	jsBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	js := string(jsBytes)

	extractFn := func(name string) string {
		t.Helper()
		start := strings.Index(js, "function "+name+"(")
		if start < 0 {
			t.Fatalf("embedded app.js missing function %s", name)
		}
		end := strings.Index(js[start:], "\n  }\n")
		if end < 0 {
			t.Fatalf("embedded app.js function %s is not closed", name)
		}
		return js[start : start+end]
	}
	for _, needle := range []string{
		"streamStickBottom: true,",
		`messagesList.addEventListener('scroll'`,
		"state.streamStickBottom = messagesList.scrollHeight - messagesList.scrollTop - messagesList.clientHeight < 120;",
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("embedded app.js missing sticky-bottom state guard %q", needle)
		}
	}
	scrollFn := extractFn("scrollMessagesToBottom")
	if !strings.Contains(scrollFn, "state.streamStickBottom = true;") {
		t.Error("scrollMessagesToBottom must enable sticky-bottom before assigning scrollTop")
	}
	stickFn := extractFn("stickMessagesToBottom")
	if !strings.Contains(stickFn, "state.streamStickBottom = true;") || !strings.Contains(stickFn, "scrollMessagesToBottom();") {
		t.Error("stickMessagesToBottom must force sticky-bottom and scroll")
	}
	watchFn := extractFn("watchCardMediaLayout")
	for _, needle := range []string{"querySelectorAll('img, video')", "addEventListener('load'", "addEventListener('error'", "state.streamStickBottom", "scrollMessagesToBottom()"} {
		if !strings.Contains(watchFn, needle) {
			t.Errorf("watchCardMediaLayout missing media layout guard %q", needle)
		}
	}
	for _, caller := range []string{"appendMessageCard", "renderMessages"} {
		fn := extractFn(caller)
		if !strings.Contains(fn, "watchCardMediaLayout(") {
			t.Errorf("%s must watch lazy media layout changes", caller)
		}
		if !strings.Contains(fn, "state.streamStickBottom") {
			t.Errorf("%s must honor sticky-bottom state", caller)
		}
	}
	for _, uploader := range []string{"uploadSingleFiles", "uploadResumableFile", "uploadFolderTree"} {
		start := strings.Index(js, "async function "+uploader+"(")
		fnEnd := strings.Index(js[start:], "\n  }\n")
		if start < 0 || fnEnd < 0 {
			t.Fatalf("embedded app.js missing async uploader %s", uploader)
		}
		fn := js[start : start+fnEnd]
		if !strings.Contains(fn, "stickMessagesToBottom()") {
			t.Errorf("%s must scroll to the latest message when uploading to stream", uploader)
		}
	}
	if !strings.Contains(extractFn("sendTextMessage"), "stickMessagesToBottom()") {
		t.Error("sendTextMessage must use stickMessagesToBottom to reveal the sent message")
	}
}

func TestShowSenderIPAdminToggleAndMessageOwnership(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir, nil, HostActions{})
	ts := newFakeRemoteTestServer(t, m.Handler())

	remoteIP := "192.168.1.66:51423"
	hostToken := m.HostToken()
	doReq := func(method, path, remoteAddr, clientID, body string, host bool) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Test-Remote-IP", remoteAddr)
		if clientID != "" {
			req.Header.Set("X-LanBeam-Client-Id", clientID)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if host {
			req.Header.Set("X-LanBeam-Host-Token", hostToken)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// SSE connected event exposes both clientId and the caller's own IP.
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/api/events?name=Phone", nil)
	sseReq.Header.Set("X-Test-Remote-IP", remoteIP)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp.Body.Close()
	type sseEvent struct {
		name string
		data string
	}
	events := make(chan sseEvent, 8)
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		var name string
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				name = strings.TrimPrefix(line, "event: ")
			} else if strings.HasPrefix(line, "data: ") {
				events <- sseEvent{name: name, data: strings.TrimPrefix(line, "data: ")}
			}
		}
	}()
	var connected map[string]any
	deadline := time.After(4 * time.Second)
	for connected == nil {
		select {
		case ev := <-events:
			if ev.name == "connected" {
				if err := json.Unmarshal([]byte(ev.data), &connected); err != nil {
					t.Fatalf("decode connected event: %v", err)
				}
			}
		case <-deadline:
			t.Fatal("timed out waiting for connected SSE event")
		}
	}
	clientID, _ := connected["clientId"].(string)
	if clientID == "" || connected["ip"] != "192.168.1.66" {
		t.Fatalf("connected payload = %+v, want clientId and ip 192.168.1.66", connected)
	}

	// A message from the active SSE client carries its verified clientId.
	resp := doReq(http.MethodPost, "/api/messages", remoteIP, clientID, `{"text":"hello from phone","sender":"Phone"}`, false)
	var created Message
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode created message: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || created.ClientID != clientID || created.SenderIP != "192.168.1.66" {
		t.Fatalf("created message = %d %+v, want clientId=%q senderIP=192.168.1.66", resp.StatusCode, created, clientID)
	}

	// A spoofed clientId from the same IP is rejected and falls back to IP/name matching.
	resp = doReq(http.MethodPost, "/api/messages", remoteIP, "fakepeerid", `{"text":"spoofed","sender":"Phone"}`, false)
	var spoofed Message
	if err := json.NewDecoder(resp.Body).Decode(&spoofed); err != nil {
		t.Fatalf("decode spoofed message: %v", err)
	}
	resp.Body.Close()
	if spoofed.ClientID != "" {
		t.Fatalf("spoofed clientId accepted: %+v", spoofed)
	}

	// Default display toggle is off for both host and remote clients.
	for _, tc := range []struct {
		name string
		addr string
		host bool
	}{
		{"remote", remoteIP, false},
		{"host", "127.0.0.1:51424", true},
	} {
		resp = doReq(http.MethodGet, "/api/info", tc.addr, "", "", tc.host)
		var info map[string]any
		if err := json.NewDecoder(resp.Body).Decode(&info); err != nil {
			t.Fatalf("decode /api/info (%s): %v", tc.name, err)
		}
		resp.Body.Close()
		if info["showSenderIP"] != false {
			t.Fatalf("%s /api/info showSenderIP = %v, want false", tc.name, info["showSenderIP"])
		}
	}

	// Host enables IP display; both /api/info and /api/host/status reflect it.
	resp = doReq(http.MethodPost, "/api/host/config", "127.0.0.1:51424", "", `{"showSenderIP":true}`, true)
	var cfgRes struct {
		Status HostStatus `json:"status"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&cfgRes); err != nil {
		t.Fatalf("decode /api/host/config: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !cfgRes.Status.ShowSenderIP {
		t.Fatalf("host config = %d %+v, want showSenderIP=true", resp.StatusCode, cfgRes.Status)
	}

	resp = doReq(http.MethodGet, "/api/info", remoteIP, "", "", false)
	var remoteInfo map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&remoteInfo); err != nil {
		t.Fatalf("decode remote /api/info: %v", err)
	}
	resp.Body.Close()
	if remoteInfo["showSenderIP"] != true {
		t.Fatalf("remote /api/info showSenderIP = %v, want true", remoteInfo["showSenderIP"])
	}

	resp = doReq(http.MethodGet, "/api/host/status", "127.0.0.1:51424", "", "", true)
	var status HostStatus
	if err := json.NewDecoder(resp.Body).Decode(&status); err != nil {
		t.Fatalf("decode /api/host/status: %v", err)
	}
	resp.Body.Close()
	if !status.ShowSenderIP {
		t.Fatal("host status showSenderIP = false, want true")
	}

	// Host disables IP display again.
	resp = doReq(http.MethodPost, "/api/host/config", "127.0.0.1:51424", "", `{"showSenderIP":false}`, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || m.Status().ShowSenderIP {
		t.Fatalf("disable showSenderIP failed: status=%d current=%v", resp.StatusCode, m.Status().ShowSenderIP)
	}
}

func TestEmbeddedWebUIChatBubbleAndIPDisplayGuardrails(t *testing.T) {
	htmlBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(htmlBytes)
	if !strings.Contains(html, `id="hs-show-ip"`) || !strings.Contains(html, `data-i18n="settings.showSenderIP"`) {
		t.Error("host settings must expose the admin-controlled sender IP toggle")
	}

	jsBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsBytes)
	for _, needle := range []string{
		`function isOwnMessage(msg)`,
		`X-LanBeam-Client-Id`,
		`state.showSenderIP && msg.senderIP`,
		`className: 'msg-ip'`,
		`msg-card ${own ? 'own' : 'other'}`,
		`nextShowIP !== state.showSenderIP`,
		`function showCopyFeedback(btn)`,
		`createIcon('copy', 14)`,
		`className: 'icon-btn msg-action-btn`,
	} {
		if !strings.Contains(js, needle) {
			t.Errorf("embedded app.js missing chat bubble/IP guard %q", needle)
		}
	}

	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatal(err)
	}
	css := string(cssBytes)
	for _, needle := range []string{
		`.msg-card.own { flex-direction: row-reverse; }`,
		`.msg-bubble {`,
		`.msg-card.own .msg-bubble {`,
		`.msg-ip {`,
		`.msg-bubble-main {`,
		`.msg-action-btn {`,
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("embedded style.css missing two-sided bubble style %q", needle)
		}
	}
}

func TestEmbeddedUIMobileSendButtonAndOwnHistoryGuardrails(t *testing.T) {
	assets := map[string]string{}
	for _, name := range []string{"web/tokens.css", "web/style.css", "web/app.js"} {
		b, err := webFS.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		assets[name] = string(b)
	}
	tokens, css, js := assets["web/tokens.css"], assets["web/style.css"], assets["web/app.js"]

	// 1. UC / legacy Blink compatibility: never rely on color-mix() for core chat & button colors.
	for name, content := range assets {
		if name == "web/app.js" {
			continue
		}
		if strings.Contains(content, "color-mix(") {
			t.Errorf("embedded %s must use literal hex/rgba tokens (color-mix breaks UC/legacy mobile browsers)", name)
		}
	}
	for _, token := range []string{"--chat-me:", "--chat-me-line:", "--line:", "--line-strong:", "--surface-alt:", "--accent-hover:"} {
		if n := strings.Count(tokens, token); n < 3 {
			t.Errorf("tokens.css must define %s for light, prefers-dark and explicit dark themes (got %d)", token, n)
		}
	}

	// 2. Mobile composer: send button stays on the first row, visible even with IME / forced colors.
	footerStart := strings.Index(css, ".composer-footer {")
	footerEnd := strings.Index(css[footerStart:], "}")
	if footerStart < 0 || footerEnd < 0 || !strings.Contains(css[footerStart:footerStart+footerEnd], "flex-wrap: nowrap") {
		t.Error(".composer-footer must use flex-wrap: nowrap so the send button never wraps below the IME")
	}
	for _, needle := range []string{
		".composer-toolbar {",
		"overflow-x: auto;",
		"#btn-send.btn-primary,",
		"@media (forced-colors: active)",
		"forced-color-adjust: none;",
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("embedded style.css missing mobile send button guard %q", needle)
		}
	}

	// 3. Own history after reload: clientId is per-connection and must fall through to IP/name.
	if strings.Contains(js, "if (msg.clientId && state.clientId) return msg.clientId === state.clientId;") {
		t.Error("isOwnMessage must not short-circuit on clientId mismatch after page reload")
	}
	start := strings.Index(js, "function isOwnMessage(msg) {")
	end := strings.Index(js, "\n  function createAvatarNode(")
	if start < 0 || end <= start {
		t.Fatal("embedded app.js isOwnMessage function not found")
	}
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping Node-backed own-message behavior check")
	}
	harness := `const assert = require('assert');
const state = { clientId: 'new-session-id', selfIP: '192.168.31.213', deviceName: 'Android · Chrome' };
` + js[start:end] + `
assert.strictEqual(isOwnMessage({ clientId: 'old-session-id', senderIP: '192.168.31.213', sender: 'Android · Chrome' }), true, 'own history after reload must stay on own side');
assert.strictEqual(isOwnMessage({ clientId: 'new-session-id', senderIP: '10.0.0.9', sender: 'Other Device' }), true, 'own live message by clientId');
assert.strictEqual(isOwnMessage({ clientId: 'other-client', senderIP: '10.0.0.9', sender: 'Other Device' }), false, 'remote message must stay on other side');
assert.strictEqual(isOwnMessage({ senderIP: '192.168.31.213', sender: 'Android · Chrome' }), true, 'own history without clientId');
`
	cmd := exec.Command(nodePath, "-e", harness)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Node-backed isOwnMessage behavior check failed: %v\n%s", err, out)
	}
}

func TestMessageDeleteOwnershipAndEmbeddedUIGuardrails(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir, nil, HostActions{})
	ts := newFakeRemoteTestServer(t, m.Handler())

	phoneIP := "192.168.1.66:51423"
	otherIP := "192.168.1.77:51424"
	doReq := func(method, path, remoteAddr, body string, host bool) *http.Response {
		t.Helper()
		req, err := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Test-Remote-IP", remoteAddr)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if host {
			req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	post := func(remoteAddr, text, sender string) Message {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"text": text, "sender": sender})
		resp := doReq(http.MethodPost, "/api/messages", remoteAddr, string(body), false)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("POST /api/messages from %s = %d, want 201", remoteAddr, resp.StatusCode)
		}
		var msg Message
		if err := json.NewDecoder(resp.Body).Decode(&msg); err != nil {
			t.Fatal(err)
		}
		return msg
	}

	listMessages := func() []Message {
		t.Helper()
		resp := doReq(http.MethodGet, "/api/messages", phoneIP, "", false)
		defer resp.Body.Close()
		var payload struct {
			Messages []Message `json:"messages"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
			t.Fatal(err)
		}
		return payload.Messages
	}
	phoneMsg := post(phoneIP, "phone owns this", "Phone")
	otherMsg := post(otherIP, "desktop owns this", "Desktop")

	// Non-owner (other device or host) must not be able to delete someone else's card.
	for _, tc := range []struct {
		name string
		addr string
		host bool
	}{
		{"other remote", otherIP, false},
		{"host", "127.0.0.1:54000", true},
	} {
		resp := doReq(http.MethodDelete, "/api/messages/"+phoneMsg.ID, tc.addr, "", tc.host)
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s delete phone message = %d body=%s, want 403", tc.name, resp.StatusCode, body)
		}
	}
	if got := listMessages(); len(got) != 2 {
		t.Fatalf("forbidden deletes mutated store: %+v", got)
	}

	// Missing ID remains 404.
	resp := doReq(http.MethodDelete, "/api/messages/does-not-exist", phoneIP, "", false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("DELETE missing message = %d, want 404", resp.StatusCode)
	}

	// Owner deletes own card -> 200 and SSE delete broadcast to other devices.
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer sseCancel()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/api/events?name=Desktop", nil)
	sseReq.Header.Set("X-Test-Remote-IP", otherIP)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp.Body.Close()
	events := make(chan string, 8)
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		name := ""
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				name = strings.TrimPrefix(line, "event: ")
			} else if name == "message.deleted" && strings.HasPrefix(line, "data: ") {
				events <- strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	resp = doReq(http.MethodDelete, "/api/messages/"+phoneMsg.ID, phoneIP, "", false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner DELETE own message = %d, want 200", resp.StatusCode)
	}
	select {
	case data := <-events:
		if !strings.Contains(data, phoneMsg.ID) {
			t.Fatalf("message.deleted payload = %s, want id %s", data, phoneMsg.ID)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for message.deleted SSE broadcast")
	}
	got := listMessages()
	if len(got) != 1 || got[0].ID != otherMsg.ID {
		t.Fatalf("store after owner delete = %+v, want only other message", got)
	}

	// Embedded UI: copy stays available for everyone; delete only for own messages.
	jsBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatal(err)
	}
	js := string(jsBytes)
	start := strings.Index(js, "function createMessageCard(msg, ro) {")
	end := strings.Index(js, "\n  function renderMessages(")
	if start < 0 || end <= start {
		t.Fatal("embedded app.js createMessageCard not found")
	}
	card := js[start:end]
	if !strings.Contains(card, "if (!ro && own) {") {
		t.Error("createMessageCard must gate the delete button on own message ownership")
	}
	copyIdx := strings.Index(card, "const copyBtn = el(")
	deleteIdx := strings.Index(card, "msg-action-danger")
	if copyIdx < 0 || deleteIdx <= copyIdx {
		t.Fatal("createMessageCard must render copy before any delete button")
	}
	if strings.Index(card, "if (!ro && own) {") < copyIdx {
		t.Error("copy button must stay outside the ownership gate so other devices' messages remain copyable")
	}
}
