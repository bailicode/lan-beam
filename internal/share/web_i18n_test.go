package share

import (
	"encoding/json"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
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
		`id="hs-inbox-cleanup"`,
		`id="hs-inbox-max-mb"`,
		`id="hs-inbox-retain-days"`,
		`id="hs-inbox-cleanup-run"`,
		`id="hs-inbox-cleanup-open"`,
		`data-i18n="settings.inboxCleanup"`,
		`data-i18n="settings.inboxCleanupOpen"`,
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

// TestCountdownToastFloatingGuardrails prevents regressions where the shared
// countdown UI is placed back into the pane flex flow (shifting the message list),
// its countdown drifts outside the agreed 1.5–2.5s window, or desktop folder
// picking falls back to Chromium's native webkitdirectory upload prompt.
func TestCountdownToastFloatingGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)

	paneStart := strings.Index(indexHTML, `<section id="pane-stream"`)
	if paneStart < 0 {
		t.Fatal("index.html missing #pane-stream")
	}
	toastStart := strings.Index(indexHTML, `<div id="toast-container"`)
	if toastStart < 0 {
		t.Fatal("index.html missing #toast-container")
	}
	for _, obsolete := range []string{`id="clear-stream-bar"`, `id="clear-stream-toast"`} {
		if strings.Contains(indexHTML, obsolete) {
			t.Errorf("remove obsolete in-flow %s from index.html", obsolete)
		}
	}
	if strings.Contains(indexHTML[paneStart:toastStart], `id="countdown-toast"`) {
		t.Error("#countdown-toast must not live inside #pane-stream flex flow")
	}
	if idx := strings.Index(indexHTML, `id="countdown-toast"`); idx < toastStart {
		t.Errorf("#countdown-toast at offset %d must live inside fixed #toast-container (offset %d)", idx, toastStart)
	}
	for _, id := range []string{`id="countdown-toast"`, `id="countdown-cancel-btn"`, `id="countdown-track"`, `id="countdown-fill"`} {
		if !strings.Contains(indexHTML[toastStart:], id) {
			t.Errorf("index.html #toast-container missing %s", id)
		}
	}

	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)
	containerRe := regexp.MustCompile(`(?s)\.toast-container\s*\{([^}]*)\}`)
	cm := containerRe.FindStringSubmatch(css)
	if cm == nil || !strings.Contains(cm[1], "position: fixed") {
		t.Error("style.css .toast-container must remain position: fixed so the countdown toast never occupies workspace layout")
	}
	toastRe := regexp.MustCompile(`(?s)\.countdown-toast\s*\{([^}]*)\}`)
	tm := toastRe.FindStringSubmatch(css)
	if tm == nil || !strings.Contains(tm[1], "pointer-events: auto") {
		t.Error("style.css .countdown-toast must re-enable pointer-events: auto for the cancel button")
	}
	if tm != nil && strings.Contains(tm[1], "flex-shrink") {
		t.Error("style.css .countdown-toast must not use in-flow flex sizing")
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	msRe := regexp.MustCompile(`const COUNTDOWN_TOAST_MS\s*=\s*(\d+);`)
	msm := msRe.FindStringSubmatch(appJS)
	if msm == nil {
		t.Fatal("app.js missing COUNTDOWN_TOAST_MS")
	}
	ms, err := strconv.Atoi(msm[1])
	if err != nil {
		t.Fatalf("invalid COUNTDOWN_TOAST_MS %q: %v", msm[1], err)
	}
	if ms < 1500 || ms > 2500 {
		t.Errorf("COUNTDOWN_TOAST_MS = %dms, want reasonable 1500–2500ms window", ms)
	}
	for _, needle := range []string{
		`cancelAnimationFrame(state.countdownRaf)`,
		`function cancelCountdownToast()`,
		`if (state.countdownPhase === 'countdown') {`,
		`$('countdown-cancel-btn').addEventListener('click', cancelCountdownToast);`,
		`if (state.hostStatus && state.hostStatus.canPickFolder) {`,
		`apiFetch('/api/host/pick-folder'`,
		`body: JSON.stringify({ apply: false }),`,
		`apiFetch('/api/host/upload-folder'`,
		`$('btn-pick-folder').addEventListener('click', () => pickFolderForUpload('stream', $('btn-pick-folder')));`,
		`$('btn-dir-upload-folder').addEventListener('click', () => pickFolderForUpload('dir', $('btn-dir-upload-folder')));`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("app.js missing countdown/folder-upload guardrail %q", needle)
		}
	}
}

