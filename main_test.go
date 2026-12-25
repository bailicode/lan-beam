package main

import (
	"bytes"
	"testing"

	"github.com/bailicode/lan-beam/internal/desktop"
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
