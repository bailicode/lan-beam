package desktop

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/bailicode/lan-beam/internal/share"
)

func TestPreferencesSaveLoadAndFallback(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "nested", "config.json")
	shareDir := filepath.Join(tmp, "shared")
	if err := os.MkdirAll(shareDir, 0o755); err != nil {
		t.Fatal(err)
	}

	opts := share.Options{
		RootDir:     shareDir,
		Port:        7012,
		InboxDir:    "inbox",
		PIN:         "9988",
		ReadOnly:    true,
		DirPaused:   true,
		AllowDelete: false,
		Persist:     true,
		Title:       "测试共享",
	}
	want := PreferencesFromOptions(opts)
	if want.ConfigVersion != CurrentConfigVersion {
		t.Fatalf("PreferencesFromOptions ConfigVersion = %d, want %d", want.ConfigVersion, CurrentConfigVersion)
	}
	if err := SavePreferences(cfgPath, want); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}

	got := LoadPreferences(cfgPath)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("LoadPreferences = %+v, want %+v", got, want)
	}

	if resolved := ResolveFallbackRootDir(shareDir); resolved != shareDir {
		t.Fatalf("ResolveFallbackRootDir(existing) = %q, want %q", resolved, shareDir)
	}

	missing := filepath.Join(tmp, "does-not-exist-12345")
	fallback := ResolveFallbackRootDir(missing)
	if info, err := os.Stat(fallback); err != nil || !info.IsDir() {
		t.Fatalf("ResolveFallbackRootDir(missing) returned invalid dir %q: %v", fallback, err)
	}
}

func TestPreferencesWindowStatePersistenceAndSafeMerge(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.json")
	shareDir := filepath.Join(tmp, "shared")
	shareDir2 := filepath.Join(tmp, "shared2")

	initial := Preferences{
		RootDir:         shareDir,
		Port:            7010,
		InboxDir:        "received",
		WindowWidth:     1420,
		WindowHeight:    880,
		WindowMaximized: true,
	}
	if err := SavePreferences(cfgPath, initial); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}

	got := LoadPreferences(cfgPath)
	if got.WindowWidth != 1420 || got.WindowHeight != 880 || !got.WindowMaximized {
		t.Fatalf("round-trip window state mismatch: %+v", got)
	}

	// Updating server options must NOT erase saved window geometry.
	if err := UpdatePreferences(cfgPath, func(p *Preferences) {
		p.ApplyOptions(share.Options{
			RootDir:   shareDir2,
			Port:      7088,
			InboxDir:  "",
			DirPaused: true,
		})
	}); err != nil {
		t.Fatalf("UpdatePreferences ApplyOptions: %v", err)
	}
	afterOpts := LoadPreferences(cfgPath)
	if afterOpts.ConfigVersion != CurrentConfigVersion {
		t.Fatalf("ApplyOptions ConfigVersion = %d, want %d", afterOpts.ConfigVersion, CurrentConfigVersion)
	}
	if afterOpts.RootDir != shareDir2 || afterOpts.Port != 7088 || !afterOpts.DirPaused || afterOpts.InboxDir != "." {
		t.Fatalf("options not updated as expected: %+v", afterOpts)
	}
	if afterOpts.WindowWidth != 1420 || afterOpts.WindowHeight != 880 || !afterOpts.WindowMaximized {
		t.Fatalf("ApplyOptions erased window state: %+v", afterOpts)
	}

	// Updating window geometry must NOT erase saved server options.
	if err := UpdatePreferences(cfgPath, func(p *Preferences) {
		p.ApplyWindowState(WindowState{Width: 1500, Height: 920, Maximized: false})
	}); err != nil {
		t.Fatalf("UpdatePreferences ApplyWindowState: %v", err)
	}
	afterWin := LoadPreferences(cfgPath)
	if afterWin.WindowWidth != 1500 || afterWin.WindowHeight != 920 || afterWin.WindowMaximized {
		t.Fatalf("window state not updated as expected: %+v", afterWin)
	}
	if afterWin.RootDir != shareDir2 || afterWin.Port != 7088 || !afterWin.DirPaused || afterWin.InboxDir != "." {
		t.Fatalf("ApplyWindowState erased server options: %+v", afterWin)
	}
}