func TestEmbeddedWebUIInboxCleanupGuardrails(t *testing.T) {
	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	for _, needle := range []string{
		`inboxCleanupEnabled,`,
		`inboxMaxMB:`,
		`inboxRetainDays:`,
		`apiFetch('/api/host/inbox-cleanup')`,
		`apiFetch('/api/host/inbox-cleanup/run', {`,
		`body: JSON.stringify({ force: true }),`,
		`startCountdownToast({`,
		`triggerBtn: $('hs-inbox-cleanup-run'),`,
		`settings.inboxCleanupClearCountdown`,
		`settings.inboxCleanupClearing`,
		`toast.inboxCleanupClearDone`,
		`toast.inboxCleanupDeferred`,
		`apiFetch('/api/host/open-inbox', { method: 'POST' })`,
		`toast.invalidInboxCleanup`,
		`hs-inbox-cleanup-run`,
		`hs-inbox-cleanup-open`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("app.js missing inbox cleanup guardrail %q", needle)
		}
	}
	fnRe := regexp.MustCompile(`(?s)function setInboxCleanupInputsEnabled\(enabled\)\s*\{([^}]*)\}`)
	fm := fnRe.FindStringSubmatch(appJS)
	if fm == nil || !strings.Contains(fm[1], "'hs-inbox-max-mb', 'hs-inbox-retain-days'") || strings.Contains(fm[1], "hs-inbox-cleanup-run") {
		t.Error("hs-inbox-cleanup-run must stay enabled even when auto-clean policy is off")
	}
}

func TestEmbeddedWebUIInboxCleanupLayoutGuardrails(t *testing.T) {
	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)
	fieldsRe := regexp.MustCompile(`(?s)\.inbox-cleanup-fields\s*\{([^}]*)\}`)
	fm := fieldsRe.FindStringSubmatch(css)
	if fm == nil || !strings.Contains(fm[1], "grid-template-columns: repeat(2") {
		t.Error("style.css .inbox-cleanup-fields must keep two equal columns")
	}
	if !strings.Contains(css, ".inbox-cleanup-fields .field span {\n  white-space: nowrap;") {
		t.Error("style.css inbox cleanup field labels must stay single-line to align inputs")
	}
	actionsRe := regexp.MustCompile(`(?s)\.inbox-cleanup-actions\s*\{([^}]*)\}`)
	am := actionsRe.FindStringSubmatch(css)
	if am == nil || !strings.Contains(am[1], "display: flex") || !strings.Contains(am[1], "gap: 6px") {
		t.Error("style.css .inbox-cleanup-actions must place Open/Clean buttons side by side")
	}
}

func TestEmbeddedWebUINetworkGuardModalGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)
	for _, needle := range []string{
		`id="network-guard-modal"`,
		`id="ng-profile"`,
		`id="ng-reasons"`,
		`id="ng-signals"`,
		`id="ng-pin"`,
		`id="ng-random-btn"`,
		`id="ng-pin-toggle-btn"`,
		`id="ng-https"`,
		`id="ng-harden-btn"`,
		`id="ng-pin-only-btn"`,
		`id="ng-https-only-btn"`,
		`id="ng-dismiss-btn"`,
		`data-close-modal="network-guard-modal"`,
	} {
		if !strings.Contains(indexHTML, needle) {
			t.Errorf("embedded index.html missing network guard control %q", needle)
		}
	}
	// The guard modal must be hidden by default and live outside the remote-only panes.
	modalIdx := strings.Index(indexHTML, `id="network-guard-modal"`)
	if modalIdx < 0 {
		t.Fatalf("network guard modal not found")
	}
	if !strings.Contains(indexHTML[modalIdx:modalIdx+160], `hidden`) {
		t.Errorf("network guard modal must start hidden")
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	for _, needle := range []string{
		"/api/host/network",
		"/api/host/network/decision",
		"randomSixDigitPIN",
		"maybePromptNetworkGuard",
		"applyNetworkGuard",
		"network-guard-modal",
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("embedded app.js missing network guard wiring %q", needle)
		}
	}

	i18nBytes, err := webFS.ReadFile("web/i18n.js")
	if err != nil {
		t.Fatalf("read embedded i18n.js: %v", err)
	}
	zhBlock, jaBlock, enBlock, ok := sliceDictBlocks(string(i18nBytes))
	if !ok {
		t.Fatalf("failed to locate web/i18n.js dictionary blocks")
	}
	for _, key := range extractHTMLI18nKeys(indexHTML) {
		if !strings.HasPrefix(key, "netGuard.") {
			continue
		}
		needle := "'" + key + "':"
		if !strings.Contains(zhBlock, needle) || !strings.Contains(jaBlock, needle) || !strings.Contains(enBlock, needle) {
			t.Errorf("web/i18n.js missing netGuard key %q in one or more languages", key)
		}
	}
}

