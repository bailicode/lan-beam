package share

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/bailicode/lan-beam/internal/i18n"
)

func extractHTMLI18nKeys(html string) []string {
	re := regexp.MustCompile(`data-i18n(?:-(?:title|placeholder|aria-label|alt))?="([^"]+)"`)
	matches := re.FindAllStringSubmatch(html, -1)
	seen := make(map[string]struct{}, len(matches))
	keys := make([]string, 0, len(matches))
	for _, m := range matches {
		k := strings.TrimSpace(m[1])
		if k == "" {
			continue
		}
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

func extractJSI18nKeys(js string) []string {
	re := regexp.MustCompile(`\bt\(\s*'([a-zA-Z0-9_.-]+)'`)
	matches := re.FindAllStringSubmatch(js, -1)
	seen := make(map[string]struct{}, len(matches))
	keys := make([]string, 0, len(matches))
	for _, m := range matches {
		k := strings.TrimSpace(m[1])
		if k == "" {
			continue
		}
		if _, ok := seen[k]; !ok {
			seen[k] = struct{}{}
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return keys
}

func sliceDictBlocks(js string) (zhBlock, jaBlock, enBlock string, ok bool) {
	dictsIdx := strings.Index(js, "const DICTS = {")
	if dictsIdx < 0 {
		return "", "", "", false
	}
	sub := js[dictsIdx:]
	zhIdx := strings.Index(sub, "'zh-CN': {")
	jaIdx := strings.Index(sub, "\n    ja: {")
	enIdx := strings.Index(sub, "\n    en: {")
	if zhIdx < 0 || jaIdx < 0 || enIdx < 0 || !(zhIdx < jaIdx && jaIdx < enIdx) {
		return "", "", "", false
	}
	endIdx := strings.Index(sub[enIdx:], "\n  };")
	if endIdx < 0 {
		return "", "", "", false
	}
	return sub[zhIdx:jaIdx], sub[jaIdx:enIdx], sub[enIdx : enIdx+endIdx], true
}

func TestEmbeddedWebI18nGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)

	i18nIdx := strings.Index(indexHTML, `<script src="i18n.js"></script>`)
	sensIdx := strings.Index(indexHTML, `<script src="sensitive.js"></script>`)
	rtcIdx := strings.Index(indexHTML, `<script src="webrtc.js"></script>`)
	appIdx := strings.Index(indexHTML, `<script src="app.js"></script>`)
	if i18nIdx < 0 || sensIdx < 0 || rtcIdx < 0 || appIdx < 0 {
		t.Fatalf("missing script tags in index.html (i18n=%d sensitive=%d webrtc=%d app=%d)", i18nIdx, sensIdx, rtcIdx, appIdx)
	}
	if !(i18nIdx < sensIdx && sensIdx < rtcIdx && rtcIdx < appIdx) {
		t.Fatalf("script load order must be i18n.js -> sensitive.js -> webrtc.js -> app.js (got %d, %d, %d, %d)", i18nIdx, sensIdx, rtcIdx, appIdx)
	}

	for _, needle := range []string{
		`id="lang-btn"`,
		`id="lang-popover"`,
		`id="auth-lang-btn"`,
		`id="paused-lang-btn"`,
		`id="cfg-language"`,
		`value="zh-CN"`,
		`value="ja"`,
		`value="en"`,
		`Enter 发送`,
		`Shift+Enter 换行`,
		`LanBeam · 局域网快传`,
		`data-i18n="update.titleDefault"`,
		`data-i18n="p2p.title"`,
		`data-i18n="settings.https"`,
		`data-i18n="settings.autoUpdate"`,
		`data-i18n="hostQr.httpsEnabled"`,
		`data-i18n="qr.httpsEnabled"`,
	} {
		if !strings.Contains(indexHTML, needle) {
			t.Errorf("embedded index.html missing %q", needle)
		}
	}

	i18nBytes, err := webFS.ReadFile("web/i18n.js")
	if err != nil {
		t.Fatalf("read embedded i18n.js: %v", err)
	}
	i18nJS := string(i18nBytes)
	zhBlock, jaBlock, enBlock, ok := sliceDictBlocks(i18nJS)
	if !ok {
		t.Fatalf("failed to locate zh-CN/ja/en dictionary blocks in web/i18n.js")
	}

	htmlKeys := extractHTMLI18nKeys(indexHTML)
	if len(htmlKeys) < 115 {
		t.Fatalf("expected at least 115 data-i18n* keys in index.html, got %d", len(htmlKeys))
	}
	for _, key := range htmlKeys {
		needle := "'" + key + "':"
		if !strings.Contains(zhBlock, needle) {
			t.Errorf("web/i18n.js zh-CN dict missing HTML key %q", key)
		}
		if !strings.Contains(jaBlock, needle) {
			t.Errorf("web/i18n.js ja dict missing HTML key %q", key)
		}
		if !strings.Contains(enBlock, needle) {
			t.Errorf("web/i18n.js en dict missing HTML key %q", key)
		}
	}

	rtcBytes, err := webFS.ReadFile("web/webrtc.js")
	if err != nil {
		t.Fatalf("read embedded webrtc.js: %v", err)
	}
	rtcJS := string(rtcBytes)
	if !strings.Contains(rtcJS, "LanBeamI18n") {
		t.Errorf("embedded webrtc.js missing LanBeamI18n wiring")
	}
	rtcKeys := extractJSI18nKeys(rtcJS)
	if len(rtcKeys) < 18 {
		t.Fatalf("expected at least 18 t('...') keys in webrtc.js, got %d", len(rtcKeys))
	}
	for _, key := range rtcKeys {
		needle := "'" + key + "':"
		if !strings.Contains(zhBlock, needle) {
			t.Errorf("web/i18n.js zh-CN dict missing webrtc.js key %q", key)
		}
		if !strings.Contains(jaBlock, needle) {
			t.Errorf("web/i18n.js ja dict missing webrtc.js key %q", key)
		}
		if !strings.Contains(enBlock, needle) {
			t.Errorf("web/i18n.js en dict missing webrtc.js key %q", key)
		}
	}
	cjkRe := regexp.MustCompile(`[\x{4e00}-\x{9fa5}]`)
	if cjkRe.MatchString(rtcJS) {
		t.Errorf("embedded webrtc.js still contains hardcoded CJK text")
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	for _, needle := range []string{
		`LanBeamI18n`,
		`err.code === 'DIR_PAUSED'`,
		`HOST_PAUSED`,
		`INVALID_PIN`,
		`READ_ONLY`,
		`DELETE_DISABLED`,
		`/api/host/language`,
		`setLanguage`,
		`formatFirewallReason`,
		`t('files.root')`,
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
		`Hiragino Kaku Gothic ProN`,
		`Yu Gothic UI`,
		`Meiryo`,
		`:lang(ja)`,
		`#peers-btn, #qr-btn, #theme-btn, #about-btn, #logout-btn { flex-shrink: 0; }`,
		`#lang-btn { flex-shrink: 0; }`,
		`.lang-popover`,
		`.overlay-lang-btn`,
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("embedded style.css missing %q", needle)
		}
	}
}

func TestWebI18nDictionariesAndHelpersWithNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping Node-backed web i18n checks")
	}

	script := `
const assert = require('assert');
const fs = require('fs');
const vm = require('vm');
const i18n = require('./web/i18n.js');

assert.deepStrictEqual(i18n.SUPPORTED, ['zh-CN', 'ja', 'en']);
assert.strictEqual(i18n.STORAGE_KEY, 'lanbeam_lang');

const langs = ['zh-CN', 'ja', 'en'];
const baseKeys = Object.keys(i18n.DICTS['zh-CN']).sort();
assert.ok(baseKeys.length >= 280, 'expected >= 280 i18n keys, got ' + baseKeys.length);

const placeholderRe = /\{([a-zA-Z0-9_]+)\}/g;
function extractPlaceholders(str) {
  const set = new Set();
  let m;
  placeholderRe.lastIndex = 0;
  while ((m = placeholderRe.exec(str)) !== null) set.add(m[1]);
  return Array.from(set).sort();
}

for (const lang of langs) {
  const dict = i18n.DICTS[lang];
  assert.ok(dict && typeof dict === 'object', 'missing dict for ' + lang);
  const keys = Object.keys(dict).sort();
  const missing = baseKeys.filter((k) => !Object.prototype.hasOwnProperty.call(dict, k));
  const extra = keys.filter((k) => !Object.prototype.hasOwnProperty.call(i18n.DICTS['zh-CN'], k));
  assert.deepStrictEqual(missing, [], lang + ' missing keys: ' + missing.join(', '));
  assert.deepStrictEqual(extra, [], lang + ' extra keys: ' + extra.join(', '));

  for (const key of baseKeys) {
    const val = dict[key];
    assert.strictEqual(typeof val, 'string', lang + '.' + key + ' must be string');
    assert.ok(val.trim().length > 0, lang + '.' + key + ' must not be empty');
    const basePh = extractPlaceholders(i18n.DICTS['zh-CN'][key]);
    const gotPh = extractPlaceholders(val);
    assert.deepStrictEqual(gotPh, basePh, 'placeholder mismatch for ' + lang + '.' + key);
  }
}

// Every data-i18n* attribute in index.html must exist in all dicts.
const html = fs.readFileSync('./web/index.html', 'utf8');
const htmlKeyRe = /data-i18n(?:-(?:title|placeholder|aria-label|alt))?="([^"]+)"/g;
let hm;
const htmlKeys = new Set();
while ((hm = htmlKeyRe.exec(html)) !== null) htmlKeys.add(hm[1]);
assert.ok(htmlKeys.size >= 115, 'expected >= 115 HTML i18n keys, got ' + htmlKeys.size);
for (const k of htmlKeys) {
  for (const lang of langs) {
    assert.ok(Object.prototype.hasOwnProperty.call(i18n.DICTS[lang], k), 'missing HTML key ' + k + ' in ' + lang);
  }
}

// Every static t('...') key in app.js must exist in all dicts.
const appJs = fs.readFileSync('./web/app.js', 'utf8');
new vm.Script(appJs, { filename: 'app.js' });
const appKeyRe = /\bt\(\s*'([a-zA-Z0-9_.-]+)'/g;
let am;
const appKeys = new Set();
while ((am = appKeyRe.exec(appJs)) !== null) appKeys.add(am[1]);
assert.ok(appKeys.size >= 130, 'expected >= 130 app.js i18n keys, got ' + appKeys.size);
for (const k of appKeys) {
  for (const lang of langs) {
    assert.ok(Object.prototype.hasOwnProperty.call(i18n.DICTS[lang], k), 'missing app.js key ' + k + ' in ' + lang);
  }
}

// Every static t('...') key in webrtc.js must exist in all dicts, valid syntax, no CJK, no shadowing of t.
const rtcJs = fs.readFileSync('./web/webrtc.js', 'utf8');
new vm.Script(rtcJs, { filename: 'webrtc.js' });
assert.strictEqual(/[\u4e00-\u9fa5]/.test(rtcJs), false, 'webrtc.js must not contain hardcoded CJK strings');
assert.strictEqual(/\bvar\s+t\b/.test(rtcJs), false, 'webrtc.js must not shadow i18n helper t with var t');
assert.strictEqual(/\bfunction\s+\w+\([^)]*\bt\b/.test(rtcJs), false, 'webrtc.js must not shadow i18n helper t in parameters');
const rtcKeyRe = /\bt\(\s*'([a-zA-Z0-9_.-]+)'/g;
let rm;
const rtcKeys = new Set();
while ((rm = rtcKeyRe.exec(rtcJs)) !== null) rtcKeys.add(rm[1]);
assert.ok(rtcKeys.size >= 18, 'expected >= 18 webrtc.js i18n keys, got ' + rtcKeys.size);
for (const k of rtcKeys) {
  for (const lang of langs) {
    assert.ok(Object.prototype.hasOwnProperty.call(i18n.DICTS[lang], k), 'missing webrtc.js key ' + k + ' in ' + lang);
  }
}

// Verify webrtc.js works standalone (graceful fallback) AND localized via globalThis.LanBeamI18n.
const rtcMod = require('./web/webrtc.js');
delete globalThis.LanBeamI18n;
{
  const mgr = rtcMod.createRTCManager({
    getClientId: () => 'me',
    sendSignal: () => Promise.resolve(),
  });
  mgr.handleSignal({ from: 'p0', to: 'me', type: 'bye' });
  const s0 = mgr.getSession('p0');
  assert.strictEqual(s0.status, 'closed');
  assert.strictEqual(s0.errorKey, 'p2p.err.peerDisconnected');
  assert.strictEqual(s0.error, 'p2p.err.peerDisconnected');
}
globalThis.LanBeamI18n = i18n;
try {
  const mgr = rtcMod.createRTCManager({
    getClientId: () => 'me',
    sendSignal: () => Promise.resolve(),
  });
  i18n.setLang('zh-CN');
  mgr.handleSignal({ from: 'p1', to: 'me', type: 'bye', fromName: 'Phone' });
  const s1 = mgr.getSession('p1');
  assert.strictEqual(s1.errorKey, 'p2p.err.peerDisconnected');
  assert.strictEqual(s1.error, '对方已断开直连');

  i18n.setLang('ja');
  mgr.handleSignal({ from: 'p2', to: 'me', type: 'reject', fromName: 'iPad' });
  const s2 = mgr.getSession('p2');
  assert.strictEqual(s2.errorKey, 'p2p.err.peerRejected');
  assert.strictEqual(s2.error, '相手が直接接続の招待を拒否しました');
  assert.strictEqual(i18n.t(s1.errorKey), '相手が直接接続を切断しました');

  i18n.setLang('en');
  mgr.disconnect('p2');
  assert.strictEqual(s2.errorKey, 'p2p.err.disconnected');
  assert.strictEqual(s2.error, 'Disconnected P2P direct link');
  assert.strictEqual(i18n.t(s1.errorKey), 'Peer disconnected direct link');
} finally {
  delete globalThis.LanBeamI18n;
}

// normalizeLang
assert.strictEqual(i18n.normalizeLang('zh'), 'zh-CN');
assert.strictEqual(i18n.normalizeLang('zh-CN'), 'zh-CN');
assert.strictEqual(i18n.normalizeLang('zh_TW'), 'zh-CN');
assert.strictEqual(i18n.normalizeLang('zh-Hans'), 'zh-CN');
assert.strictEqual(i18n.normalizeLang('ja'), 'ja');
assert.strictEqual(i18n.normalizeLang('ja-JP'), 'ja');
assert.strictEqual(i18n.normalizeLang('jp'), 'ja');
assert.strictEqual(i18n.normalizeLang('jp_JP'), 'ja');
assert.strictEqual(i18n.normalizeLang('en'), 'en');
assert.strictEqual(i18n.normalizeLang('en-US'), 'en');
assert.strictEqual(i18n.normalizeLang('en_GB'), 'en');
assert.strictEqual(i18n.normalizeLang('fr-FR'), '');
assert.strictEqual(i18n.normalizeLang(''), '');

// detectBrowserLang
assert.strictEqual(i18n.detectBrowserLang({ languages: ['fr-FR', 'ja-JP', 'en-US'], language: 'fr-FR' }), 'ja');
assert.strictEqual(i18n.detectBrowserLang({ languages: ['de-DE'], language: 'de-DE' }), 'en');
assert.strictEqual(i18n.detectBrowserLang({ language: 'zh-HK' }), 'zh-CN');

// isDefaultTitle
for (const dt of ['', 'LanBeam · 局域网快传', 'LanBeam · LAN 高速共有', 'LanBeam · LAN Fast Share', '百里工具箱-共享']) {
  assert.strictEqual(i18n.isDefaultTitle(dt), true, 'expected default title: ' + dt);
}
assert.strictEqual(i18n.isDefaultTitle('My Studio Share'), false);

// resolveInitialLang: Host prefers serverLang; Remote ignores serverLang
assert.strictEqual(i18n.resolveInitialLang({ hostMode: true, serverLang: 'ja', savedLang: 'en', browserLang: 'zh-CN' }), 'ja');
assert.strictEqual(i18n.resolveInitialLang({ hostMode: false, serverLang: 'ja', savedLang: 'en', browserLang: 'zh-CN' }), 'en');
assert.strictEqual(i18n.resolveInitialLang({ hostMode: false, serverLang: 'ja', savedLang: '', browserLang: 'zh-CN' }), 'zh-CN');
assert.strictEqual(i18n.resolveInitialLang({ hostMode: false, serverLang: 'zh-CN', savedLang: '', browserLang: 'fr-FR' }), 'en');

// t() interpolation and language switching
i18n.setLang('zh-CN');
assert.strictEqual(i18n.t('files.stats', { dirs: 2, files: 5 }), '2 文件夹 · 5 文件');
assert.strictEqual(i18n.t('files.statsOneDir', { dirs: 1, files: 4 }), '1 文件夹 · 4 文件');
assert.strictEqual(i18n.t('files.statsOneFile', { dirs: 2, files: 1 }), '2 文件夹 · 1 文件');
assert.strictEqual(i18n.t('files.statsOneDirOneFile', { dirs: 1, files: 1 }), '1 文件夹 · 1 文件');
i18n.setLang('ja');
assert.strictEqual(i18n.t('files.stats', { dirs: 2, files: 5 }), '2 フォルダ · 5 ファイル');
assert.strictEqual(i18n.t('files.statsOneDir', { dirs: 1, files: 4 }), '1 フォルダ · 4 ファイル');
assert.strictEqual(i18n.t('files.statsOneFile', { dirs: 2, files: 1 }), '2 フォルダ · 1 ファイル');
assert.strictEqual(i18n.t('files.statsOneDirOneFile', { dirs: 1, files: 1 }), '1 フォルダ · 1 ファイル');
assert.strictEqual(i18n.t('access.toastDownload', { peer: 'iPhone', target: 'a.zip' }), 'iPhone が a.zip をダウンロードしました');
i18n.setLang('en');
assert.strictEqual(i18n.t('files.stats', { dirs: 2, files: 5 }), '2 folders · 5 files');
assert.strictEqual(i18n.t('files.statsOneDir', { dirs: 1, files: 4 }), '1 folder · 4 files');
assert.strictEqual(i18n.t('files.statsOneFile', { dirs: 2, files: 1 }), '2 folders · 1 file');
assert.strictEqual(i18n.t('files.statsOneDirOneFile', { dirs: 1, files: 1 }), '1 folder · 1 file');
assert.strictEqual(i18n.t('unknown.key.xyz'), 'unknown.key.xyz');

// formatDirStats behavior in app.js
const fmtMatch = appJs.match(/function formatDirStats\(totalDirs, totalFiles\) \{[\s\S]*?\n  \}/);
assert.ok(fmtMatch, 'expected formatDirStats helper in app.js');
const formatDirStats = new Function('t', fmtMatch[0] + '\nreturn formatDirStats;')((k, p) => i18n.t(k, p));
i18n.setLang('en');
assert.strictEqual(formatDirStats(1, 4), '1 folder · 4 files');
assert.strictEqual(formatDirStats(2, 1), '2 folders · 1 file');
assert.strictEqual(formatDirStats(1, 1), '1 folder · 1 file');
assert.strictEqual(formatDirStats(0, 0), '0 folders · 0 files');
i18n.setLang('zh-CN');
assert.strictEqual(formatDirStats(1, 4), '1 文件夹 · 4 文件');
i18n.setLang('ja');
assert.strictEqual(formatDirStats(1, 4), '1 フォルダ · 4 ファイル');

console.log('OK keys=' + baseKeys.length + ' html=' + htmlKeys.size + ' app=' + appKeys.size + ' rtc=' + rtcKeys.size);
`

	cmd := exec.Command(nodePath, "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("web i18n Node checks failed: %v\noutput: %s", err, string(out))
	}
}

