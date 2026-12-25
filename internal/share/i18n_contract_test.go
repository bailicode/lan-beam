package share

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bailicode/lan-beam/internal/i18n"
)

type sseFrame struct {
	Event string
	Data  string
}

func startSSEReader(t *testing.T, resp *http.Response) <-chan sseFrame {
	t.Helper()
	ch := make(chan sseFrame, 32)
	go func() {
		defer close(ch)
		scanner := bufio.NewScanner(resp.Body)
		var ev, data string
		for scanner.Scan() {
			line := scanner.Text()
			if line == "" {
				if ev != "" || data != "" {
					ch <- sseFrame{Event: ev, Data: data}
					ev, data = "", ""
				}
				continue
			}
			if strings.HasPrefix(line, "event:") {
				ev = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			} else if strings.HasPrefix(line, "data:") {
				data = strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			}
		}
	}()
	return ch
}

func waitForSSEEvent(t *testing.T, ch <-chan sseFrame, wantEvent string, timeout time.Duration) sseFrame {
	t.Helper()
	deadline := time.After(timeout)
	for {
		select {
		case f, ok := <-ch:
			if !ok {
				t.Fatalf("SSE stream closed unexpectedly while waiting for event %q", wantEvent)
			}
			if f.Event == wantEvent {
				return f
			}
		case <-deadline:
			t.Fatalf("timed out waiting for SSE event %q", wantEvent)
		}
	}
}

func TestOptionsNormalizeLanguageAndDefaultTitle(t *testing.T) {
	dir := t.TempDir()

	// Empty Language preserves legacy Chinese default title for backward compatibility.
	oEmpty := Options{RootDir: dir, Host: "127.0.0.1"}
	if err := oEmpty.Normalize(); err != nil {
		t.Fatalf("Normalize empty lang: %v", err)
	}
	if oEmpty.Language != "" {
		t.Fatalf("oEmpty.Language = %q, want empty", oEmpty.Language)
	}
	if oEmpty.Title != i18n.DefaultTitleZH {
		t.Fatalf("oEmpty.Title = %q, want %q", oEmpty.Title, i18n.DefaultTitleZH)
	}

	// "auto" normalizes to "" and keeps legacy default title compatibility.
	oAuto := Options{RootDir: dir, Host: "127.0.0.1", Language: " AUTO "}
	if err := oAuto.Normalize(); err != nil {
		t.Fatalf("Normalize auto lang: %v", err)
	}
	if oAuto.Language != "" {
		t.Fatalf("oAuto.Language = %q, want empty", oAuto.Language)
	}

	// Explicit "ja_JP" normalizes to "ja" and selects Japanese default title.
	oJA := Options{RootDir: dir, Host: "127.0.0.1", Language: "ja_JP"}
	if err := oJA.Normalize(); err != nil {
		t.Fatalf("Normalize ja_JP: %v", err)
	}
	if oJA.Language != i18n.LangJA || oJA.EffectiveLanguage() != i18n.LangJA {
		t.Fatalf("oJA language = %q / effective = %q, want %q", oJA.Language, oJA.EffectiveLanguage(), i18n.LangJA)
	}
	if oJA.Title != i18n.DefaultTitleJA {
		t.Fatalf("oJA.Title = %q, want %q", oJA.Title, i18n.DefaultTitleJA)
	}

	// Explicit "en-US" normalizes to "en" and selects English default title.
	oEN := Options{RootDir: dir, Host: "127.0.0.1", Language: "en-US"}
	if err := oEN.Normalize(); err != nil {
		t.Fatalf("Normalize en-US: %v", err)
	}
	if oEN.Language != i18n.LangEN || oEN.Title != i18n.DefaultTitleEN {
		t.Fatalf("oEN = (%q, %q), want (%q, %q)", oEN.Language, oEN.Title, i18n.LangEN, i18n.DefaultTitleEN)
	}

	// Invalid language fails Normalize.
	oBad := Options{RootDir: dir, Host: "127.0.0.1", Language: "fr-FR"}
	if err := oBad.Normalize(); err == nil {
		t.Fatal("expected Normalize error for unsupported language fr-FR")
	}
}