func TestEmbeddedWebUIHostPinAutoHideAndCopyGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	indexHTML := string(indexBytes)
	pinIdx := strings.Index(indexHTML, `id="host-pin-box"`)
	if pinIdx < 0 {
		t.Fatal("embedded index.html missing #host-pin-box")
	}
	pinEnd := pinIdx + 600
	if pinEnd > len(indexHTML) {
		pinEnd = len(indexHTML)
	}
	pinBoxHTML := indexHTML[pinIdx:pinEnd]
	for _, needle := range []string{
		`id="host-pin-value"`,
		`id="host-pin-toggle-btn"`,
		`id="host-pin-copy-btn"`,
		`data-i18n="common.copy"`,
		`class="host-pin-actions"`,
	} {
		if !strings.Contains(pinBoxHTML, needle) {
			t.Errorf("embedded index.html host pin box missing %q", needle)
		}
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	appJS := string(appBytes)
	for _, needle := range []string{
		`const HOST_PIN_REVEAL_MS = 10000;`,
		`hostPinHideTimer: null,`,
		`function clearHostPinTimer()`,
		`function hideHostPin()`,
		`function revealHostPinTemporarily()`,
		`}, HOST_PIN_REVEAL_MS);`,
		`if (st.pin !== state.hostPinValue) {`,
		`if (isHost && state.hostQrCollapsed) hideHostPin();`,
		`$('host-pin-toggle-btn').addEventListener('click', () => {`,
		`if (state.hostPinVisible) hideHostPin();`,
		`else revealHostPinTemporarily();`,
		`$('host-pin-copy-btn').addEventListener('click', async () => {`,
		`if (!await copyText(pin)) return;`,
	} {
		if !strings.Contains(appJS, needle) {
			t.Errorf("embedded app.js missing host pin auto-hide/copy guardrail %q", needle)
		}
	}
	if strings.Contains(appJS, `state.hostPinVisible = !state.hostPinVisible;`) {
		t.Error("embedded app.js must not toggle host PIN visibility without the 10s auto-hide timer")
	}

	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)
	boxRe := regexp.MustCompile(`(?s)\.host-pin-box\s*\{([^}]*)\}`)
	bm := boxRe.FindStringSubmatch(css)
	if bm == nil || !strings.Contains(bm[1], "flex-wrap: nowrap;") {
		t.Error("style.css .host-pin-box must keep label, PIN and actions on one line")
	}
	if !strings.Contains(css, ".host-pin-actions {") {
		t.Error("style.css must group host PIN toggle and copy buttons in .host-pin-actions")
	}

	i18nBytes, err := webFS.ReadFile("web/i18n.js")
	if err != nil {
		t.Fatalf("read embedded i18n.js: %v", err)
	}
	zhBlock, jaBlock, enBlock, ok := sliceDictBlocks(string(i18nBytes))
	if !ok {
		t.Fatalf("failed to locate web/i18n.js dictionary blocks")
	}
	for _, block := range []struct {
		lang string
		body string
	}{{"zh-CN", zhBlock}, {"ja", jaBlock}, {"en", enBlock}} {
		if !strings.Contains(block.body, `'common.copied':`) {
			t.Errorf("web/i18n.js missing common.copied in %s", block.lang)
		}
	}
}