func TestResolveWindowRectDPIAndThreePaneDefault(t *testing.T) {
	cases := []struct {
		name string
		work Rect
		dpi  uint32
	}{
		{"1366x728@100%", Rect{0, 0, 1366, 728}, 96},
		{"1920x1032@100%", Rect{0, 0, 1920, 1032}, 96},
		{"1920x1020@125%", Rect{0, 0, 1920, 1020}, 120},
		{"1920x1008@150%", Rect{0, 0, 1920, 1008}, 144},
		{"1920x1000@175%", Rect{0, 0, 1920, 1000}, 168},
		{"1920x992@200%", Rect{0, 0, 1920, 992}, 192},
		{"2560x1380@125%", Rect{0, 0, 2560, 1380}, 120},
		{"2560x1368@150%", Rect{0, 0, 2560, 1368}, 144},
		{"3840x2064@200%", Rect{0, 0, 3840, 2064}, 192},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			x, y, w, h, max := ResolveWindowRect(WindowState{}, tc.work, tc.dpi)
			if max {
				t.Fatalf("default window should not be maximized")
			}
			if x < tc.work.Left || y < tc.work.Top || x+w > tc.work.Right || y+h > tc.work.Bottom {
				t.Fatalf("rect (%d,%d,%d,%d) escaped work area %+v", x, y, w, h, tc.work)
			}
			// Estimate CSS client width after subtracting typical window frame borders (16px).
			estCSSWidth := PixelsToDIP(int(w)-16, tc.dpi)
			if estCSSWidth < 900 {
				t.Fatalf("estimated CSS width %d < 900 (would collapse 3-pane layout)", estCSSWidth)
			}
		})
	}

	// Saved custom size round-trips idempotently across 100% and 150% DPI.
	saved := WindowState{Width: 1420, Height: 880, Maximized: false}
	for _, dpi := range []uint32{96, 144} {
		work := Rect{0, 0, 3840, 2064}
		_, _, w, h, max := ResolveWindowRect(saved, work, dpi)
		if max {
			t.Fatalf("dpi=%d expected maximized=false", dpi)
		}
		gotW := PixelsToDIP(int(w), dpi)
		gotH := PixelsToDIP(int(h), dpi)
		if gotW != 1420 || gotH != 880 {
			t.Fatalf("dpi=%d DIP round-trip = %dx%d, want 1420x880", dpi, gotW, gotH)
		}
	}

	// Maximized=true preserves normal dimensions.
	_, _, w, h, max := ResolveWindowRect(WindowState{Width: 1420, Height: 880, Maximized: true}, Rect{0, 0, 2560, 1400}, 96)
	if !max || w != 1420 || h != 880 {
		t.Fatalf("maximized state = (%d,%d,%v), want (1420,880,true)", w, h, max)
	}

	// Corrupted tiny and huge dimensions clamp cleanly inside [MinWindow*DIP, workArea].
	work := Rect{0, 0, 1920, 1032}
	_, _, tw, th, _ := ResolveWindowRect(WindowState{Width: 100, Height: 50}, work, 96)
	if tw != MinWindowWidthDIP || th != MinWindowHeightDIP {
		t.Fatalf("tiny clamp = %dx%d, want %dx%d", tw, th, MinWindowWidthDIP, MinWindowHeightDIP)
	}
	_, _, hw, hh, _ := ResolveWindowRect(WindowState{Width: 99999, Height: 99999}, work, 96)
	if hw != work.Right-work.Left || hh != work.Bottom-work.Top {
		t.Fatalf("huge clamp = %dx%d, want %dx%d", hw, hh, work.Right-work.Left, work.Bottom-work.Top)
	}
}

