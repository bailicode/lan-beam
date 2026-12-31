package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/bailicode/lan-beam/internal/desktop"
	"github.com/bailicode/lan-beam/internal/i18n"
	"github.com/bailicode/lan-beam/internal/share"
)

func TestParseCLIArgsDefaults(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.opts.RootDir != "." {
		t.Fatalf("RootDir = %q, want .", cfg.opts.RootDir)
	}
	if cfg.opts.Port != 7010 {
		t.Fatalf("Port = %d, want 7010", cfg.opts.Port)
	}
	if cfg.opts.Host != share.DefaultHost {
		t.Fatalf("Host = %q, want %q", cfg.opts.Host, share.DefaultHost)
	}
	if cfg.opts.InboxDir != "received" {
		t.Fatalf("InboxDir = %q, want received", cfg.opts.InboxDir)
	}
}

func TestParseCLIArgsFlagsAfterPositional(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"./docs", "-p", "7005", "--readonly", "--pin", "1234", "-d"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.opts.RootDir != "./docs" || cfg.opts.Port != 7005 || !cfg.opts.ReadOnly || cfg.opts.PIN != "1234" || !cfg.opts.Debug {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
}

func TestParseCLIArgsFlagsBeforePositional(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"--port=7009", "--allow-firewall", "--no-qr", "./docs"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.opts.RootDir != "./docs" || cfg.opts.Port != 7009 || !cfg.allowFirewall || !cfg.opts.NoQR {
		t.Fatalf("unexpected parsed config: %+v", cfg)
	}
}

func TestParseCLIArgsVersionAndMultipleDirs(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"-v"}, &buf)
	if err != nil || !cfg.showVersion {
		t.Fatalf("expected showVersion=true, got %+v err=%v", cfg, err)
	}
	if _, err := parseCLIArgs([]string{"dir1", "dir2"}, &buf); err == nil {
		t.Fatal("expected error when passing more than one directory")
	}
}

func TestParseCLIArgsDesktopFlags(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"--cli", "--tray", "--no-single-instance", "-p", "7100", "./share"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.cliMode || !cfg.startInTray || !cfg.noSingleInstance {
		t.Fatalf("expected desktop flags set, got %+v", cfg)
	}
	if !cfg.explicit["port"] || !cfg.hasRootArg || cfg.opts.Port != 7100 || cfg.opts.RootDir != "./share" {
		t.Fatalf("unexpected explicit tracking: %+v", cfg)
	}
}

func TestParseAndMergePauseDirPreference(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"--pause-dir"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.opts.DirPaused || !cfg.explicit["pause-dir"] {
		t.Fatalf("expected --pause-dir parsed and marked explicit, got %+v", cfg)
	}

	// No root arg inherits prefs.DirPaused.
	cfgNoArg, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatal(err)
	}
	optsNoArg := mergeDesktopPrefs(cfgNoArg, desktop.Preferences{DirPaused: true})
	if !optsNoArg.DirPaused {
		t.Fatal("expected mergeDesktopPrefs to restore DirPaused when no root arg is given")
	}

	// Explicit root arg does not inherit prefs.DirPaused unless --pause-dir is passed.
	cfgWithArg, err := parseCLIArgs([]string{"./share"}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	optsWithArg := mergeDesktopPrefs(cfgWithArg, desktop.Preferences{DirPaused: true})
	if optsWithArg.DirPaused {
		t.Fatal("expected explicit root arg to not inherit prefs.DirPaused")
	}

	// Explicit root arg with --pause-dir enables DirPaused.
	cfgWithArgAndFlag, err := parseCLIArgs([]string{"--pause-dir", "./share"}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	optsWithArgAndFlag := mergeDesktopPrefs(cfgWithArgAndFlag, desktop.Preferences{DirPaused: false})
	if !optsWithArgAndFlag.DirPaused {
		t.Fatal("expected explicit --pause-dir to enable DirPaused")
	}
}

func TestMergeDesktopPrefsUpgradesLegacyTitle(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatal(err)
	}
	legacy := mergeDesktopPrefs(cfg, desktop.Preferences{Title: "百里工具箱-共享"})
	if legacy.Title != "" {
		t.Fatalf("expected legacy default title to be cleared for upgrade, got %q", legacy.Title)
	}
	custom := mergeDesktopPrefs(cfg, desktop.Preferences{Title: "Team Share"})
	if custom.Title != "Team Share" {
		t.Fatalf("expected custom title preserved, got %q", custom.Title)
	}
}

func TestParseCLIArgsPortableAndVersion(t *testing.T) {
	if appName != "LanBeam" {
		t.Fatalf("appName = %q, want LanBeam", appName)
	}
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"--portable", "./share"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.portable {
		t.Fatalf("expected cfg.portable=true, got %+v", cfg)
	}
	if !cfg.hasRootArg || cfg.opts.RootDir != "./share" {
		t.Fatalf("expected --portable not to consume positional dir, got %+v", cfg)
	}
	if !cfg.explicit["portable"] {
		t.Fatalf("expected explicit[portable]=true")
	}
}