func TestSensitiveJSJapaneseDetectionWithNode(t *testing.T) {
	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping Node-backed Japanese sensitive.js check")
	}

	script := `
const assert = require('assert');
const { MASK_TOKEN, maskSensitiveText } = require('./web/sensitive.js');

const cases = [
  { name: 'ja fullwidth colon password', input: 'パスワード：Abc@123456', wantSensitive: true, wantMasked: 'パスワード：' + MASK_TOKEN },
  { name: 'ja ascii colon passcode', input: 'パスコード: 998877', wantSensitive: true, wantMasked: 'パスコード: ' + MASK_TOKEN },
  { name: 'ja equals pin', input: '暗証番号=884422', wantSensitive: true, wantMasked: '暗証番号=' + MASK_TOKEN },
  { name: 'ja token', input: 'トークン：tok_live_abc12345', wantSensitive: true, wantMasked: 'トークン：' + MASK_TOKEN },
  { name: 'ja secret', input: 'シークレット: mySec_9876', wantSensitive: true, wantMasked: 'シークレット: ' + MASK_TOKEN },
  { name: 'ja access key', input: 'アクセスキー: AK9988776655', wantSensitive: true, wantMasked: 'アクセスキー: ' + MASK_TOKEN },
  { name: 'ja auth code', input: '認証コード：482910', wantSensitive: true, wantMasked: '認証コード：' + MASK_TOKEN },
  { name: 'ja private key', input: '秘密鍵: priv_key_123456', wantSensitive: true, wantMasked: '秘密鍵: ' + MASK_TOKEN },
  { name: 'ja api key', input: 'APIキー：key_99887766', wantSensitive: true, wantMasked: 'APIキー：' + MASK_TOKEN },
  { name: 'ja wifi no colon', input: 'WiFiパスワードは MyWifi8888', wantSensitive: true, wantMasked: 'WiFiパスワードは ' + MASK_TOKEN },
  { name: 'ja pin no colon', input: '暗証番号は 8899', wantSensitive: true, wantMasked: '暗証番号は ' + MASK_TOKEN },
  { name: 'ja json password', input: '{"ユーザー":"taro","パスワード":"secretJa99"}', wantSensitive: true, wantMasked: '{"ユーザー":"taro","パスワード":"' + MASK_TOKEN + '"}' },
  { name: 'ja multi kv', input: 'ID：admin パスワード：Root@2026', wantSensitive: true, wantMasked: 'ID：admin パスワード：' + MASK_TOKEN },

  // Anti-false-positive negatives
  { name: 'ja ask password', input: 'パスワードを教えてください', wantSensitive: false, wantMasked: 'パスワードを教えてください' },
  { name: 'ja forgot password', input: 'パスワードは忘れました', wantSensitive: false, wantMasked: 'パスワードは忘れました' },
  { name: 'ja meta screen', input: 'パスワード設定画面: /settings', wantSensitive: false, wantMasked: 'パスワード設定画面: /settings' },
  { name: 'ja placeholder unset', input: '暗証番号：未設定', wantSensitive: false, wantMasked: '暗証番号：未設定' },
  { name: 'ja placeholder none', input: 'パスワード：なし', wantSensitive: false, wantMasked: 'パスワード：なし' },
];

for (const tc of cases) {
  const got = maskSensitiveText(tc.input, false);
  assert.strictEqual(got.sensitive, tc.wantSensitive, tc.name + ' sensitive mismatch: ' + JSON.stringify(got));
  assert.strictEqual(got.maskedText, tc.wantMasked, tc.name + ' maskedText mismatch: got=' + JSON.stringify(got.maskedText) + ' want=' + JSON.stringify(tc.wantMasked));
}
console.log('OK ja-sensitive ' + cases.length + ' cases');
`

	cmd := exec.Command(nodePath, "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Japanese sensitive.js checks failed: %v\noutput: %s", err, string(out))
	}
}