func TestResolveStoragePathsPortableAndStandard(t *testing.T) {
	tmp := t.TempDir()
	cfgBase := filepath.Join(tmp, "sys-config")
	cacheBase := filepath.Join(tmp, "sys-cache")
	appDir := filepath.Join(tmp, "portable-app")
	if err := os.MkdirAll(appDir, 0o755); err != nil {
		t.Fatal(err)
	}
	exePath := filepath.Join(appDir, "LanBeam.exe")

	// 1. Standard mode without marker or flag uses OS config/cache dirs.
	std := ResolveStoragePathsForExecutable(exePath, false, cfgBase, cacheBase)
	if std.Portable {
		t.Fatalf("expected Portable=false, got %+v", std)
	}
	if want := filepath.Join(cfgBase, "LanBeam", "config.json"); std.PrefsPath != want {
		t.Fatalf("standard PrefsPath = %q, want %q", std.PrefsPath, want)
	}
	if want := filepath.Join(cacheBase, "LanBeam", "WebView2"); std.WebViewDataDir != want {
		t.Fatalf("standard WebViewDataDir = %q, want %q", std.WebViewDataDir, want)
	}
	if want := filepath.Join(cfgBase, "LanBeam", "tls"); std.TLSDir != want {
		t.Fatalf("standard TLSDir = %q, want %q", std.TLSDir, want)
	}

	// 2. --portable flag enables portable storage even without marker file.
	forced := ResolveStoragePathsForExecutable(exePath, true, cfgBase, cacheBase)
	if !forced.Portable || forced.BaseDir != appDir {
		t.Fatalf("expected forced Portable=true BaseDir=%q, got %+v", appDir, forced)
	}
	if want := filepath.Join(appDir, "data", "config.json"); forced.PrefsPath != want {
		t.Fatalf("forced PrefsPath = %q, want %q", forced.PrefsPath, want)
	}
	if want := filepath.Join(appDir, "data", "WebView2"); forced.WebViewDataDir != want {
		t.Fatalf("forced WebViewDataDir = %q, want %q", forced.WebViewDataDir, want)
	}
	if want := filepath.Join(appDir, "data", "tls"); forced.TLSDir != want {
		t.Fatalf("forced TLSDir = %q, want %q", forced.TLSDir, want)
	}

	// 3. Marker file beside executable enables portable mode automatically and isolates writes.
	markerPath := filepath.Join(appDir, PortableMarkerFile)
	if err := os.WriteFile(markerPath, []byte("portable\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	marked := ResolveStoragePathsForExecutable(exePath, false, cfgBase, cacheBase)
	if !marked.Portable || marked.PrefsPath != filepath.Join(appDir, "data", "config.json") {
		t.Fatalf("marker portable mismatch: %+v", marked)
	}
	if err := SavePreferences(marked.PrefsPath, Preferences{Port: 7022}); err != nil {
		t.Fatalf("SavePreferences portable: %v", err)
	}
	if got := LoadPreferences(marked.PrefsPath); got.Port != 7022 {
		t.Fatalf("portable loaded port = %d, want 7022", got.Port)
	}
	if _, err := os.Stat(cfgBase); !os.IsNotExist(err) {
		t.Fatalf("expected system config dir %q to remain untouched in portable mode, err=%v", cfgBase, err)
	}

	// 4. macOS .app bundle layout places data/ beside LanBeam.app rather than inside Contents/MacOS.
	macParent := filepath.Join(tmp, "mac-portable")
	macExe := filepath.Join(macParent, "LanBeam.app", "Contents", "MacOS", "LanBeam")
	if err := os.MkdirAll(filepath.Dir(macExe), 0o755); err != nil {
		t.Fatal(err)
	}
	macForced := ResolveStoragePathsForExecutable(macExe, true, cfgBase, cacheBase)
	if !macForced.Portable || macForced.BaseDir != macParent {
		t.Fatalf("macOS forced portable mismatch: %+v (want BaseDir=%q)", macForced, macParent)
	}
	if want := filepath.Join(macParent, "data", "config.json"); macForced.PrefsPath != want {
		t.Fatalf("macOS PrefsPath = %q, want %q", macForced.PrefsPath, want)
	}
	if err := os.WriteFile(filepath.Join(macParent, PortableMarkerFile), []byte("portable\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	macMarked := ResolveStoragePathsForExecutable(macExe, false, cfgBase, cacheBase)
	if !macMarked.Portable || macMarked.BaseDir != macParent {
		t.Fatalf("macOS marker portable mismatch: %+v (want BaseDir=%q)", macMarked, macParent)
	}
}

func TestPreferencesTrayIdleDefaultsLegacyAndRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.json")

	// Legacy config.json without tray-idle fields defaults to enabled (disabled=false) and 0 (-> 10 min on Normalize).
	if err := os.WriteFile(cfgPath, []byte(`{"rootDir":"D:\\Share","port":7010}`), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := LoadPreferences(cfgPath)
	if legacy.TrayIdleAutoPauseDisabled {
		t.Fatalf("expected legacy config to default tray idle auto-pause enabled, got %+v", legacy)
	}
	if legacy.TrayIdleMinutes != 0 {
		t.Fatalf("expected legacy config TrayIdleMinutes=0 (normalized to 10), got %d", legacy.TrayIdleMinutes)
	}

	// Explicit disabled + custom minutes round-trips cleanly and survives window state merge.
	want := Preferences{
		RootDir:                   `D:\Share`,
		Port:                      7010,
		TrayIdleAutoPauseDisabled: true,
		TrayIdleMinutes:           30,
	}
	if err := SavePreferences(cfgPath, want); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}
	got := LoadPreferences(cfgPath)
	if !got.TrayIdleAutoPauseDisabled || got.TrayIdleMinutes != 30 {
		t.Fatalf("round-trip tray idle mismatch: %+v", got)
	}
	if err := UpdatePreferences(cfgPath, func(p *Preferences) {
		p.ApplyWindowState(WindowState{Width: 1360, Height: 840})
	}); err != nil {
		t.Fatalf("UpdatePreferences ApplyWindowState: %v", err)
	}
	afterWin := LoadPreferences(cfgPath)
	if !afterWin.TrayIdleAutoPauseDisabled || afterWin.TrayIdleMinutes != 30 {
		t.Fatalf("ApplyWindowState erased tray idle settings: %+v", afterWin)
	}
}

func TestPreferencesLanguageRoundTripAndSafeMerge(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.json")
	shareDir := filepath.Join(tmp, "shared")

	want := PreferencesFromOptions(share.Options{
		RootDir:  shareDir,
		Port:     7010,
		Title:    "LanBeam · LAN 高速共有",
		Language: "ja",
	})
	if want.Language != "ja" {
		t.Fatalf("PreferencesFromOptions Language = %q, want %q", want.Language, "ja")
	}
	if err := SavePreferences(cfgPath, want); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}

	got := LoadPreferences(cfgPath)
	if got.Language != "ja" {
		t.Fatalf("LoadPreferences Language = %q, want %q", got.Language, "ja")
	}

	// ApplyWindowState must preserve Language.
	if err := UpdatePreferences(cfgPath, func(p *Preferences) {
		p.ApplyWindowState(WindowState{Width: 1440, Height: 900, Maximized: true})
	}); err != nil {
		t.Fatalf("UpdatePreferences ApplyWindowState: %v", err)
	}
	afterWin := LoadPreferences(cfgPath)
	if afterWin.Language != "ja" {
		t.Fatalf("ApplyWindowState erased Language: %+v", afterWin)
	}

	// ApplyOptions updates Language while preserving WindowState.
	if err := UpdatePreferences(cfgPath, func(p *Preferences) {
		p.ApplyOptions(share.Options{
			RootDir:  shareDir,
			Port:     7010,
			Language: "en",
		})
	}); err != nil {
		t.Fatalf("UpdatePreferences ApplyOptions: %v", err)
	}
	afterOpts := LoadPreferences(cfgPath)
	if afterOpts.Language != "en" {
		t.Fatalf("ApplyOptions Language = %q, want %q", afterOpts.Language, "en")
	}
	if afterOpts.WindowWidth != 1440 || afterOpts.WindowHeight != 900 || !afterOpts.WindowMaximized {
		t.Fatalf("ApplyOptions erased window state: %+v", afterOpts)
	}
}

func TestPreferencesAutoUpdateDefaultsAndRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.json")

	// Legacy config.json without update fields defaults auto-update enabled (disabled=false).
	if err := os.WriteFile(cfgPath, []byte(`{"rootDir":"D:\\Share","port":7010}`), 0o644); err != nil {
		t.Fatal(err)
	}
	legacy := LoadPreferences(cfgPath)
	if legacy.AutoUpdateDisabled {
		t.Fatalf("expected legacy config to default auto-update enabled, got %+v", legacy)
	}

	want := Preferences{
		RootDir:               `D:\Share`,
		Port:                  7010,
		AutoUpdateDisabled:    true,
		SkippedUpdateVersion:  "1.2.3",
		LastUpdateCheckAt:     1700000000,
		UpdateCheckDay:        "2026-12-24",
		UpdateCheckCountToday: 2,
	}
	if err := SavePreferences(cfgPath, want); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}
	got := LoadPreferences(cfgPath)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip update prefs mismatch: got %+v, want %+v", got, want)
	}
}