func TestEmbeddedWebImageCopyAndIconDownloadGuardrails(t *testing.T) {
	htmlBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	html := string(htmlBytes)
	modalStart := strings.Index(html, `id="preview-modal"`)
	modalBody := strings.Index(html, `id="preview-body"`)
	if modalStart < 0 || modalBody <= modalStart {
		t.Fatal("embedded index.html missing preview modal header")
	}
	header := html[modalStart:modalBody]
	for _, needle := range []string{
		`id="preview-copy-image-btn"`,
		`data-i18n-title="common.copyImage"`,
		`data-thesvg-icon="copy"`,
		`id="preview-download-btn"`,
		`data-i18n-title="common.downloadTitle"`,
		`data-thesvg-icon="download"`,
	} {
		if !strings.Contains(header, needle) {
			t.Errorf("preview modal header missing %q", needle)
		}
	}
	if strings.Contains(header, `id="preview-download-btn" class="btn`) {
		t.Error("preview download must stay an icon button, not a text button")
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	app := string(appBytes)
	for _, needle := range []string{
		`async function copyImage(att) {`,
		`new ClipboardItem({ 'image/png': blob })`,
		`navigator.clipboard.write`,
		`t('toast.copiedImageLink')`,
		`$('preview-copy-image-btn').classList.toggle('hidden', att.kind !== 'image');`,
		`$('preview-copy-image-btn').addEventListener('click', () => {`,
		`className: 'icon-btn att-icon-btn'`,
		`createIcon('copy', 15)`,
		`createIcon('download', 15)`,
	} {
		if !strings.Contains(app, needle) {
			t.Errorf("embedded app.js missing image copy / icon download guardrail %q", needle)
		}
	}

	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)
	for _, needle := range []string{`.att-image-actions {`, `.att-icon-actions {`, `a.icon-btn { text-decoration: none; }`, `.preview-icon-btn`} {
		if !strings.Contains(css, needle) {
			t.Errorf("embedded style.css missing icon action style %q", needle)
		}
	}

	i18nBytes, err := webFS.ReadFile("web/i18n.js")
	if err != nil {
		t.Fatalf("read embedded i18n.js: %v", err)
	}
	zhBlock, jaBlock, enBlock, ok := sliceDictBlocks(string(i18nBytes))
	if !ok {
		t.Fatal("failed to locate web/i18n.js dictionary blocks")
	}
	for _, block := range []struct {
		lang string
		body string
	}{{"zh-CN", zhBlock}, {"ja", jaBlock}, {"en", enBlock}} {
		for _, key := range []string{"common.copyImage", "common.downloadTitle", "toast.copiedImage", "toast.copiedImageLink"} {
			if !strings.Contains(block.body, "'"+key+"':") {
				t.Errorf("web/i18n.js missing %s in %s", key, block.lang)
			}
		}
	}

	nodePath, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed; skipping Node-backed image copy checks")
	}
	fnStart := strings.Index(app, "async function copyImage(att) {")
	fnEnd := strings.Index(app, "\n  function isHostPausedError")
	if fnStart < 0 || fnEnd <= fnStart {
		t.Fatal("embedded app.js copyImage function not found")
	}
	harness := `const assert = require('assert');
const src = ` + strconv.Quote(app[fnStart:fnEnd]) + `;
function makeEnv(opts) {
  const copied = { texts: [], blobs: [], toasts: [] };
  const t = (k) => k;
  const toast = (msg, type) => copied.toasts.push([msg, type]);
  const copyText = async (text, okMsg) => { copied.texts.push(text); copied.toasts.push([okMsg, 'success']); return true; };
  const downloadURL = (rel, inline) => '/api/download?path=' + encodeURIComponent(rel) + (inline ? '&inline=1' : '');
  const BlobStub = function(type) { this.type = type; };
  const fetch = async () => ({ ok: true, status: 200, blob: async () => new BlobStub(opts.blobType || 'image/png') });
  const ClipboardItem = function(items) { this.items = items; };
  const navigator = { clipboard: { write: async (items) => {
    if (opts.writeThrows) throw new Error('denied');
    copied.blobs.push(items[0].items['image/png']);
  } } };
  const window = { isSecureContext: opts.secure !== false, location: { href: 'http://127.0.0.1:7010/' } };
  const document = { createElement: () => ({ getContext: () => ({ drawImage() {} }), toBlob: (cb) => cb(new BlobStub('image/png')) }) };
  function URLStub(u, base) { return { href: new URL(u, base).href }; }
  URLStub.createObjectURL = () => 'blob:stub';
  URLStub.revokeObjectURL = () => {};
  const ImageStub = function() {
    Object.defineProperty(this, 'naturalWidth', { value: 10 });
    Object.defineProperty(this, 'naturalHeight', { value: 10 });
    setTimeout(() => this.onload(), 0);
  };
  const copyImage = new Function(
    't', 'toast', 'copyText', 'downloadURL', 'window', 'navigator', 'ClipboardItem', 'fetch', 'URL', 'Image', 'document',
    src + '; return copyImage;'
  )(t, toast, copyText, downloadURL, window, navigator, ClipboardItem, fetch, URLStub, ImageStub, document);
  return { copyImage, copied };
}
(async () => {
  const att = { relPath: 'chat/a.png', name: 'a.png' };
  const link = 'http://127.0.0.1:7010/api/download?path=chat%2Fa.png&inline=1';
  let env = makeEnv({ secure: true, blobType: 'image/png' });
  await env.copyImage(att);
  assert.strictEqual(env.copied.blobs.length, 1, 'PNG must be written to clipboard');
  assert.strictEqual(env.copied.blobs[0].type, 'image/png');
  assert.deepStrictEqual(env.copied.toasts, [['toast.copiedImage', 'success']]);

  env = makeEnv({ secure: true, blobType: 'image/jpeg' });
  await env.copyImage(att);
  assert.strictEqual(env.copied.blobs.length, 1, 'JPEG must be normalized to PNG');
  assert.strictEqual(env.copied.blobs[0].type, 'image/png');

  env = makeEnv({ secure: false });
  await env.copyImage(att);
  assert.strictEqual(env.copied.blobs.length, 0, 'non-secure context must not call clipboard image API');
  assert.strictEqual(env.copied.texts[0], link);
  assert.deepStrictEqual(env.copied.toasts, [['toast.copiedImageLink', 'success']]);

  env = makeEnv({ secure: true, writeThrows: true });
  await env.copyImage(att);
  assert.strictEqual(env.copied.texts[0], link, 'clipboard denial must fall back to image link');
  assert.deepStrictEqual(env.copied.toasts, [['toast.copiedImageLink', 'success']]);
})().catch((e) => { console.error(e); process.exit(1); });
`
	cmd := exec.Command(nodePath, "-e", harness)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("Node-backed copyImage behavior check failed: %v\n%s", err, out)
	}
}