func TestMergeDesktopPrefsTrayIdleSettings(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatal(err)
	}

	// Empty / legacy prefs keep auto-pause enabled and normalize minutes to default 10.
	legacyOpts := mergeDesktopPrefs(cfg, desktop.Preferences{})
	if legacyOpts.TrayIdleAutoPauseDisabled {
		t.Fatal("expected legacy prefs to keep tray idle auto-pause enabled")
	}
	if legacyOpts.TrayIdleMinutes != 0 {
		t.Fatalf("expected TrayIdleMinutes=0 before Normalize, got %d", legacyOpts.TrayIdleMinutes)
	}

	// Valid disabled + custom minutes merge accurately.
	customOpts := mergeDesktopPrefs(cfg, desktop.Preferences{
		TrayIdleAutoPauseDisabled: true,
		TrayIdleMinutes:           30,
	})
	if !customOpts.TrayIdleAutoPauseDisabled || customOpts.TrayIdleMinutes != 30 {
		t.Fatalf("unexpected custom tray idle merge: %+v", customOpts)
	}

	// Corrupted out-of-range minutes are ignored safely so startup falls back to default 10.
	for _, bad := range []int{-1, 9999} {
		opts := mergeDesktopPrefs(cfg, desktop.Preferences{TrayIdleMinutes: bad})
		if opts.TrayIdleMinutes != 0 {
			t.Fatalf("expected out-of-range minutes %d ignored, got %d", bad, opts.TrayIdleMinutes)
		}
	}
}

func TestMergeDesktopPrefsMigratesLegacyPort7000(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatal(err)
	}

	// Legacy v1 config (ConfigVersion < 2) with retired default port 7000 migrates to 7010.
	legacy := mergeDesktopPrefs(cfg, desktop.Preferences{Port: desktop.LegacyDefaultPort})
	if legacy.Port != share.DefaultPort {
		t.Fatalf("expected legacy port 7000 migrated to %d, got %d", share.DefaultPort, legacy.Port)
	}

	// Legacy v1 config with an explicit custom port (e.g. 7055) keeps the user's port.
	customLegacy := mergeDesktopPrefs(cfg, desktop.Preferences{Port: 7055})
	if customLegacy.Port != 7055 {
		t.Fatalf("expected custom legacy port 7055 preserved, got %d", customLegacy.Port)
	}

	// v2 config where the user intentionally chose 7000 keeps 7000.
	v2Intentional := mergeDesktopPrefs(cfg, desktop.Preferences{
		ConfigVersion: desktop.CurrentConfigVersion,
		Port:          desktop.LegacyDefaultPort,
	})
	if v2Intentional.Port != desktop.LegacyDefaultPort {
		t.Fatalf("expected v2 intentional port %d preserved, got %d", desktop.LegacyDefaultPort, v2Intentional.Port)
	}
}

func TestParseCLIArgsNoDeelevateFlag(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs([]string{"--no-deelevate", "./share"}, &buf)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.noDeelevate {
		t.Fatalf("expected cfg.noDeelevate=true, got %+v", cfg)
	}
	if !cfg.hasRootArg || cfg.opts.RootDir != "./share" {
		t.Fatalf("expected --no-deelevate not to consume positional dir, got %+v", cfg)
	}
}

func TestParseCLIArgsLangFlagAndLocalizedHelp(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantLang string
		wantExp  bool
	}{
		{"zh-CN", []string{"--lang", "zh-CN"}, i18n.LangZH, true},
		{"ja", []string{"--lang", "ja"}, i18n.LangJA, true},
		{"en", []string{"--lang", "en"}, i18n.LangEN, true},
		{"equals ja", []string{"--lang=ja"}, i18n.LangJA, true},
		{"single dash alias", []string{"-lang=zh_CN"}, i18n.LangZH, true},
		{"auto resets to empty", []string{"--lang", "auto"}, "", true},
		{"omitted defaults empty", nil, "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var buf bytes.Buffer
			cfg, err := parseCLIArgs(tc.args, &buf)
			if err != nil {
				t.Fatalf("parseCLIArgs(%v) error: %v", tc.args, err)
			}
			if cfg.opts.Language != tc.wantLang {
				t.Fatalf("Language = %q, want %q", cfg.opts.Language, tc.wantLang)
			}
			if cfg.explicit["lang"] != tc.wantExp {
				t.Fatalf("explicit[lang] = %v, want %v", cfg.explicit["lang"], tc.wantExp)
			}
		})
	}

	helpCases := []struct {
		name         string
		args         []string
		osLang       string
		wantTokens   []string
		forbidTokens []string
	}{
		{
			name:         "zh-CN --help",
			args:         []string{"--lang", "zh-CN", "--help"},
			osLang:       "en",
			wantTokens:   []string{"用法:", "示例:", "选项:", "界面与 CLI 显示语言", "启用局域网 HTTPS 加密传输", "自定义 TLS 证书路径", "自定义 TLS 私钥路径"},
			forbidTokens: []string{"Usage:", "使い方:", "Enable LAN HTTPS encryption"},
		},
		{
			name:         "ja -h",
			args:         []string{"--lang", "ja", "-h"},
			osLang:       "en",
			wantTokens:   []string{"使い方:", "使用例:", "オプション:", "UI・CLI の表示言語", "LAN HTTPS 暗号化通信を有効化", "カスタム TLS 証明書ファイルのパス", "カスタム TLS 秘密鍵ファイルのパス"},
			forbidTokens: []string{"Usage:", "用法:", "启用局域网 HTTPS 加密传输"},
		},
		{
			name:         "en --lang=en --help",
			args:         []string{"--lang=en", "--help"},
			osLang:       "zh-CN",
			wantTokens:   []string{"Usage:", "Examples:", "Options:", "UI and CLI display language", "Enable LAN HTTPS encryption", "Path to custom TLS certificate", "Path to custom TLS private key"},
			forbidTokens: []string{"用法:", "使い方:", "启用局域网 HTTPS 加密传输"},
		},
		{
			name:         "auto follows OS lang",
			args:         []string{"--lang", "auto", "--help"},
			osLang:       "ja",
			wantTokens:   []string{"使い方:", "オプション:"},
			forbidTokens: []string{"Usage:", "用法:"},
		},
	}

	for _, tc := range helpCases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("LANBEAM_LANG", tc.osLang)
			var buf bytes.Buffer
			cfg, err := parseCLIArgs(tc.args, &buf)
			if err != nil {
				t.Fatalf("parseCLIArgs(%v) error: %v", tc.args, err)
			}
			if !cfg.showHelp {
				t.Fatalf("expected showHelp=true for %v", tc.args)
			}
			out := buf.String()
			for _, tok := range tc.wantTokens {
				if !strings.Contains(out, tok) {
					t.Errorf("help output for %v missing %q:\n%s", tc.args, tok, out)
				}
			}
			for _, tok := range tc.forbidTokens {
				if strings.Contains(out, tok) {
					t.Errorf("help output for %v unexpectedly contained %q:\n%s", tc.args, tok, out)
				}
			}
		})
	}
}

