package share

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestManagerTrayIdleDefaultsValidationAndAuth(t *testing.T) {
	dir := t.TempDir()
	var savedOpts Options
	savedCount := 0
	m := newTestManager(t, dir, nil, HostActions{
		OnConfigChanged: func(opts Options) {
			savedOpts = opts
			savedCount++
		},
	})
	ts := newFakeRemoteTestServer(t, m.Handler())

	st := m.Status()
	if !st.TrayIdleAutoPause || st.TrayIdleMinutes != DefaultTrayIdlePauseMinutes {
		t.Fatalf("unexpected defaults: enabled=%v minutes=%d, want true/%d", st.TrayIdleAutoPause, st.TrayIdleMinutes, DefaultTrayIdlePauseMinutes)
	}

	// Open an SSE connection to confirm /api/host/tray-idle does not disconnect clients.
	sseCtx, sseCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer sseCancel()
	sseReq, err := http.NewRequestWithContext(sseCtx, http.MethodGet, ts.URL+"/api/events?name=Phone", nil)
	if err != nil {
		t.Fatal(err)
	}
	sseReq.Header.Set("X-Test-Remote-IP", "192.168.1.33:50001")
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp.Body.Close()
	sseClosed := make(chan struct{})
	sseEvents := make(chan string, 16)
	go func() {
		defer close(sseClosed)
		sc := bufio.NewScanner(sseResp.Body)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "data: ") {
				sseEvents <- strings.TrimPrefix(line, "data: ")
			}
		}
	}()
	select {
	case <-sseEvents:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for SSE connected event")
	}

	doPost := func(path, remoteIP, body string, hostAuth bool) *http.Response {
		t.Helper()
		req, err := http.NewRequest(http.MethodPost, ts.URL+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Test-Remote-IP", remoteIP)
		if hostAuth {
			req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// Remote and unauthenticated loopback callers get 403.
	for _, tc := range []struct {
		name     string
		ip       string
		hostAuth bool
	}{
		{"remote with token", "192.168.1.33:50002", true},
		{"loopback no token", "127.0.0.1:50003", false},
	} {
		resp := doPost("/api/host/tray-idle", tc.ip, `{"enabled":false}`, tc.hostAuth)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Errorf("%s /api/host/tray-idle = %d, want 403", tc.name, resp.StatusCode)
		}
	}

	// Invalid minutes rejected with 400 on both /api/host/tray-idle and /api/host/config.
	for _, bad := range []string{`{"minutes":0}`, `{"minutes":-1}`, `{"minutes":1441}`} {
		resp := doPost("/api/host/tray-idle", "127.0.0.1:50004", bad, true)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("/api/host/tray-idle %s = %d, want 400", bad, resp.StatusCode)
		}
	}
	for _, bad := range []string{`{"trayIdleMinutes":0}`, `{"trayIdleMinutes":1441}`} {
		resp := doPost("/api/host/config", "127.0.0.1:50005", bad, true)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Errorf("/api/host/config %s = %d, want 400", bad, resp.StatusCode)
		}
	}

	// Authorized disable & enable with custom minutes update status, invoke OnConfigChanged, and keep SSE alive.
	resp := doPost("/api/host/tray-idle", "127.0.0.1:50006", `{"enabled":false}`, true)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("disable /api/host/tray-idle = %d, want 200", resp.StatusCode)
	}
	if m.Status().TrayIdleAutoPause || !savedOpts.TrayIdleAutoPauseDisabled {
		t.Fatalf("expected disabled after tray-idle call, status=%+v saved=%+v", m.Status(), savedOpts)
	}

	resp = doPost("/api/host/tray-idle", "127.0.0.1:50007", `{"enabled":true,"minutes":25}`, true)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("enable /api/host/tray-idle = %d, want 200", resp.StatusCode)
	}
	if st = m.Status(); !st.TrayIdleAutoPause || st.TrayIdleMinutes != 25 {
		t.Fatalf("expected enabled/25 after tray-idle call, got %+v", st)
	}
	if savedOpts.TrayIdleAutoPauseDisabled || savedOpts.TrayIdleMinutes != 25 || savedCount < 2 {
		t.Fatalf("unexpected OnConfigChanged state: count=%d opts=%+v", savedCount, savedOpts)
	}
	select {
	case <-sseClosed:
		t.Fatal("SSE connection closed unexpectedly after /api/host/tray-idle update")
	default:
	}

	// /api/host/config accepts trayIdleAutoPause and trayIdleMinutes.
	resp = doPost("/api/host/config", "127.0.0.1:50008", `{"trayIdleAutoPause":false,"trayIdleMinutes":15}`, true)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("/api/host/config update = %d, want 200", resp.StatusCode)
	}
	if st = m.Status(); st.TrayIdleAutoPause || st.TrayIdleMinutes != 15 {
		t.Fatalf("expected disabled/15 after /api/host/config, got %+v", st)
	}
	if !savedOpts.TrayIdleAutoPauseDisabled || savedOpts.TrayIdleMinutes != 15 {
		t.Fatalf("OnConfigChanged missing tray idle config: %+v", savedOpts)
	}
}