func TestDefaultHostPausedMessagesCoverAllLocales(t *testing.T) {
	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)

	re := regexp.MustCompile(`const DEFAULT_HOST_PAUSED_MESSAGES = new Set\(\[[\s\S]*?\]\);`)
	block := re.FindString(appJS)
	if block == "" {
		t.Fatalf("failed to locate DEFAULT_HOST_PAUSED_MESSAGES in web/app.js")
	}

	keys := []string{
		"server.msg.host_paused",
		"server.msg.host_resumed",
		"server.paused.desc",
	}
	expected := make([]string, 0, len(i18n.Supported)*len(keys))
	for _, lang := range i18n.Supported {
		for _, key := range keys {
			msg := i18n.T(lang, key)
			if msg == "" || msg == key {
				t.Fatalf("missing catalog string for (%s, %s)", lang, key)
			}
			expected = append(expected, msg)
			if !strings.Contains(block, "'"+msg+"'") && !strings.Contains(block, `"`+msg+`"`) {
				t.Errorf("web/app.js DEFAULT_HOST_PAUSED_MESSAGES missing (%s, %s) = %q", lang, key, msg)
			}
		}
	}

	nodePath, err := exec.LookPath("node")
	if err != nil {
		return
	}
	expectedJSON, err := json.Marshal(expected)
	if err != nil {
		t.Fatalf("marshal expected paused messages: %v", err)
	}
	script := `
const assert = require('assert');
const fs = require('fs');
const appJs = fs.readFileSync('./web/app.js', 'utf8');
const m = appJs.match(/const DEFAULT_HOST_PAUSED_MESSAGES = (new Set\(\[[\s\S]*?\]\));/);
assert.ok(m, 'DEFAULT_HOST_PAUSED_MESSAGES Set not found in app.js');
const set = new Function('return ' + m[1] + ';')();
const expected = ` + string(expectedJSON) + `;
for (const msg of expected) {
  assert.strictEqual(set.has(msg), true, 'DEFAULT_HOST_PAUSED_MESSAGES missing: ' + msg);
}
assert.strictEqual(set.has('Custom maintenance notice'), false, 'custom pause message must not be treated as default');
`
	cmd := exec.Command(nodePath, "-e", script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Node DEFAULT_HOST_PAUSED_MESSAGES check failed: %v\noutput: %s", err, string(out))
	}
}