func TestManagerHotSwitchLanguagePreservesSSEMessagesAndCustomTitle(t *testing.T) {
	dir := t.TempDir()

	var (
		mu            sync.Mutex
		configChanges []Options
		statusChanges []HostStatus
	)
	m := newTestManager(t, dir, func(o *Options) {
		o.Language = i18n.LangZH
		o.Persist = false
	}, HostActions{
		OnConfigChanged: func(opts Options) {
			mu.Lock()
			configChanges = append(configChanges, opts)
			mu.Unlock()
		},
		OnStatusChanged: func(st HostStatus) {
			mu.Lock()
			statusChanges = append(statusChanges, st)
			mu.Unlock()
		},
	})
	baseURL := fmt.Sprintf("http://127.0.0.1:%d", m.Port())
	httpClient := &http.Client{Transport: &http.Transport{}}
	defer httpClient.CloseIdleConnections()

	// 1. Open a live SSE connection against the running Manager HTTP server.
	sseCtx, sseCancel := context.WithCancel(context.Background())
	defer sseCancel()
	sseReq, err := http.NewRequestWithContext(sseCtx, http.MethodGet, baseURL+"/api/events?name=tester", nil)
	if err != nil {
		t.Fatal(err)
	}
	sseResp, err := httpClient.Do(sseReq)
	if err != nil {
		t.Fatalf("open SSE: %v", err)
	}
	defer sseResp.Body.Close()
	if sseResp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d, want 200", sseResp.StatusCode)
	}
	sseCh := startSSEReader(t, sseResp)
	waitForSSEEvent(t, sseCh, "connected", 3*time.Second)

	// 2. Post an in-memory (non-persisted) message before switching language.
	msgResp, err := httpClient.Post(baseURL+"/api/messages", "application/json", bytes.NewBufferString(`{"text":"keep-me-across-lang-switch","sender":"Alice"}`))
	if err != nil {
		t.Fatalf("post message: %v", err)
	}
	_, _ = io.Copy(io.Discard, msgResp.Body)
	_ = msgResp.Body.Close()
	if msgResp.StatusCode != http.StatusCreated {
		t.Fatalf("post message status = %d, want 201", msgResp.StatusCode)
	}
	waitForSSEEvent(t, sseCh, "message.created", 3*time.Second)

	// 3. Hot-switch language via POST /api/host/language -> "ja".
	langReq, err := http.NewRequest(http.MethodPost, baseURL+"/api/host/language", bytes.NewBufferString(`{"language":"ja"}`))
	if err != nil {
		t.Fatal(err)
	}
	langReq.Header.Set("Content-Type", "application/json")
	langReq.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	langResp, err := httpClient.Do(langReq)
	if err != nil {
		t.Fatalf("POST /api/host/language: %v", err)
	}
	var langBody struct {
		Status HostStatus `json:"status"`
	}
	if err := json.NewDecoder(langResp.Body).Decode(&langBody); err != nil {
		t.Fatalf("decode language response: %v", err)
	}
	_, _ = io.Copy(io.Discard, langResp.Body)
	_ = langResp.Body.Close()
	if langResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/host/language = %d, want 200", langResp.StatusCode)
	}
	if langBody.Status.Language != i18n.LangJA {
		t.Fatalf("status.Language = %q, want %q", langBody.Status.Language, i18n.LangJA)
	}
	if langBody.Status.Title != i18n.DefaultTitleJA {
		t.Fatalf("status.Title = %q, want %q", langBody.Status.Title, i18n.DefaultTitleJA)
	}

	// 4. Verify SSE client stayed connected and received host.status with language & title fields.
	hsFrame := waitForSSEEvent(t, sseCh, "host.status", 3*time.Second)
	var hsPayload map[string]any
	if err := json.Unmarshal([]byte(hsFrame.Data), &hsPayload); err != nil {
		t.Fatalf("decode host.status SSE: %v", err)
	}
	if hsPayload["language"] != i18n.LangJA || hsPayload["title"] != i18n.DefaultTitleJA || hsPayload["customTitle"] != false {
		t.Fatalf("unexpected host.status payload: %+v", hsPayload)
	}
	for _, key := range []string{"paused", "dirPaused", "trayIdleAutoPause", "trayIdleMinutes"} {
		if _, exists := hsPayload[key]; !exists {
			t.Fatalf("host.status payload missing %q: %+v", key, hsPayload)
		}
	}

	// 5. Verify OnConfigChanged & OnStatusChanged callbacks received the update.
	mu.Lock()
	cfgLen := len(configChanges)
	var lastCfg Options
	if cfgLen > 0 {
		lastCfg = configChanges[cfgLen-1]
	}
	stLen := len(statusChanges)
	var lastSt HostStatus
	if stLen > 0 {
		lastSt = statusChanges[stLen-1]
	}
	mu.Unlock()
	if cfgLen == 0 || lastCfg.Language != i18n.LangJA || lastCfg.Title != i18n.DefaultTitleJA {
		t.Fatalf("OnConfigChanged not updated: len=%d last=%+v", cfgLen, lastCfg)
	}
	if stLen == 0 || lastSt.Language != i18n.LangJA || lastSt.Title != i18n.DefaultTitleJA {
		t.Fatalf("OnStatusChanged not updated: len=%d last=%+v", stLen, lastSt)
	}

	// 6. Verify UpdateConfig with ONLY Language fast-paths without dropping SSE or messages.
	enLang := "en-US"
	stEN, portChanged, err := m.UpdateConfig(HostConfigPatch{Language: &enLang})
	if err != nil {
		t.Fatalf("UpdateConfig language-only: %v", err)
	}
	if portChanged {
		t.Fatal("expected portChanged=false for language-only UpdateConfig")
	}
	if stEN.Language != i18n.LangEN || stEN.Title != i18n.DefaultTitleEN {
		t.Fatalf("UpdateConfig language-only got (%q, %q)", stEN.Language, stEN.Title)
	}
	hsFrameEN := waitForSSEEvent(t, sseCh, "host.status", 3*time.Second)
	var hsEN map[string]any
	if err := json.Unmarshal([]byte(hsFrameEN.Data), &hsEN); err != nil {
		t.Fatalf("decode en host.status: %v", err)
	}
	if hsEN["language"] != i18n.LangEN || hsEN["title"] != i18n.DefaultTitleEN {
		t.Fatalf("unexpected en host.status payload: %+v", hsEN)
	}

	// 7. Verify SSE stream STILL receives new events and the earlier non-persisted message survived both switches.
	msg2Resp, err := httpClient.Post(baseURL+"/api/messages", "application/json", bytes.NewBufferString(`{"text":"after-lang-switch","sender":"Bob"}`))
	if err != nil {
		t.Fatalf("post second message: %v", err)
	}
	_, _ = io.Copy(io.Discard, msg2Resp.Body)
	_ = msg2Resp.Body.Close()
	waitForSSEEvent(t, sseCh, "message.created", 3*time.Second)

	listResp, err := httpClient.Get(baseURL + "/api/messages")
	if err != nil {
		t.Fatalf("GET /api/messages: %v", err)
	}
	var listBody struct {
		Messages []Message `json:"messages"`
	}
	if err := json.NewDecoder(listResp.Body).Decode(&listBody); err != nil {
		t.Fatalf("decode messages: %v", err)
	}
	_, _ = io.Copy(io.Discard, listResp.Body)
	_ = listResp.Body.Close()
	if len(listBody.Messages) != 2 || listBody.Messages[0].Text != "keep-me-across-lang-switch" {
		t.Fatalf("expected non-persisted message to survive language hot-switches, got %+v", listBody.Messages)
	}

	// 8. Verify GET /api/info reflects the hot-switched language and default title.
	infoResp, err := httpClient.Get(baseURL + "/api/info")
	if err != nil {
		t.Fatalf("GET /api/info: %v", err)
	}
	var info map[string]any
	if err := json.NewDecoder(infoResp.Body).Decode(&info); err != nil {
		t.Fatalf("decode /api/info: %v", err)
	}
	_, _ = io.Copy(io.Discard, infoResp.Body)
	_ = infoResp.Body.Close()
	if info["language"] != i18n.LangEN || info["title"] != i18n.DefaultTitleEN || info["customTitle"] != false {
		t.Fatalf("unexpected /api/info after switch: %+v", info)
	}

	// Close SSE client cleanly before triggering a full UpdateConfig reload below.
	sseCancel()
	_ = sseResp.Body.Close()

	// 9. Verify custom title is preserved across language hot-switch.
	customTitle := "My Studio Share"
	if _, _, err := m.UpdateConfig(HostConfigPatch{Title: &customTitle}); err != nil {
		t.Fatalf("set custom title: %v", err)
	}
	stCustom, err := m.SetLanguage(i18n.LangJA)
	if err != nil {
		t.Fatalf("SetLanguage with custom title: %v", err)
	}
	if stCustom.Title != customTitle || stCustom.Language != i18n.LangJA {
		t.Fatalf("custom title overwritten on language switch: got %+v", stCustom)
	}
	infoResp2, err := httpClient.Get(baseURL + "/api/info")
	if err != nil {
		t.Fatalf("GET /api/info custom title: %v", err)
	}
	var info2 map[string]any
	_ = json.NewDecoder(infoResp2.Body).Decode(&info2)
	_, _ = io.Copy(io.Discard, infoResp2.Body)
	_ = infoResp2.Body.Close()
	if info2["title"] != customTitle || info2["customTitle"] != true || info2["language"] != i18n.LangJA {
		t.Fatalf("unexpected /api/info with custom title: %+v", info2)
	}

	// 10. Reject invalid language / bad JSON with 400 and remote callers with 403.
	h := m.Handler()
	for _, body := range []string{`{"language":"fr-FR"}`, `{"language":""}`, `{"language":"auto"}`, `{bad-json`} {
		req := httptest.NewRequest(http.MethodPost, "/api/host/language", bytes.NewBufferString(body))
		req.RemoteAddr = "127.0.0.1:51001"
		req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST /api/host/language body=%s got %d, want 400", body, rec.Code)
		}
	}

	// Remote non-loopback caller is rejected with 403 even with valid token.
	remoteReq := httptest.NewRequest(http.MethodPost, "/api/host/language", bytes.NewBufferString(`{"language":"zh-CN"}`))
	remoteReq.RemoteAddr = "192.168.1.88:51002"
	remoteReq.Header.Set("X-LanBeam-Host-Token", m.HostToken())
	remoteRec := httptest.NewRecorder()
	h.ServeHTTP(remoteRec, remoteReq)
	if remoteRec.Code != http.StatusForbidden {
		t.Fatalf("remote POST /api/host/language = %d, want 403", remoteRec.Code)
	}

	// Loopback caller without token is rejected with 403.
	unauthReq := httptest.NewRequest(http.MethodPost, "/api/host/language", bytes.NewBufferString(`{"language":"zh-CN"}`))
	unauthReq.RemoteAddr = "127.0.0.1:51003"
	unauthRec := httptest.NewRecorder()
	h.ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("unauthenticated loopback POST /api/host/language = %d, want 403", unauthRec.Code)
	}
}

