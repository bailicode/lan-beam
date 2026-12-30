package share

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestSensitiveMessageAPIAndPersistence(t *testing.T) {
	root := t.TempDir()
	_, ts1, _ := newTestServer(t, Options{RootDir: root, Persist: true})

	// Subscribe to SSE to confirm sensitive flag broadcasts intact.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sseReq, err := http.NewRequestWithContext(ctx, http.MethodGet, ts1.URL+"/api/events?name=Watcher", nil)
	if err != nil {
		t.Fatal(err)
	}
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatal(err)
	}
	defer sseResp.Body.Close()

	type sseFrame struct {
		event string
		data  string
	}
	frames := make(chan sseFrame, 32)
	go func() {
		sc := bufio.NewScanner(sseResp.Body)
		var curEvent string
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "event: ") {
				curEvent = strings.TrimPrefix(line, "event: ")
			} else if strings.HasPrefix(line, "data: ") {
				frames <- sseFrame{event: curEvent, data: strings.TrimPrefix(line, "data: ")}
			}
		}
	}()
	waitFrame := func(wantEvent, wantSubstr string) sseFrame {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for {
			select {
			case f := <-frames:
				if f.event == wantEvent && (wantSubstr == "" || strings.Contains(f.data, wantSubstr)) {
					return f
				}
			case <-deadline:
				t.Fatalf("timed out waiting for SSE event %q containing %q", wantEvent, wantSubstr)
			}
		}
	}
	waitFrame("connected", "")

	// 1. JSON POST with sensitive: true
	resp, err := http.Post(ts1.URL+"/api/messages", "application/json", strings.NewReader(`{"text":"889900","sender":"Alice","sensitive":true}`))
	if err != nil {
		t.Fatal(err)
	}
	raw1, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST sensitive json status = %d body=%s, want 201", resp.StatusCode, raw1)
	}
	var m1 Message
	if err := json.Unmarshal(raw1, &m1); err != nil {
		t.Fatal(err)
	}
	if !m1.Sensitive || m1.Text != "889900" {
		t.Fatalf("unexpected m1: %+v", m1)
	}
	if !strings.Contains(string(raw1), `"sensitive":true`) {
		t.Fatalf("expected raw JSON to contain sensitive:true, got %s", raw1)
	}
	sseMsg := waitFrame("message.created", `"sensitive":true`)
	if !strings.Contains(sseMsg.data, `"text":"889900"`) {
		t.Fatalf("unexpected SSE payload: %s", sseMsg.data)
	}

	// 2. JSON POST without sensitive omits "sensitive" field from JSON response
	resp, err = http.Post(ts1.URL+"/api/messages", "application/json", strings.NewReader(`{"text":"hello normal","sender":"Bob"}`))
	if err != nil {
		t.Fatal(err)
	}
	raw2, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST normal json status = %d, want 201", resp.StatusCode)
	}
	if strings.Contains(string(raw2), `"sensitive"`) {
		t.Fatalf("expected non-sensitive JSON to omit sensitive field, got %s", raw2)
	}

	// 3. Plain-text curl style with ?sensitive=1
	resp, err = http.Post(ts1.URL+"/api/messages?sender=CLI&sensitive=1", "application/x-www-form-urlencoded", strings.NewReader("curl-secret-123"))
	if err != nil {
		t.Fatal(err)
	}
	raw3, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("POST plain sensitive status = %d, want 201", resp.StatusCode)
	}
	var m3 Message
	if err := json.Unmarshal(raw3, &m3); err != nil {
		t.Fatal(err)
	}
	if !m3.Sensitive || m3.Text != "curl-secret-123" {
		t.Fatalf("unexpected m3: %+v", m3)
	}

	// 4. Restart with Persist: true restores sensitive flags accurately
	_, ts2, _ := newTestServer(t, Options{RootDir: root, Persist: true})
	resp, err = http.Get(ts2.URL + "/api/messages")
	if err != nil {
		t.Fatal(err)
	}
	var listRes struct {
		Messages []Message `json:"messages"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&listRes); err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if len(listRes.Messages) != 3 {
		t.Fatalf("restored %d messages, want 3", len(listRes.Messages))
	}
	if !listRes.Messages[0].Sensitive || listRes.Messages[1].Sensitive || !listRes.Messages[2].Sensitive {
		t.Fatalf("restored sensitive flags mismatch: %+v", listRes.Messages)
	}
}

func TestEmbeddedWebUISettingsPinAndSensitiveMaskGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)
	for _, needle := range []string{
		`id="hs-pin" type="password"`,
		`id="hs-pin-toggle-btn"`,
		`id="btn-toggle-sensitive"`,
		`<script src="sensitive.js"></script>`,
	} {
		if !strings.Contains(indexHTML, needle) {
			t.Errorf("embedded index.html missing %q", needle)
		}
	}
	if strings.Contains(indexHTML, `id="hs-pin" type="text"`) {
		t.Errorf("embedded index.html must not render #hs-pin as plaintext type=\"text\"")
	}
	sensIdx := strings.Index(indexHTML, `<script src="sensitive.js"></script>`)
	appIdx := strings.Index(indexHTML, `<script src="app.js"></script>`)
	if sensIdx < 0 || appIdx < 0 || sensIdx > appIdx {
		t.Errorf("sensitive.js must load before app.js (sens=%d app=%d)", sensIdx, appIdx)
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	for _, needle := range []string{
		`setHostSettingsPinVisible`,
		`analyzeMessageText`,
		`LanBeamSensitive`,
		`revealedSensitiveIds`,
		`composerSensitive`,
		`copyText(msg.text`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("embedded app.js missing %q", needle)
		}
	}

	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)
	for _, needle := range []string{
		`.pin-input-wrap`,
		`.msg-text-masked`,
		`.badge-secret`,
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("embedded style.css missing %q", needle)
		}
	}

	// Guardrail: no lookbehind regex in sensitive.js (older mobile Safari compatibility).
	sensBytes, err := webFS.ReadFile("web/sensitive.js")
	if err != nil {
		t.Fatalf("read embedded sensitive.js: %v", err)
	}
	if strings.Contains(string(sensBytes), `(?<=`) || strings.Contains(string(sensBytes), `(?<!`) {
		t.Errorf("embedded sensitive.js must not use regex lookbehind assertions")
	}
}

func TestSensitiveJSDetectionAndMaskingMatrix(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping JS masking matrix test")
	}

	script := `
const assert = require('assert');
const { MASK_TOKEN, maskSensitiveText } = require('./web/sensitive.js');

const cases = [
  // Manual secret mode
  { name: 'manual secret', input: '123456', force: true, wantSensitive: true, wantFullMask: true, wantMasked: MASK_TOKEN },

  // API keys / tokens / JWT / auth headers
  { name: 'openai sk-proj key', input: 'sk-proj-1234567890abcdefghij1234', wantSensitive: true, wantFullMask: true, wantMasked: MASK_TOKEN },
  { name: 'github ghp token', input: 'ghp_1234567890ABCDEFGHIJklmnop', wantSensitive: true, wantFullMask: true, wantMasked: MASK_TOKEN },
  { name: 'github fine-grained pat', input: 'github_pat_11ABCDEFG_0123456789abcdef', wantSensitive: true, wantFullMask: true, wantMasked: MASK_TOKEN },
  { name: 'aws access key', input: 'AKIAIOSFODNN7EXAMPLE', wantSensitive: true, wantFullMask: true, wantMasked: MASK_TOKEN },
  { name: 'google api key', input: 'AIzaSyD-1234567890abcdefghijklmnopqrstuv', wantSensitive: true, wantFullMask: true, wantMasked: MASK_TOKEN },
  { name: 'jwt token', input: 'eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0NTY3ODkwIn0.dozjgNryP4J3jVmNHl0w5N_XgL0n3I9PlFUP0THsR8U', wantSensitive: true, wantFullMask: true, wantMasked: MASK_TOKEN },
  { name: 'bearer auth header', input: 'Authorization: Bearer eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9', wantSensitive: true, wantFullMask: false, wantMasked: 'Authorization: Bearer ' + MASK_TOKEN },

  // Standalone high-entropy random tokens / long numeric codes (no vendor prefix)
  { name: 'bare random alphanumeric token', input: 'eypf5gzzFynqq3kL', wantSensitive: true, wantFullMask: true, wantMasked: MASK_TOKEN },
  { name: 'bare random token inline', input: '访问码 eypf5gzzFynqq3kL 请查收', wantSensitive: true, wantFullMask: false, wantMasked: '访问码 ' + MASK_TOKEN + ' 请查收' },
  { name: 'bare random token with punctuation', input: 'code=(eypf5gzzFynqq3kL)', wantSensitive: true, wantFullMask: false, wantMasked: 'code=(' + MASK_TOKEN + ')' },
  { name: 'long numeric access code', input: '394857102938', wantSensitive: true, wantFullMask: true, wantMasked: MASK_TOKEN },

  // PEM private key
  {
    name: 'pem private key block',
    input: '-----BEGIN RSA PRIVATE KEY-----\nMIIEowIBAAKCAQEAtest\n-----END RSA PRIVATE KEY-----',
    wantSensitive: true,
    wantFullMask: true,
    wantMasked: MASK_TOKEN,
  },

  // Credential URL
  {
    name: 'postgres credential url',
    input: 'postgres://admin:S3cret!@192.168.1.5:5432/app',
    wantSensitive: true,
    wantFullMask: false,
    wantMasked: 'postgres://admin:' + MASK_TOKEN + '@192.168.1.5:5432/app',
  },

  // Chinese key-value and natural language
  { name: 'cn colon password', input: '密码：Abc@123456', wantSensitive: true, wantFullMask: false, wantMasked: '密码：' + MASK_TOKEN },
  { name: 'cn multi kv', input: '账号：root 密码：Root@2026', wantSensitive: true, wantFullMask: false, wantMasked: '账号：root 密码：' + MASK_TOKEN },
  { name: 'cn wifi no colon', input: 'WiFi密码是 MyWifi8888', wantSensitive: true, wantFullMask: false, wantMasked: 'WiFi密码是 ' + MASK_TOKEN },

  // Multi-line .env
  {
    name: 'multiline dotenv',
    input: 'HOST=10.0.0.1\nDB_PASSWORD=p@ss\nAPI_KEY=xyz123456',
    wantSensitive: true,
    wantFullMask: false,
    wantMasked: 'HOST=10.0.0.1\nDB_PASSWORD=' + MASK_TOKEN + '\nAPI_KEY=' + MASK_TOKEN,
  },

  // JSON object
  {
    name: 'json object password',
    input: '{"user":"alice","password":"mySecret99","requirePassword":true}',
    wantSensitive: true,
    wantFullMask: false,
    wantMasked: '{"user":"alice","password":"' + MASK_TOKEN + '","requirePassword":true}',
  },

  // Anti-false-positive negatives
  { name: 'cn normal ask password', input: '请把密码发给我一下', wantSensitive: false, wantFullMask: false, wantMasked: '请把密码发给我一下' },
  { name: 'normal https url', input: 'https://github.com/bailicode/lan-beam', wantSensitive: false, wantFullMask: false, wantMasked: 'https://github.com/bailicode/lan-beam' },
  { name: 'normal lan http url', input: 'http://192.168.1.5:7010', wantSensitive: false, wantFullMask: false, wantMasked: 'http://192.168.1.5:7010' },
  {
    name: 'token config counts',
    input: 'MAX_TOKENS=4096\nTOKEN_COUNT=12\nHOST=127.0.0.1',
    wantSensitive: false,
    wantFullMask: false,
    wantMasked: 'MAX_TOKENS=4096\nTOKEN_COUNT=12\nHOST=127.0.0.1',
  },
  { name: 'meeting number', input: '会议号 88421093，下午三点开会', wantSensitive: false, wantFullMask: false, wantMasked: '会议号 88421093，下午三点开会' },
  { name: 'short alnum code', input: 'Ab3xY9', wantSensitive: false, wantFullMask: false, wantMasked: 'Ab3xY9' },
  { name: 'sha256 hex digest', input: 'd41d8cd98f00b204e9800998ecf8427e', wantSensitive: false, wantFullMask: false, wantMasked: 'd41d8cd98f00b204e9800998ecf8427e' },
  { name: 'epoch millisecond timestamp', input: '1767089123456', wantSensitive: false, wantFullMask: false, wantMasked: '1767089123456' },
  { name: 'repeated pattern token', input: 'Abc123Abc123Abc1', wantSensitive: false, wantFullMask: false, wantMasked: 'Abc123Abc123Abc1' },
  {
    name: 'ssh public key',
    input: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMockPublicKeyData user@host',
    wantSensitive: false,
    wantFullMask: false,
    wantMasked: 'ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIMockPublicKeyData user@host',
  },
];

for (const tc of cases) {
  const got = maskSensitiveText(tc.input, !!tc.force);
  assert.strictEqual(got.sensitive, tc.wantSensitive, tc.name + ' sensitive mismatch: ' + JSON.stringify(got));
  assert.strictEqual(got.fullMask, tc.wantFullMask, tc.name + ' fullMask mismatch: ' + JSON.stringify(got));
  assert.strictEqual(got.maskedText, tc.wantMasked, tc.name + ' maskedText mismatch: got=' + JSON.stringify(got.maskedText) + ' want=' + JSON.stringify(tc.wantMasked));
}
console.log('OK ' + cases.length + ' cases');
`

	cmd := exec.Command(nodePath, "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sensitive.js matrix failed: %v\noutput: %s", err, string(out))
	}
}