func TestReorderAndParseLangWithPositional(t *testing.T) {
	gotBefore := reorderFlagsAndPositional([]string{"--lang", "ja", "./dir"})
	wantBefore := []string{"--lang", "ja", "./dir"}
	if !reflect.DeepEqual(gotBefore, wantBefore) {
		t.Fatalf("reorderFlagsAndPositional(before) = %v, want %v", gotBefore, wantBefore)
	}

	gotAfter := reorderFlagsAndPositional([]string{"./dir", "--lang", "en"})
	wantAfter := []string{"--lang", "en", "./dir"}
	if !reflect.DeepEqual(gotAfter, wantAfter) {
		t.Fatalf("reorderFlagsAndPositional(after) = %v, want %v", gotAfter, wantAfter)
	}

	var buf bytes.Buffer
	cfg1, err := parseCLIArgs([]string{"--lang", "ja", "./dir"}, &buf)
	if err != nil {
		t.Fatalf("parseCLIArgs(--lang ja ./dir) error: %v", err)
	}
	if cfg1.opts.Language != i18n.LangJA || cfg1.opts.RootDir != "./dir" || !cfg1.hasRootArg {
		t.Fatalf("unexpected cfg1: %+v", cfg1)
	}

	cfg2, err := parseCLIArgs([]string{"./dir", "--lang", "en"}, &buf)
	if err != nil {
		t.Fatalf("parseCLIArgs(./dir --lang en) error: %v", err)
	}
	if cfg2.opts.Language != i18n.LangEN || cfg2.opts.RootDir != "./dir" || !cfg2.hasRootArg {
		t.Fatalf("unexpected cfg2: %+v", cfg2)
	}

	// Pre-scan stops at "--" so "--lang" after "--" is treated as a positional path.
	cfgStop, err := parseCLIArgs([]string{"--", "--lang"}, &buf)
	if err != nil {
		t.Fatalf("parseCLIArgs(-- --lang) error: %v", err)
	}
	if cfgStop.opts.RootDir != "--lang" || cfgStop.opts.Language != "" {
		t.Fatalf("expected -- to stop flag/prescan parsing, got %+v", cfgStop)
	}
}

func TestParseCLIArgsInvalidLang(t *testing.T) {
	t.Setenv("LANBEAM_LANG", "en")

	badCases := [][]string{
		{"--lang", "xx"},
		{"--lang=xx"},
		{"-lang", "fr-FR"},
		{"--lang", "xx", "--help"},
		{"--lang"},
	}
	for _, args := range badCases {
		var buf bytes.Buffer
		if _, err := parseCLIArgs(args, &buf); err == nil {
			t.Errorf("parseCLIArgs(%v) expected error, got nil", args)
		}
	}
}