func TestPausedInfoIncludesLanguageWithoutLeakingHostSecrets(t *testing.T) {
	dir := t.TempDir()
	m := newTestManager(t, dir, func(o *Options) {
		o.Language = i18n.LangJA
	}, HostActions{})
	h := m.Handler()

	// Active remote /api/info includes language.
	req := httptest.NewRequest(http.MethodGet, "/api/info", nil)
	req.RemoteAddr = "192.168.1.50:52001"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("active /api/info = %d, want 200", rec.Code)
	}
	var activeInfo map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &activeInfo); err != nil {
		t.Fatalf("decode active /api/info: %v", err)
	}
	if activeInfo["language"] != i18n.LangJA {
		t.Fatalf("active /api/info language = %v, want %q", activeInfo["language"], i18n.LangJA)
	}

	// Pause and check remote /api/info includes language and leaks no host fields.
	m.SetPaused(true)
	req = httptest.NewRequest(http.MethodGet, "/api/info", nil)
	req.RemoteAddr = "192.168.1.50:52002"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("paused /api/info = %d, want 200", rec.Code)
	}
	var pausedInfo map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &pausedInfo); err != nil {
		t.Fatalf("decode paused /api/info: %v", err)
	}
	if pausedInfo["paused"] != true || pausedInfo["language"] != i18n.LangJA {
		t.Fatalf("unexpected paused /api/info: %+v", pausedInfo)
	}
	for _, forbidden := range []string{"hostMode", "rootDir", "urls", "firewall"} {
		if _, leaked := pausedInfo[forbidden]; leaked {
			t.Fatalf("paused /api/info leaked %q", forbidden)
		}
	}

	// Switching language while paused updates paused /api/info immediately.
	if _, err := m.SetLanguage(i18n.LangEN); err != nil {
		t.Fatalf("SetLanguage while paused: %v", err)
	}
	req = httptest.NewRequest(http.MethodGet, "/api/info", nil)
	req.RemoteAddr = "192.168.1.50:52003"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var pausedInfoEN map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &pausedInfoEN)
	if pausedInfoEN["language"] != i18n.LangEN || pausedInfoEN["title"] != i18n.DefaultTitleEN {
		t.Fatalf("paused /api/info after SetLanguage(en) = %+v", pausedInfoEN)
	}
}

