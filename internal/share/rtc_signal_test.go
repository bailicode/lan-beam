package share

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func readSSEEvent(t *testing.T, ch <-chan []byte, timeout time.Duration) (string, bool) {
	t.Helper()
	select {
	case frame, ok := <-ch:
		if !ok {
			return "", false
		}
		return string(frame), true
	case <-time.After(timeout):
		return "", false
	}
}

func TestRTCSignalTargetedDeliveryAndSecurityGuards(t *testing.T) {
	root := t.TempDir()
	srv, err := NewServer(Options{RootDir: root})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}

	peerA := srv.hub.Register("Alice", "127.0.0.1")
	peerB := srv.hub.Register("Bob", "127.0.0.1")
	peerC := srv.hub.Register("Carol", "127.0.0.1")
	peerRemote := srv.hub.Register("Remote", "192.168.1.99")
	defer srv.hub.Close()

	postSignal := func(body any, remoteAddr string) *httptest.ResponseRecorder {
		var raw []byte
		switch v := body.(type) {
		case []byte:
			raw = v
		default:
			raw, _ = json.Marshal(v)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/rtc/signal", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		req.RemoteAddr = remoteAddr
		rec := httptest.NewRecorder()
		srv.Handler().ServeHTTP(rec, req)
		return rec
	}

	// 1. Valid targeted signal A -> B
	rec := postSignal(map[string]any{
		"from":    peerA.Info.ID,
		"to":      peerB.Info.ID,
		"type":    "invite",
		"payload": map[string]any{"senderName": "Alice"},
	}, "127.0.0.1:50001")
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for valid signal, got %d body=%s", rec.Code, rec.Body.String())
	}
	frameB, ok := readSSEEvent(t, peerB.Events(), 300*time.Millisecond)
	if !ok || !strings.Contains(frameB, "event: rtc.signal") || !strings.Contains(frameB, peerA.Info.ID) {
		t.Fatalf("expected peerB to receive rtc.signal from peerA, got ok=%v frame=%q", ok, frameB)
	}
	// PeerC MUST NOT receive A->B signal
	if frameC, got := readSSEEvent(t, peerC.Events(), 60*time.Millisecond); got {
		t.Fatalf("peerC must not receive A->B signal, got %q", frameC)
	}

	// 2. Unknown sender -> 403
	if r := postSignal(map[string]any{"from": "ghost", "to": peerB.Info.ID, "type": "invite"}, "127.0.0.1:50001"); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unknown sender, got %d", r.Code)
	}

	// 3. Sender IP spoofing -> 403
	if r := postSignal(map[string]any{"from": peerRemote.Info.ID, "to": peerB.Info.ID, "type": "invite"}, "127.0.0.1:50001"); r.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for sender IP mismatch, got %d", r.Code)
	}

	// 4. Self-send -> 400
	if r := postSignal(map[string]any{"from": peerA.Info.ID, "to": peerA.Info.ID, "type": "invite"}, "127.0.0.1:50001"); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for self-send, got %d", r.Code)
	}

	// 5. Disallowed type -> 400
	if r := postSignal(map[string]any{"from": peerA.Info.ID, "to": peerB.Info.ID, "type": "chat"}, "127.0.0.1:50001"); r.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for disallowed signal type, got %d", r.Code)
	}

	// 6. Offline recipient -> 404
	if r := postSignal(map[string]any{"from": peerA.Info.ID, "to": "offline-id", "type": "invite"}, "127.0.0.1:50001"); r.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for offline recipient, got %d", r.Code)
	}

	// 7. Oversized payload (>64 KB) -> 413
	huge := bytes.Repeat([]byte("x"), maxRTCSignalBodyBytes+10)
	if r := postSignal(huge, "127.0.0.1:50001"); r.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversized signal, got %d", r.Code)
	}

	// 8. Paused host rejects remote signaling with 503
	srv.SetHostHooks(nil, func() bool { return true })
	if r := postSignal(map[string]any{"from": peerRemote.Info.ID, "to": peerB.Info.ID, "type": "invite"}, "192.168.1.99:45000"); r.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 while host paused for remote client, got %d", r.Code)
	}
}

func TestRTCSignalRequiresPINWhenEnabled(t *testing.T) {
	root := t.TempDir()
	srv, err := NewServer(Options{RootDir: root, PIN: "4321"})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/rtc/signal", strings.NewReader(`{"from":"a","to":"b","type":"invite"}`))
	req.Header.Set("Content-Type", "application/json")
	req.RemoteAddr = "127.0.0.1:50002"
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 when PIN enabled and unauthenticated, got %d", rec.Code)
	}
}

func TestEmbeddedWebUIWebRTCGuardrails(t *testing.T) {
	indexHTML, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	appJS, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	rtcJS, err := webFS.ReadFile("web/webrtc.js")
	if err != nil {
		t.Fatalf("read webrtc.js: %v", err)
	}
	for _, needle := range []string{`src="webrtc.js"`, `id="p2p-modal"`, `id="p2p-messages-list"`, `id="p2p-transfers-list"`} {
		if !strings.Contains(string(indexHTML), needle) {
			t.Fatalf("index.html missing %q", needle)
		}
	}
	for _, needle := range []string{`/api/rtc/signal`, `'rtc.signal'`, `openP2PModal`, `LanBeamRTC`} {
		if !strings.Contains(string(appJS), needle) {
			t.Fatalf("app.js missing %q", needle)
		}
	}
	for _, needle := range []string{`iceServers: []`, `lanbeam-ctrl`, `lanbeam-data`, `showSaveFilePicker`, `getDirectory`, `bufferedAmountLowThreshold`} {
		if !strings.Contains(string(rtcJS), needle) {
			t.Fatalf("webrtc.js missing %q", needle)
		}
	}
	if nodePath, lookErr := exec.LookPath("node"); lookErr == nil {
		script := `
const rtc = require('./web/webrtc.js');
const payload = new Uint8Array([1, 2, 3, 250, 255]);
const bigOffset = 5 * 1024 * 1024 * 1024 + 12345; // >4GB offset safety check
const frame = rtc.encodeDataFrame(77, bigOffset, payload);
const dec = rtc.decodeDataFrame(frame);
if (!dec || dec.seqId !== 77 || dec.offset !== bigOffset || dec.payload.length !== 5 || dec.payload[4] !== 255) {
  console.error('decode mismatch', dec);
  process.exit(1);
}
if (rtc.decodeDataFrame(new ArrayBuffer(8)) !== null) {
  console.error('short frame should return null');
  process.exit(1);
}
console.log('RTC_FRAME_OK');
`
		cmd := exec.Command(nodePath, "-e", script)
		out, err := cmd.CombinedOutput()
		if err != nil || !strings.Contains(string(out), "RTC_FRAME_OK") {
			t.Fatalf("webrtc.js frame codec test failed: err=%v out=%s", err, string(out))
		}
	}
}