func TestMergeDesktopPrefsLanguagePriority(t *testing.T) {
	t.Setenv("LANBEAM_LANG", "ja")

	// 1. Neither CLI nor prefs sets language -> OS auto-detect ("ja").
	var buf bytes.Buffer
	cfgNone, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatal(err)
	}
	optsOS := mergeDesktopPrefs(cfgNone, desktop.Preferences{})
	if optsOS.Language != i18n.LangJA {
		t.Fatalf("OS fallback Language = %q, want %q", optsOS.Language, i18n.LangJA)
	}

	// 2. prefs.Language overrides OS auto-detect when CLI --lang is absent.
	optsPrefs := mergeDesktopPrefs(cfgNone, desktop.Preferences{Language: "en-US"})
	if optsPrefs.Language != i18n.LangEN {
		t.Fatalf("prefs Language = %q, want %q", optsPrefs.Language, i18n.LangEN)
	}

	// 3. Explicit CLI --lang overrides both prefs.Language and OS auto-detect.
	cfgCLI, err := parseCLIArgs([]string{"--lang", "zh-CN"}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	optsCLI := mergeDesktopPrefs(cfgCLI, desktop.Preferences{Language: "en"})
	if optsCLI.Language != i18n.LangZH {
		t.Fatalf("CLI Language = %q, want %q", optsCLI.Language, i18n.LangZH)
	}

	// 4. Explicit CLI --lang auto overrides prefs.Language and resolves via OS auto-detect.
	cfgAuto, err := parseCLIArgs([]string{"--lang", "auto"}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	optsAuto := mergeDesktopPrefs(cfgAuto, desktop.Preferences{Language: "zh-CN"})
	if optsAuto.Language != i18n.LangJA {
		t.Fatalf("CLI --lang auto Language = %q, want OS %q", optsAuto.Language, i18n.LangJA)
	}
}

func TestPrintBannerLocalizationAndTitleResolution(t *testing.T) {
	urls := []share.AddressInfo{
		{URL: "http://192.168.1.10:7010", IP: "192.168.1.10", Interface: "Wi-Fi", Primary: true},
	}

	var bufJA bytes.Buffer
	printBanner(&bufJA, share.Options{
		RootDir:  "/tmp/share",
		InboxDir: "received",
		Language: i18n.LangJA,
		Title:    i18n.DefaultTitleZH, // built-in default should localize to ja
		Version:  "1.2.0",
	}, 7010, urls, []string{"192.168.1.10:7010"}, true)
	outJA := bufJA.String()
	for _, want := range []string{i18n.DefaultTitleJA, "共有フォルダ", "推奨", "ローカル", "curl 使用例:"} {
		if !strings.Contains(outJA, want) {
			t.Errorf("ja banner missing %q:\n%s", want, outJA)
		}
	}

	var bufEN bytes.Buffer
	printBanner(&bufEN, share.Options{
		RootDir:  "/tmp/share",
		InboxDir: "",
		Language: i18n.LangEN,
		Title:    "Studio Drop", // custom title stays verbatim
		Version:  "1.2.0",
		ReadOnly: true,
		PIN:      "1234",
	}, 7010, urls, []string{"192.168.1.10:7010"}, true)
	outEN := bufEN.String()
	for _, want := range []string{"Studio Drop", "Shared Dir", "Read-only", "PIN protected", "Recommended", "Localhost", "curl examples:"} {
		if !strings.Contains(outEN, want) {
			t.Errorf("en banner missing %q:\n%s", want, outEN)
		}
	}
}

func TestPrintBannerHTTPSModeLocalization(t *testing.T) {
	urls := []share.AddressInfo{
		{URL: "https://192.168.1.10:7010", IP: "192.168.1.10", Interface: "Wi-Fi", Primary: true},
	}

	cases := []struct {
		lang       string
		wantTag    string
		forbidTags []string
	}{
		{i18n.LangZH, "HTTPS 加密", []string{"HTTPS 暗号化", "HTTPS Encrypted"}},
		{i18n.LangJA, "HTTPS 暗号化", []string{"HTTPS 加密", "HTTPS Encrypted"}},
		{i18n.LangEN, "HTTPS Encrypted", []string{"HTTPS 加密", "HTTPS 暗号化"}},
	}

	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			var buf bytes.Buffer
			printBanner(&buf, share.Options{
				RootDir:  "/tmp/share",
				InboxDir: "received",
				Language: tc.lang,
				HTTPS:    true,
				Version:  "0.1.0-pre.2",
			}, 7010, urls, []string{"192.168.1.10:7010"}, true)
			out := buf.String()
			for _, want := range []string{tc.wantTag, "https://127.0.0.1:7010", "curl -k"} {
				if !strings.Contains(out, want) {
					t.Errorf("HTTPS banner for %s missing %q:\n%s", tc.lang, want, out)
				}
			}
			for _, forbid := range tc.forbidTags {
				if strings.Contains(out, forbid) {
					t.Errorf("HTTPS banner for %s unexpectedly contained %q:\n%s", tc.lang, forbid, out)
				}
			}
		})
	}
}

func TestParseCLIArgsAndMergeHTTPSPrefs(t *testing.T) {
	var buf bytes.Buffer
	dir := t.TempDir()
	cfg, err := parseCLIArgs([]string{"--https", "--tls-cert", "a.crt", "--tls-key", "a.key", dir}, &buf)
	if err != nil {
		t.Fatalf("parseCLIArgs https: %v", err)
	}
	if !cfg.opts.HTTPS || cfg.opts.TLSCertFile != "a.crt" || cfg.opts.TLSKeyFile != "a.key" || cfg.opts.RootDir != dir {
		t.Fatalf("unexpected https cli cfg: %+v", cfg.opts)
	}

	cfg2, err := parseCLIArgs([]string{dir}, &buf)
	if err != nil {
		t.Fatalf("parseCLIArgs base: %v", err)
	}
	merged := mergeDesktopPrefs(cfg2, desktop.Preferences{HTTPS: true, TLSCertFile: "b.crt", TLSKeyFile: "b.key"})
	if !merged.HTTPS || merged.TLSCertFile != "b.crt" || merged.TLSKeyFile != "b.key" {
		t.Fatalf("expected https prefs merged, got %+v", merged)
	}
}

func TestMergeDesktopPrefsAutoUpdateSettings(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatal(err)
	}
	merged := mergeDesktopPrefs(cfg, desktop.Preferences{
		AutoUpdateDisabled:    true,
		SkippedUpdateVersion:  "2.0.0",
		LastUpdateCheckAt:     1700001234,
		UpdateCheckDay:        "2026-12-24",
		UpdateCheckCountToday: 2,
	})
	if !merged.AutoUpdateDisabled || merged.SkippedUpdateVersion != "2.0.0" || merged.LastUpdateCheckAt != 1700001234 || merged.UpdateCheckDay != "2026-12-24" || merged.UpdateCheckCountToday != 2 {
		t.Fatalf("unexpected auto-update merge: %+v", merged)
	}
}

