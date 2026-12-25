package main

import (
	"bytes"
	"reflect"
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