func TestStructuredErrorCodes(t *testing.T) {
	dir := t.TempDir()
	sampleFile := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(sampleFile, []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	decodeErrCode := func(t *testing.T, rec *httptest.ResponseRecorder) (string, string) {
		t.Helper()
		var body struct {
			Error string `json:"error"`
			Code  string `json:"code"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode error JSON %q: %v", rec.Body.String(), err)
		}
		return body.Code, body.Error
	}

	// 1. DIR_PAUSED on /api/files when dirPaused=true for remote clients.
	t.Run("DIR_PAUSED", func(t *testing.T) {
		m := newTestManager(t, dir, func(o *Options) {
			o.DirPaused = true
		}, HostActions{})
		h := m.Handler()

		req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
		req.RemoteAddr = "192.168.1.60:53001"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("GET /api/files dirPaused = %d, want 503", rec.Code)
		}
		code, msg := decodeErrCode(t, rec)
		if code != "DIR_PAUSED" || msg == "" {
			t.Fatalf("got code=%q error=%q, want DIR_PAUSED", code, msg)
		}
	})

	// 2. INVALID_PIN on POST /api/auth.
	t.Run("INVALID_PIN", func(t *testing.T) {
		m := newTestManager(t, dir, func(o *Options) {
			o.PIN = "1357"
		}, HostActions{})
		h := m.Handler()

		req := httptest.NewRequest(http.MethodPost, "/api/auth", bytes.NewBufferString(`{"pin":"9999"}`))
		req.RemoteAddr = "192.168.1.60:53002"
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("POST /api/auth wrong PIN = %d, want 401", rec.Code)
		}
		code, msg := decodeErrCode(t, rec)
		if code != "INVALID_PIN" || msg == "" {
			t.Fatalf("got code=%q error=%q, want INVALID_PIN", code, msg)
		}
	})

	// 3. READ_ONLY on write endpoints in server.go and files.go.
	t.Run("READ_ONLY", func(t *testing.T) {
		m := newTestManager(t, dir, func(o *Options) {
			o.ReadOnly = true
		}, HostActions{})
		h := m.Handler()

		cases := []struct {
			method string
			path   string
			body   string
		}{
			{http.MethodPost, "/api/messages", `{"text":"blocked"}`},
			{http.MethodDelete, "/api/messages", ""},
			{http.MethodPost, "/api/mkdir", `{"path":"","name":"blocked"}`},
			{http.MethodDelete, "/api/files?path=sample.txt", ""},
		}
		for _, tc := range cases {
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			req.RemoteAddr = "192.168.1.60:53003"
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("%s %s in read-only = %d, want 403", tc.method, tc.path, rec.Code)
			}
			code, msg := decodeErrCode(t, rec)
			if code != "READ_ONLY" || msg == "" {
				t.Fatalf("%s %s got code=%q error=%q, want READ_ONLY", tc.method, tc.path, code, msg)
			}
		}
	})

	// 4. DELETE_DISABLED on DELETE /api/files when AllowDelete=false.
	t.Run("DELETE_DISABLED", func(t *testing.T) {
		m := newTestManager(t, dir, func(o *Options) {
			o.ReadOnly = false
			o.AllowDelete = false
		}, HostActions{})
		h := m.Handler()

		req := httptest.NewRequest(http.MethodDelete, "/api/files?path=sample.txt", nil)
		req.RemoteAddr = "192.168.1.60:53004"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("DELETE /api/files with AllowDelete=false = %d, want 403", rec.Code)
		}
		code, msg := decodeErrCode(t, rec)
		if code != "DELETE_DISABLED" || msg == "" {
			t.Fatalf("got code=%q error=%q, want DELETE_DISABLED", code, msg)
		}
	})

	// 5. Resumable upload enforces READ_ONLY and DIR_PAUSED structured codes.
	t.Run("RESUMABLE_CODES", func(t *testing.T) {
		roMgr := newTestManager(t, dir, func(o *Options) { o.ReadOnly = true }, HostActions{})
		req := httptest.NewRequest(http.MethodPost, "/api/upload/resumable/init", strings.NewReader(`{"fileName":"a.bin","size":10,"target":"stream"}`))
		req.RemoteAddr = "192.168.1.60:53005"
		rec := httptest.NewRecorder()
		roMgr.Handler().ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("resumable init read-only = %d, want 403", rec.Code)
		}
		if code, _ := decodeErrCode(t, rec); code != "READ_ONLY" {
			t.Fatalf("resumable init read-only code = %q, want READ_ONLY", code)
		}

		dpMgr := newTestManager(t, dir, func(o *Options) { o.DirPaused = true }, HostActions{})
		req2 := httptest.NewRequest(http.MethodPost, "/api/upload/resumable/init", strings.NewReader(`{"fileName":"a.bin","size":10,"target":"dir"}`))
		req2.RemoteAddr = "192.168.1.60:53006"
		rec2 := httptest.NewRecorder()
		dpMgr.Handler().ServeHTTP(rec2, req2)
		if rec2.Code != http.StatusServiceUnavailable {
			t.Fatalf("resumable init dirPaused = %d, want 503", rec2.Code)
		}
		if code, _ := decodeErrCode(t, rec2); code != "DIR_PAUSED" {
			t.Fatalf("resumable init dirPaused code = %q, want DIR_PAUSED", code)
		}
	})
}

func TestPre2LocalizationUpdaterTLSResumableRTC(t *testing.T) {
	dir := t.TempDir()

	// 1. TLS cert/key pairing error localizes across zh-CN / ja / en in both Normalize and NewTLSManager.
	for _, tc := range []struct {
		lang string
		want string
	}{
		{i18n.LangZH, "成对提供"},
		{i18n.LangJA, "セットで指定"},
		{i18n.LangEN, "provided together"},
	} {
		opts := Options{RootDir: dir, Language: tc.lang, HTTPS: true, TLSCertFile: "only.crt"}
		if err := opts.Normalize(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Options.Normalize(%s) err = %v, want substring %q", tc.lang, err, tc.want)
		}
		if _, err := NewTLSManager(opts, nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("NewTLSManager(%s) err = %v, want substring %q", tc.lang, err, tc.want)
		}
	}

	// 2. Updater errors track live Manager language hot-switches.
	m := newTestManager(t, dir, func(o *Options) {
		o.Language = i18n.LangZH
		o.Version = "0.1.0-pre.2"
	}, HostActions{})
	h := m.Handler()

	checkUpdateErr := func(lang, endpoint, wantSubstr string) {
		t.Helper()
		if _, err := m.SetLanguage(lang); err != nil {
			t.Fatalf("SetLanguage(%s): %v", lang, err)
		}
		req := httptest.NewRequest(http.MethodPost, endpoint, nil)
		req.RemoteAddr = "127.0.0.1:58001"
		req.Header.Set("X-LanBeam-Host-Token", m.HostToken())
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("POST %s (%s) = %d body=%s, want 400", endpoint, lang, rec.Code, rec.Body.String())
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		gotErr, _ := body["error"].(string)
		if !strings.Contains(gotErr, wantSubstr) {
			t.Errorf("POST %s (%s) error = %q, want substring %q", endpoint, lang, gotErr, wantSubstr)
		}
	}

	checkUpdateErr(i18n.LangZH, "/api/host/update/download", "没有可下载的新版本")
	checkUpdateErr(i18n.LangJA, "/api/host/update/download", "ダウンロード可能な新しいバージョンはありません")
	checkUpdateErr(i18n.LangEN, "/api/host/update/download", "No update is currently available")

	checkUpdateErr(i18n.LangZH, "/api/host/update/install", "尚未下载或校验完成")
	checkUpdateErr(i18n.LangJA, "/api/host/update/install", "ダウンロードまたは検証が完了していません")
	checkUpdateErr(i18n.LangEN, "/api/host/update/install", "not finished downloading or verifying")

	// 3. Resumable session_not_found, TLS ca.crt 404, and RTC peer_offline localize by Accept-Language.
	srv, err := NewServer(Options{RootDir: dir, Language: i18n.LangZH})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	peerA := srv.hub.Register("Alice", "127.0.0.1")
	defer srv.hub.Close()

	for _, tc := range []struct {
		accept        string
		wantResumable string
		wantCA        string
		wantRTC       string
	}{
		{"zh-CN", "断点续传会话不存在", "本地根 CA", "目标设备已离线"},
		{"ja-JP", "レジュームアップロード", "ローカルルート CA", "相手デバイスはオフライン"},
		{"en-US", "Resumable upload session not found", "Local root CA", "Target device is offline"},
	} {
		// Resumable 404
		r1 := httptest.NewRequest(http.MethodGet, "/api/upload/resumable/nonexistent", nil)
		r1.RemoteAddr = "127.0.0.1:58002"
		r1.Header.Set("Accept-Language", tc.accept)
		w1 := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w1, r1)
		if w1.Code != http.StatusNotFound || !strings.Contains(w1.Body.String(), tc.wantResumable) {
			t.Errorf("resumable 404 (%s) = %d %s, want %q", tc.accept, w1.Code, w1.Body.String(), tc.wantResumable)
		}

		// TLS CA 404
		r2 := httptest.NewRequest(http.MethodGet, "/api/tls/ca.crt", nil)
		r2.RemoteAddr = "127.0.0.1:58003"
		r2.Header.Set("Accept-Language", tc.accept)
		w2 := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w2, r2)
		if w2.Code != http.StatusNotFound || !strings.Contains(w2.Body.String(), tc.wantCA) {
			t.Errorf("ca.crt 404 (%s) = %d %s, want %q", tc.accept, w2.Code, w2.Body.String(), tc.wantCA)
		}

		// RTC peer_offline 404
		sigBody := fmt.Sprintf(`{"from":%q,"to":"offline-peer","type":"invite"}`, peerA.Info.ID)
		r3 := httptest.NewRequest(http.MethodPost, "/api/rtc/signal", strings.NewReader(sigBody))
		r3.RemoteAddr = "127.0.0.1:58004"
		r3.Header.Set("Content-Type", "application/json")
		r3.Header.Set("Accept-Language", tc.accept)
		w3 := httptest.NewRecorder()
		srv.Handler().ServeHTTP(w3, r3)
		if w3.Code != http.StatusNotFound || !strings.Contains(w3.Body.String(), tc.wantRTC) {
			t.Errorf("rtc 404 (%s) = %d %s, want %q", tc.accept, w3.Code, w3.Body.String(), tc.wantRTC)
		}
	}
}