// TestDesktopDefaultNoDirShare guards that desktop startup shares no directory
// by default (including upgrades from configs that stored a personal rootDir),
// while explicit opt-in or a positional directory argument still works.
func TestDesktopDefaultNoDirShare(t *testing.T) {
	var buf bytes.Buffer
	dataDir := t.TempDir()
	picked := t.TempDir()

	cfg, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatal(err)
	}
	// Legacy config with personal rootDir but no explicit dirShared opt-in.
	opts := mergeDesktopPrefsWithStorage(cfg, desktop.Preferences{RootDir: picked}, dataDir)
	if !opts.NoDirShare || opts.RootDir != dataDir || opts.StorageRoot != dataDir {
		t.Fatalf("default desktop opts = {NoDirShare:%v RootDir:%q StorageRoot:%q}, want private %q and no dir share",
			opts.NoDirShare, opts.RootDir, opts.StorageRoot, dataDir)
	}

	// Once the user opts in, the chosen directory is shared.
	optsShared := mergeDesktopPrefsWithStorage(cfg, desktop.Preferences{RootDir: picked, DirShared: true}, dataDir)
	if optsShared.NoDirShare || optsShared.RootDir != picked || optsShared.StorageRoot != dataDir {
		t.Fatalf("opted-in opts = {NoDirShare:%v RootDir:%q StorageRoot:%q}, want %q shared",
			optsShared.NoDirShare, optsShared.RootDir, optsShared.StorageRoot, picked)
	}

	// Explicit positional directory argument shares it immediately.
	cfgArg, err := parseCLIArgs([]string{picked}, &buf)
	if err != nil {
		t.Fatal(err)
	}
	optsArg := mergeDesktopPrefsWithStorage(cfgArg, desktop.Preferences{DirShared: false}, dataDir)
	if optsArg.NoDirShare || optsArg.RootDir != picked || optsArg.StorageRoot != dataDir {
		t.Fatalf("explicit arg opts = {NoDirShare:%v RootDir:%q StorageRoot:%q}, want %q shared",
			optsArg.NoDirShare, optsArg.RootDir, optsArg.StorageRoot, picked)
	}

	// Preferences round-trip preserves the opt-in state.
	prefs := desktop.PreferencesFromOptions(optsShared)
	if !prefs.DirShared || prefs.RootDir != picked {
		t.Fatalf("PreferencesFromOptions = %+v, want DirShared=true RootDir=%q", prefs, picked)
	}
}

func TestMergeDesktopPrefsInboxCleanupSettings(t *testing.T) {
	var buf bytes.Buffer
	cfg, err := parseCLIArgs(nil, &buf)
	if err != nil {
		t.Fatal(err)
	}
	merged := mergeDesktopPrefs(cfg, desktop.Preferences{
		InboxCleanupDisabled: true,
		InboxMaxMB:           2048,
		InboxRetainDays:      14,
	})
	if !merged.InboxCleanupDisabled || merged.InboxMaxMB != 2048 || merged.InboxRetainDays != 14 {
		t.Fatalf("unexpected inbox cleanup merge: %+v", merged)
	}
	clamped := mergeDesktopPrefs(cfg, desktop.Preferences{InboxMaxMB: 1, InboxRetainDays: 999})
	if clamped.InboxMaxMB != 0 || clamped.InboxRetainDays != 0 {
		t.Fatalf("out-of-range preferences should fall back to defaults: %+v", clamped)
	}
}

func TestMergeDesktopPrefsNetworkDecisions(t *testing.T) {
	cfg := cliConfig{opts: share.Options{Host: "lan", Port: share.DefaultPort}}
	prefs := desktop.Preferences{
		NetworkDecisions: map[string]string{
			"0123456789abcdef": "dismissed",
			"bad":              "hardened",
		},
	}
	opts := mergeDesktopPrefs(cfg, prefs)
	if len(opts.NetworkDecisions) != 1 || opts.NetworkDecisions["0123456789abcdef"] != "dismissed" {
		t.Fatalf("network decisions not merged/sanitized: %+v", opts.NetworkDecisions)
	}
}

func TestCLIHelpSubcommandAndConsoleAttachOrder(t *testing.T) {
	allFlags := []string{
		"-port", "-p", "-host", "-inbox", "-pin", "-readonly", "-pause-dir",
		"-allow-delete", "-persist", "-show-ip", "-https", "-tls-cert", "-tls-key",
		"-title", "-lang", "-open", "-no-qr", "-allow-firewall", "-cli", "-tray",
		"-portable", "-no-deelevate", "-no-single-instance", "-debug", "-d",
		"-version", "-v", "-help", "-h",
	}
	for _, args := range [][]string{
		{"-h"},
		{"--help"},
		{"help"},
		{"HELP", "--lang", "en"},
		{"help", "--lang", "ja"},
		{"-h", "--lang", "en"},
	} {
		var buf bytes.Buffer
		cfg, err := parseCLIArgs(args, &buf)
		if err != nil {
			t.Fatalf("parseCLIArgs(%v) error: %v", args, err)
		}
		if !cfg.showHelp {
			t.Fatalf("parseCLIArgs(%v) showHelp=false, want true", args)
		}
		out := buf.String()
		for _, flagName := range allFlags {
			if !strings.Contains(out, flagName) {
				t.Errorf("help output for %v missing flag %q", args, flagName)
			}
		}
		if !strings.Contains(out, "[dir]") {
			t.Errorf("help output for %v missing positional [dir] explanation", args)
		}
		if !strings.Contains(out, "https://github.com/bailicode/lan-beam") {
			t.Errorf("help output for %v missing GitHub project URL", args)
		}
	}

	// Windows GUI exe must attach to the parent console before writing help/errors.
	mainGo, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	src := string(mainGo)
	fnStart := strings.Index(src, "func main() {")
	if fnStart < 0 {
		t.Fatal("main.go missing func main()")
	}
	body := src[fnStart:]
	attach := strings.Index(body, "desktop.EnsureConsoleForCLI()")
	parse := strings.Index(body, "parseCLIArgs(")
	if attach < 0 || parse < 0 || attach >= parse {
		t.Fatalf("desktop.EnsureConsoleForCLI() must run before parseCLIArgs in main() (attach=%d parse=%d)", attach, parse)
	}
	if !strings.Contains(body, "wantsConsole(os.Args[1:])") {
		t.Fatal("main() must only allocate a console for CLI/help/version args")
	}
	for _, rel := range []string{"internal/desktop/console_windows.go", "internal/desktop/console_other.go"} {
		raw, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		if !strings.Contains(string(raw), "func EnsureConsoleForCLI()") {
			t.Fatalf("%s must define EnsureConsoleForCLI() so main.go cross-compiles on all platforms", rel)
		}
	}
}