func TestManagerTrayIdleAutoPauseBehaviorAndProtections(t *testing.T) {
	dir := t.TempDir()
	autoPausedCh := make(chan int, 16)
	m := newTestManager(t, dir, func(o *Options) {
		o.TrayIdleMinutes = 3
	}, HostActions{
		OnAutoPaused: func(mins int) {
			autoPausedCh <- mins
		},
	})
	m.mu.Lock()
	m.idleUnit = 35 * time.Millisecond
	m.mu.Unlock()

	ts := newFakeRemoteTestServer(t, m.Handler())

	const remoteIP = "192.168.1.77:51000"
	const hostIP = "127.0.0.1:51000"

	openRemoteSSE := func() (chan string, chan struct{}, context.CancelFunc) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+"/api/events?name=Phone", nil)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		req.Header.Set("X-Test-Remote-IP", remoteIP)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			cancel()
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			_ = resp.Body.Close()
			cancel()
			t.Fatalf("SSE connect = %d, want 200", resp.StatusCode)
		}
		events := make(chan string, 32)
		closed := make(chan struct{})
		t.Cleanup(func() {
			cancel()
			_ = resp.Body.Close()
		})
		go func() {
			defer close(closed)
			defer resp.Body.Close()
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
				line := sc.Text()
				if strings.HasPrefix(line, "data: ") {
					events <- strings.TrimPrefix(line, "data: ")
				}
			}
		}()
		select {
		case <-events:
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for connected SSE event")
		}
		return events, closed, cancel
	}

	waitAutoPaused := func(wantMins int) {
		t.Helper()
		select {
		case got := <-autoPausedCh:
			if got != wantMins {
				t.Fatalf("OnAutoPaused minutes = %d, want %d", got, wantMins)
			}
		case <-time.After(4 * time.Second):
			t.Fatalf("timed out waiting for OnAutoPaused(%d)", wantMins)
		}
	}

	drainAutoPaused := func() {
		for {
			select {
			case <-autoPausedCh:
			default:
				return
			}
		}
	}

	doRemoteGet := func(target string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, ts.URL+target, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("X-Test-Remote-IP", remoteIP)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		return resp.StatusCode
	}

	// Case 1: Auto-pause triggers after idle in tray; SSE keepalive and /api/info / static GET / do not defeat timer.
	sseEvents, sseClosed, sseCancel := openRemoteSSE()
	m.SetInTray(true)
	time.Sleep(45 * time.Millisecond)
	_ = doRemoteGet("/api/info")
	_ = doRemoteGet("/")
	waitAutoPaused(3)
	if !m.IsPaused() {
		t.Fatal("expected Manager.IsPaused() == true after idle timeout")
	}
	sawPausedEvent := false
	select {
	case <-sseClosed:
		for {
			select {
			case data := <-sseEvents:
				if strings.Contains(data, `"paused":true`) {
					sawPausedEvent = true
				}
			default:
				goto drained
			}
		}
	case <-time.After(3 * time.Second):
		t.Fatal("remote SSE did not close after auto-pause")
	}