func TestPreferencesInboxCleanupRoundTrip(t *testing.T) {
	tmp := t.TempDir()
	cfgPath := filepath.Join(tmp, "config.json")

	legacy := LoadPreferences(cfgPath)
	if legacy.InboxCleanupDisabled || legacy.InboxMaxMB != 0 || legacy.InboxRetainDays != 0 {
		t.Fatalf("legacy config should use share defaults, got %+v", legacy)
	}

	want := Preferences{
		RootDir:              `D:/Share`,
		Port:                 7010,
		InboxDir:             "received",
		InboxCleanupDisabled: true,
		InboxMaxMB:           2048,
		InboxRetainDays:      14,
	}
	if err := SavePreferences(cfgPath, want); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}
	got := LoadPreferences(cfgPath)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("round-trip inbox cleanup prefs mismatch: got %+v, want %+v", got, want)
	}

	opts := share.Options{RootDir: `D:/Share`, InboxDir: "inbox", InboxCleanupDisabled: true, InboxMaxMB: 512, InboxRetainDays: 3}
	fromOpts := PreferencesFromOptions(opts)
	if !fromOpts.InboxCleanupDisabled || fromOpts.InboxMaxMB != 512 || fromOpts.InboxRetainDays != 3 {
		t.Fatalf("PreferencesFromOptions lost inbox cleanup: %+v", fromOpts)
	}
	var p Preferences
	p.ApplyOptions(opts)
	if !p.InboxCleanupDisabled || p.InboxMaxMB != 512 || p.InboxRetainDays != 3 {
		t.Fatalf("ApplyOptions lost inbox cleanup: %+v", p)
	}
}

func TestPreferencesNetworkDecisionsRoundTrip(t *testing.T) {
	cfgPath := filepath.Join(t.TempDir(), "config.json")
	want := Preferences{
		NetworkDecisions: map[string]string{
			"0123456789abcdef": "dismissed",
			"fedcba9876543210": "hardened",
		},
	}
	if err := SavePreferences(cfgPath, want); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}
	got := LoadPreferences(cfgPath)
	if len(got.NetworkDecisions) != 2 || got.NetworkDecisions["0123456789abcdef"] != "dismissed" {
		t.Fatalf("round-trip network decisions mismatch: %+v", got.NetworkDecisions)
	}
	opts := share.Options{NetworkDecisions: map[string]string{"0123456789abcdef": "dismissed"}}
	if got := PreferencesFromOptions(opts); got.NetworkDecisions["0123456789abcdef"] != "dismissed" {
		t.Fatalf("PreferencesFromOptions lost network decisions: %+v", got.NetworkDecisions)
	}
	var p Preferences
	p.ApplyOptions(opts)
	if p.NetworkDecisions["0123456789abcdef"] != "dismissed" {
		t.Fatalf("ApplyOptions lost network decisions: %+v", p.NetworkDecisions)
	}
}