// TestEmbeddedWebUISettingsRelayoutGuardrails prevents regressions to the
// compact, low-typing service settings layout: flat language tiles, random PIN
// by default with optional manual entry, short numeric/path inputs, two-tier
// disclosure, and a pinned footer.
func TestEmbeddedWebUISettingsRelayoutGuardrails(t *testing.T) {
	indexBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read embedded index.html: %v", err)
	}
	html := string(indexBytes)
	modalStart := strings.Index(html, `id="host-settings-modal"`)
	modalEnd := strings.Index(html, `id="network-guard-modal"`)
	if modalStart < 0 || modalEnd <= modalStart {
		t.Fatal("embedded index.html missing host settings modal boundaries")
	}
	modal := html[modalStart:modalEnd]

	for _, needle := range []string{
		`id="cfg-language"`,
		`name="cfg-language"`,
		`id="hs-pin-preview"`,
		`id="hs-pin-random-btn"`,
		`id="hs-pin-manual-btn"`,
		`id="hs-pin-random-back-btn"`,
		`id="hs-pin-enable-btn"`,
		`id="hs-pin" type="password"`,
		`id="hs-pin-toggle-btn"`,
		`id="hs-more-details"`,
		`id="hs-port-default"`,
		`class="hs-num-input"`,
		`class="hs-path-input"`,
		`class="switch-row"`,
		`host-settings-footer`,
		`form="host-settings-form"`,
	} {
		if !strings.Contains(modal, needle) {
			t.Errorf("host settings modal missing compact-layout control %q", needle)
		}
	}
	if strings.Contains(modal, `<select id="cfg-language"`) {
		t.Error("language selector must stay flat tiles, not a dropdown")
	}
	if strings.Contains(modal, `<select`) {
		t.Error("host settings modal must not reintroduce any dropdown")
	}
	if strings.Contains(modal, `id="hs-port" type="number" required />`) {
		t.Error("port input must use the compact .hs-num-input class")
	}

	cssBytes, err := webFS.ReadFile("web/style.css")
	if err != nil {
		t.Fatalf("read embedded style.css: %v", err)
	}
	css := string(cssBytes)
	for _, needle := range []string{
		`.settings-panel {`,
		`.hs-pin-preview-box {`,
		`.switch-row {`,
		`.more-details summary {`,
		`.host-settings-footer {`,
		`.hs-num-input {`,
		`width: 78px;`,
	} {
		if !strings.Contains(css, needle) {
			t.Errorf("style.css missing settings relayout rule %q", needle)
		}
	}

	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read embedded app.js: %v", err)
	}
	app := string(appBytes)
	for _, needle := range []string{
		`function renderHostSettingsPin()`,
		`function setHostSettingsPinMode(manual)`,
		`function randomizeHostSettingsPin()`,
		`randomSixDigitPIN()`,
		`cryptoObj.getRandomValues(buf)`,
		`$('hs-more-details').open = true;`,
	} {
		if !strings.Contains(app, needle) {
			t.Errorf("app.js missing random-PIN / compact-layout wiring %q", needle)
		}
	}
}