func TestLandingCloudflarePagesDeploymentGuardrails(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(data)
	}

	// GitHub Pages deployment stays enabled alongside Cloudflare Pages.
	pages := read(filepath.Join(".github", "workflows", "pages.yml"))
	for _, needle := range []string{"actions/upload-pages-artifact@v4", "actions/deploy-pages@v5"} {
		if !strings.Contains(pages, needle) {
			t.Errorf("GitHub Pages workflow must remain intact and contain %q", needle)
		}
	}

	cf := read(filepath.Join(".github", "workflows", "cloudflare-pages.yml"))
	for _, needle := range []string{
		"cloudflare/wrangler-action@v4",
		"CLOUDFLARE_API_TOKEN",
		"CLOUDFLARE_ACCOUNT_ID",
		"--project-name=lanbeam",
		"pages deploy ./landing",
		"workflow_dispatch",
		"lanbeam.bailicode.com",
	} {
		if !strings.Contains(cf, needle) {
			t.Errorf("Cloudflare Pages workflow missing %q", needle)
		}
	}

	for _, rel := range []string{
		"landing/landing.config.json",
		"landing/site.config.js",
		"README.md",
		"README.en.md",
		"README.ja.md",
		"CHANGELOG.md",
	} {
		if strings.Contains(read(rel), "http://lanbeam.bailicode.com/") {
			t.Errorf("%s still contains insecure http://lanbeam.bailicode.com/", rel)
		}
	}
	for _, rel := range []string{"landing/landing.config.json", "landing/site.config.js"} {
		content := read(rel)
		for _, needle := range []string{
			"https://lanbeam.bailicode.com/",
			`"enablePages": true`,
			`"enableCloudflarePages": true`,
			`"customDomain": "lanbeam.bailicode.com"`,
			`"cloudflareWorkflowName": "cloudflare-pages.yml"`,
		} {
			if !strings.Contains(content, needle) {
				t.Errorf("%s missing %q", rel, needle)
			}
		}
	}
}

func TestCIWorkflowsAvoidBlockingMacOSGate(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(data)
	}
	jobBlock := func(workflow, job string) string {
		t.Helper()
		lines := strings.Split(workflow, "\n")
		header := "  " + job + ":"
		start := -1
		for i, line := range lines {
			if line == header {
				start = i
				break
			}
		}
		if start < 0 {
			t.Fatalf("job %q not found", job)
		}
		end := len(lines)
		for i := start + 1; i < len(lines); i++ {
			line := lines[i]
			if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") && strings.HasSuffix(strings.TrimSpace(line), ":") {
				end = i
				break
			}
		}
		return strings.Join(lines[start:end], "\n")
	}

	// CI 门禁不得再调度 macOS hosted runner：GitHub 容量受限时整条 CI 会被拖红
	// （run 52726241510 的 Gate check (macos-15-intel) 排队 15 分钟仍未分配到 runner）。
	// darwin 由 Linux 侧交叉 go vet 与 scripts/build.sh all 交叉编译 + file 架构断言覆盖。
	ci := read(filepath.Join(".github", "workflows", "ci.yml"))
	if strings.Contains(ci, "macos-") || strings.Contains(ci, "inputs.macos_runner") {
		t.Error("ci.yml must not schedule macOS hosted runners; darwin is covered by cross-platform go vet and cross-build")
	}
	for _, needle := range []string{
		"os: [ubuntu-latest, windows-latest]",
		"windows/amd64 windows/arm64 darwin/amd64 darwin/arm64 linux/amd64 linux/arm64",
		`["output/darwin-amd64/LanBeam"]="Mach-O 64-bit x86_64"`,
		`["output/darwin-arm64/LanBeam"]="Mach-O 64-bit arm64"`,
	} {
		if !strings.Contains(ci, needle) {
			t.Errorf("ci.yml missing darwin coverage guard %q", needle)
		}
	}

	// Release 的 gate 同样不得包含 macOS；仅打包 DMG/ZIP 的 build-macos 允许使用可覆盖的 macOS runner。
	release := read(filepath.Join(".github", "workflows", "release.yml"))
	gate := jobBlock(release, "gate")
	if strings.Contains(gate, "macos") {
		t.Error("release.yml gate job must not schedule macOS hosted runners")
	}
	if !strings.Contains(gate, "os: [ubuntu-latest, windows-latest]") {
		t.Error("release.yml gate matrix must stay ubuntu-latest + windows-latest")
	}
	buildMacOS := jobBlock(release, "build-macos")
	for _, needle := range []string{
		"runs-on: ${{ inputs.macos_runner || 'macos-15-intel' }}",
		"scripts/release/package-macos.sh",
	} {
		if !strings.Contains(buildMacOS, needle) {
			t.Errorf("release.yml build-macos missing %q", needle)
		}
	}

	// macOS runner 长期抢不到资源时不得阻塞发版：publish 只依赖 Windows + Linux，
	// macos-watchdog 在 10 分钟内仍排队则取消 run 跳过 macOS，attach-macos 仅在构建成功后补挂产物。
	publish := jobBlock(release, "publish")
	if !strings.Contains(publish, "needs: [prepare, build-windows, build-linux]") {
		t.Error("release.yml publish must depend only on prepare, build-windows and build-linux")
	}
	if strings.Contains(publish, "build-macos") {
		t.Error("release.yml publish must not depend on or reference build-macos")
	}
	attachMacOS := jobBlock(release, "attach-macos")
	for _, needle := range []string{
		"needs: [prepare, publish, build-macos]",
		"needs.build-macos.result == 'success'",
		`gh release upload "$TAG" dist/LanBeam-${VERSION}-darwin-*`,
	} {
		if !strings.Contains(attachMacOS, needle) {
			t.Errorf("release.yml attach-macos missing %q", needle)
		}
	}
	watchdog := jobBlock(release, "macos-watchdog")
	for _, needle := range []string{
		"needs: [prepare, gate]",
		"MAX_WAIT_SECONDS: '600'",
		"actions: write",
		"actions/runs/${RUN_ID}/cancel",
	} {
		if !strings.Contains(watchdog, needle) {
			t.Errorf("release.yml macos-watchdog missing %q", needle)
		}
	}
}