drained:
	if !sawPausedEvent {
		t.Fatal("remote SSE did not receive paused=true before closing")
	}
	sseCancel()

	req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
	req.RemoteAddr = remoteIP
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"code":"HOST_PAUSED"`) {
		t.Fatalf("remote /api/files after auto-pause = %d %s, want 503 HOST_PAUSED", rec.Code, rec.Body.String())
	}

	// Case 2: Reopening the window after auto-pause must NOT silently resume sharing.
	m.SetInTray(false)
	if !m.IsPaused() {
		t.Fatal("expected reopening main window after auto-pause to keep sharing paused")
	}

	// Case 3: Manual resume while already in tray starts a fresh countdown cycle.
	m.SetInTray(true)
	m.SetPaused(false)
	waitAutoPaused(3)
	if !m.IsPaused() {
		t.Fatal("expected second auto-pause after manual resume while in tray")
	}

	// Case 4: Real business activity resets the idle countdown.
	m.SetInTray(false)
	m.SetPaused(false)
	if _, err := m.SetTrayIdleAutoPause(true, 4); err != nil {
		t.Fatal(err)
	}
	drainAutoPaused()
	m.SetInTray(true)
	time.Sleep(70 * time.Millisecond)
	msgReq, err := http.NewRequest(http.MethodPost, ts.URL+"/api/messages", bytes.NewBufferString(`{"text":"keepalive-msg","sender":"Phone"}`))
	if err != nil {
		t.Fatal(err)
	}
	msgReq.Header.Set("Content-Type", "application/json")
	msgReq.Header.Set("X-Test-Remote-IP", remoteIP)
	msgResp, err := http.DefaultClient.Do(msgReq)
	if err != nil {
		t.Fatal(err)
	}
	_ = msgResp.Body.Close()
	if msgResp.StatusCode != http.StatusCreated {
		t.Fatalf("POST /api/messages = %d, want 201", msgResp.StatusCode)
	}

	time.Sleep(90 * time.Millisecond)
	if code := doRemoteGet("/api/files"); code != http.StatusOK {
		t.Fatalf("expected /api/files to stay 200 after activity reset, got %d", code)
	}
	time.Sleep(60 * time.Millisecond)
	if m.IsPaused() {
		t.Fatal("expected Manager not to pause yet after recent real activity")
	}
	waitAutoPaused(4)

	// Case 5: In-flight upload protects against mid-transfer auto-pause.
	m.SetInTray(false)
	m.SetPaused(false)
	if _, err := m.SetTrayIdleAutoPause(true, 3); err != nil {
		t.Fatal(err)
	}
	drainAutoPaused()
	m.SetInTray(true)

	pr, pw := io.Pipe()
	uploadDone := make(chan int, 1)
	go func() {
		upReq, err := http.NewRequest(http.MethodPut, ts.URL+"/api/upload/raw?target=stream&name=slow.txt", pr)
		if err != nil {
			uploadDone <- -1
			return
		}
		upReq.Header.Set("Content-Type", "text/plain")
		upReq.Header.Set("X-Test-Remote-IP", remoteIP)
		upResp, err := http.DefaultClient.Do(upReq)
		if err != nil {
			uploadDone <- -2
			return
		}
		_, _ = io.Copy(io.Discard, upResp.Body)
		_ = upResp.Body.Close()
		uploadDone <- upResp.StatusCode
	}()

	time.Sleep(20 * time.Millisecond)
	if _, err := io.WriteString(pw, "chunk-1-"); err != nil {
		t.Fatal(err)
	}
	// Hold upload open longer than 2x idle timeout (3 * 35ms = 105ms).
	time.Sleep(240 * time.Millisecond)
	if m.IsPaused() {
		_ = pw.Close()
		t.Fatal("auto-pause interrupted an in-flight upload")
	}
	if _, err := io.WriteString(pw, "chunk-2"); err != nil {
		t.Fatal(err)
	}
	_ = pw.Close()
	if code := <-uploadDone; code != http.StatusOK {
		t.Fatalf("slow upload status = %d, want 200", code)
	}
	waitAutoPaused(3)

	// Case 6: Reopening the main window cancels the pending timer.
	m.SetInTray(false)
	m.SetPaused(false)
	drainAutoPaused()
	m.SetInTray(true)
	time.Sleep(30 * time.Millisecond)
	m.SetInTray(false)
	time.Sleep(180 * time.Millisecond)
	if m.IsPaused() {
		t.Fatal("expected opening main window to cancel idle auto-pause")
	}
	select {
	case mins := <-autoPausedCh:
		t.Fatalf("unexpected OnAutoPaused(%d) after leaving tray", mins)
	default:
	}

	// Case 7: Disabling auto-pause prevents timeout; re-enabling while in tray triggers it.
	if _, err := m.SetTrayIdleAutoPause(false, 3); err != nil {
		t.Fatal(err)
	}
	m.SetInTray(true)
	time.Sleep(180 * time.Millisecond)
	if m.IsPaused() {
		t.Fatal("expected auto-pause disabled to prevent pausing")
	}
	if _, err := m.SetTrayIdleAutoPause(true, 3); err != nil {
		t.Fatal(err)
	}
	waitAutoPaused(3)

	// Host status API remains accessible while auto-paused.
	stReq := httptest.NewRequest(http.MethodGet, "/api/host/status", nil)
	stReq.RemoteAddr = hostIP
	stReq.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	stRec := httptest.NewRecorder()
	m.Handler().ServeHTTP(stRec, stReq)
	var st HostStatus
	if err := json.Unmarshal(stRec.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if stRec.Code != http.StatusOK || !st.Paused || !st.TrayIdleAutoPause || st.TrayIdleMinutes != 3 {
		t.Fatalf("unexpected host status after auto-pause: code=%d status=%+v", stRec.Code, st)
	}
}

func TestEmbeddedWebUITrayIdleGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)
	for _, needle := range []string{
		`id="hs-tray-idle-auto-pause"`,
		`id="hs-tray-idle-minutes"`,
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
		`hs-tray-idle-auto-pause`,
		`hs-tray-idle-minutes`,
		`trayIdleAutoPause`,
		`trayIdleMinutes`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("embedded app.js missing %q", needle)
		}
	}
}