// Landing 顶部导航栏预算护栏：/baili-fix
// 根因：日语导航标签比英文更长，旧版 header 在 1180px 容器内无法容纳标题 + 导航 + 工具区，
// flex 溢出把右侧工具组（检索/语言/主题/GitHub/X）挤出容器并裁切，造成与 en 的偏移。
// 本护栏按 site.config.js 各语言真实导航文案 + styles.css 当前尺寸做保守宽度估算，
// 覆盖宽屏与 1024/1120/1199 三档压缩视口；一旦样式放宽或新增更长文案导致溢出即红灯。
func TestLandingHeaderFitsAllLanguagesGuardrail(t *testing.T) {
	read := func(rel string) string {
		t.Helper()
		data, err := os.ReadFile(rel)
		if err != nil {
			t.Fatalf("read %s: %v", rel, err)
		}
		return string(data)
	}

	raw := strings.TrimSpace(read("landing/site.config.js"))
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start < 0 || end <= start {
		t.Fatal("landing/site.config.js: cannot locate SITE object")
	}
	var site struct {
		Sections []struct {
			NavLabel string `json:"navLabel"`
			Title    string `json:"title"`
		} `json:"sections"`
		I18n      map[string]map[string]string `json:"i18n"`
		Languages []string                     `json:"languages"`
	}
	if err := json.Unmarshal([]byte(raw[start:end+1]), &site); err != nil {
		t.Fatalf("parse landing/site.config.js: %v", err)
	}
	if len(site.Sections) == 0 || len(site.Languages) == 0 {
		t.Fatal("landing/site.config.js: missing sections or languages")
	}

	css := read(filepath.Join("landing", "styles.css"))

	rule := func(src, selector string) map[string]string {
		t.Helper()
		re := regexp.MustCompile(`(?m)^[ \t]*` + regexp.QuoteMeta(selector) + `[ \t]*\{([^{}]*)\}`)
		m := re.FindStringSubmatch(src)
		if m == nil {
			t.Fatalf("landing/styles.css: rule %q not found", selector)
		}
		out := map[string]string{}
		for _, part := range strings.Split(m[1], ";") {
			kv := strings.SplitN(part, ":", 2)
			if len(kv) != 2 {
				continue
			}
			out[strings.TrimSpace(kv[0])] = strings.TrimSpace(kv[1])
		}
		return out
	}
	mediaBlock := func(maxWidth int) string {
		t.Helper()
		needle := "@media (max-width: " + strconv.Itoa(maxWidth) + "px)"
		idx := strings.Index(css, needle)
		if idx < 0 {
			t.Fatalf("landing/styles.css: missing %s block", needle)
		}
		open := strings.Index(css[idx:], "{")
		if open < 0 {
			t.Fatalf("landing/styles.css: %s block missing opening brace", needle)
		}
		open += idx
		depth := 0
		for i := open; i < len(css); i++ {
			switch css[i] {
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return css[open+1 : i]
				}
			}
		}
		t.Fatalf("landing/styles.css: %s block unterminated", needle)
		return ""
	}
	px := func(v string) float64 {
		t.Helper()
		n, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSpace(v), "px"), 64)
		if err != nil {
			t.Fatalf("parse px %q: %v", v, err)
		}
		return n
	}
	remPx := func(v string) float64 {
		t.Helper()
		v = strings.TrimSpace(v)
		if strings.HasSuffix(v, "rem") {
			n, err := strconv.ParseFloat(strings.TrimSuffix(v, "rem"), 64)
			if err != nil {
				t.Fatalf("parse rem %q: %v", v, err)
			}
			return n * 16
		}
		return px(v)
	}
	padX := func(v string) float64 {
		t.Helper()
		fields := strings.Fields(strings.TrimSpace(v))
		switch len(fields) {
		case 1:
			if fields[0] == "0" {
				return 0
			}
			return 2 * px(fields[0])
		case 2:
			return 2 * px(fields[1])
		case 4:
			return px(fields[1]) + px(fields[3])
		default:
			t.Fatalf("unsupported padding shorthand %q", v)
			return 0
		}
	}
	// 保守字宽模型（em）：CJK/假名/全角按 1em，大写 0.72em，小写 0.56em，数字 0.6em，
	// 空格 0.3em，其余符号 0.7em。相对 Chrome 实测分别高估约 4%（日文）与 14%（英文）。
	textPx := func(text string, fontSize float64) float64 {
		var em float64
		for _, r := range text {
			switch {
			case r >= 0x2E80:
				em += 1.0
			case r == ' ':
				em += 0.3
			case r >= 'A' && r <= 'Z':
				em += 0.72
			case r >= 'a' && r <= 'z':
				em += 0.56
			case r >= '0' && r <= '9':
				em += 0.6
			default:
				em += 0.7
			}
		}
		return em * fontSize
	}

	innerBase := rule(css, ".header-inner")
	navBase := rule(css, ".site-nav")
	navLinkBase := rule(css, ".site-nav a")
	toolsBase := rule(css, ".header-tools")
	searchBase := rule(css, ".header-search")
	langBase := rule(css, ".lang-cycle")
	brandBase := rule(css, ".brand")
	langCurrent := rule(css, ".lang-current")
	brandW := 28 + px(brandBase["gap"]) + textPx("LanBeam", remPx(brandBase["font-size"]))
	if brandW < 112 {
		brandW = 112
	}
	const iconBtn = 36.0
	langFontPx := remPx(langCurrent["font-size"])

	type headerMetrics struct {
		navFont, navPadX, navGap    float64
		toolsGap, searchW, langPadX float64
		innerGap                    float64
	}
	measure := func(labels []string, m headerMetrics) float64 {
		navW := 0.0
		for _, label := range labels {
			navW += textPx(label, m.navFont)
		}
		navW += float64(len(labels))*m.navPadX + float64(len(labels)-1)*m.navGap
		langW := m.langPadX + 2 + 16 + px(langBase["gap"]) + textPx("EN", langFontPx)
		toolsW := m.searchW + langW + 3*iconBtn + 4*m.toolsGap
		return brandW + navW + toolsW + 2*m.innerGap
	}
	contentWidth := func(viewportW float64) float64 {
		bodyW := viewportW - 17 // 保守扣除 Windows/Linux 经典滚动条
		innerW := bodyW
		if innerW > 1180 {
			innerW = 1180
		}
		gut := 0.04 * viewportW
		if gut < 18 {
			gut = 18
		}
		if gut > 56 {
			gut = 56
		}
		return innerW - 2*gut
	}

	compact := mediaBlock(1199)
	iconOnly := mediaBlock(1119)
	collapse := mediaBlock(1023)

	for _, needle := range []string{".site-nav", ".desktop-only", "display: none", ".menu-toggle", "display: inline-flex"} {
		if !strings.Contains(collapse, needle) {
			t.Errorf("styles.css max-width:1023px collapse block must contain %q", needle)
		}
	}
	for _, needle := range []string{".header-search-label", ".header-search .kbd", "width: 36px"} {
		if !strings.Contains(iconOnly, needle) {
			t.Errorf("styles.css max-width:1119px search-collapse block must contain %q", needle)
		}
	}
	if !strings.Contains(compact, ".header-search .kbd") {
		t.Error("styles.css max-width:1199px compact block must hide the search kbd hint")
	}

	baseMetrics := headerMetrics{
		navFont:  remPx(navLinkBase["font-size"]),
		navPadX:  padX(navLinkBase["padding"]),
		navGap:   px(navBase["gap"]),
		toolsGap: px(toolsBase["gap"]),
		searchW:  px(searchBase["width"]),
		langPadX: padX(langBase["padding"]),
		innerGap: px(innerBase["gap"]),
	}
	compactNavLink := rule(compact, ".site-nav a")
	compactNav := rule(compact, ".site-nav")
	compactTools := rule(compact, ".header-tools")
	compactSearch := rule(compact, ".header-search")
	compactLang := rule(compact, ".lang-cycle")
	compactInner := rule(compact, ".header-inner")
	compactMetrics := headerMetrics{
		navFont:  remPx(compactNavLink["font-size"]),
		navPadX:  padX(compactNavLink["padding"]),
		navGap:   px(compactNav["gap"]),
		toolsGap: px(compactTools["gap"]),
		searchW:  px(compactSearch["width"]),
		langPadX: padX(compactLang["padding"]),
		innerGap: px(compactInner["gap"]),
	}
	iconMetrics := compactMetrics
	iconMetrics.searchW = px(rule(iconOnly, ".header-search")["width"])

	const minGutter = 16.0 // 导航栏左右与品牌/工具之间至少各留 8px
	scenarios := []struct {
		name      string
		metrics   headerMetrics
		viewportW float64
	}{
		{"wide", baseMetrics, 1920},
		{"compact-1199", compactMetrics, 1199},
		{"compact-1120", compactMetrics, 1120},
		{"compact-icon-1024", iconMetrics, 1024},
	}
	for _, lang := range site.Languages {
		labels := make([]string, 0, len(site.Sections))
		for _, sec := range site.Sections {
			src := sec.NavLabel
			if src == "" {
				src = sec.Title
			}
			label := src
			if lang != "zh-CN" {
				if translated, ok := site.I18n[lang][src]; ok && strings.TrimSpace(translated) != "" {
					label = translated
				}
			}
			labels = append(labels, label)
		}
		for _, sc := range scenarios {
			need := measure(labels, sc.metrics) + minGutter
			avail := contentWidth(sc.viewportW)
			if need > avail {
				t.Errorf("lang %s @ %s: header needs %.1fpx but container content is %.1fpx (labels=%q)",
					lang, sc.name, need, avail, strings.Join(labels, " | "))
			}
		}
	}
}
