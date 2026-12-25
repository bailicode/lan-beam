package desktop

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf16"

	"github.com/bailicode/lan-beam/internal/i18n"
	"github.com/bailicode/lan-beam/internal/share"
)

func utf16Len(s string) int {
	return len(utf16.Encode([]rune(s)))
}

func TestDesktopTrayTooltipsAndBalloonsFitWin32UTF16Limits(t *testing.T) {
	const (
		maxTipUnits          = win32TrayTipUTF16Limit - 1          // 127 + NUL
		maxBalloonTitleUnits = win32TrayBalloonTitleUTF16Limit - 1 // 63 + NUL
		maxBalloonBodyUnits  = win32TrayBalloonBodyUTF16Limit - 1  // 255 + NUL
		sampleLongURL        = "http://192.168.254.254:65535"
		sampleLongHTTPSURL   = "https://192.168.254.254:65535"
	)

	for _, lang := range i18n.Supported {
		t.Run(lang, func(t *testing.T) {
			appTitle := i18n.DefaultTitle(lang)

			// 1. All tray tooltip states (HTTP and HTTPS) must fit inside NOTIFYICONDATAW.szTip ([128]uint16).
			tips := []struct {
				name string
				text string
			}{
				{"active_http", formatTrayTooltip(lang, appTitle, sampleLongURL, false, false)},
				{"active_https", formatTrayTooltip(lang, appTitle, sampleLongHTTPSURL, false, false)},
				{"paused", formatTrayTooltip(lang, appTitle, sampleLongHTTPSURL, true, false)},
				{"dir_paused", formatTrayTooltip(lang, appTitle, sampleLongHTTPSURL, false, true)},
			}
			for _, tc := range tips {
				if strings.TrimSpace(tc.text) == "" {
					t.Errorf("tooltip %q for %s is empty", tc.name, lang)
				}
				if strings.HasPrefix(tc.text, "desktop.") {
					t.Errorf("tooltip %q for %s was not translated: %q", tc.name, lang, tc.text)
				}
				if got := utf16Len(tc.text); got > maxTipUnits {
					t.Errorf("tooltip %q for %s exceeds Win32 UTF-16 limit: %d > %d (%q)", tc.name, lang, got, maxTipUnits, tc.text)
				}
			}

			// 2. All 8 tray balloons must fit inside szInfoTitle ([64]uint16) and szInfo ([256]uint16).
			fwSampleErr := i18n.T(lang, "firewall.err.uac_canceled")
			type balloonCase struct {
				name  string
				title string
				body  string
			}
			t1, b1 := balloonWebView2Fallback(lang)
			t2, b2 := balloonTrayMinimized(lang)
			t3, b3 := balloonURLCopied(lang, sampleLongURL)
			t3s, b3s := balloonURLCopied(lang, sampleLongHTTPSURL)
			t4, b4 := balloonIdleEnabled(lang, share.MaxTrayIdlePauseMinutes)
			t5, b5 := balloonIdleDisabled(lang)
			t6, b6 := balloonFirewallOK(lang)
			t7, b7 := balloonFirewallFail(lang, fwSampleErr)
			t8, b8 := balloonAutoPaused(lang, share.MaxTrayIdlePauseMinutes)

			balloons := []balloonCase{
				{"webview2_fallback", t1, b1},
				{"tray_minimized", t2, b2},
				{"url_copied_http", t3, b3},
				{"url_copied_https", t3s, b3s},
				{"idle_enabled", t4, b4},
				{"idle_disabled", t5, b5},
				{"fw_ok", t6, b6},
				{"fw_fail", t7, b7},
				{"auto_paused", t8, b8},
			}
			for _, bc := range balloons {
				if strings.TrimSpace(bc.title) == "" || strings.HasPrefix(bc.title, "desktop.") {
					t.Errorf("balloon %q title for %s missing/untranslated: %q", bc.name, lang, bc.title)
				}
				if strings.TrimSpace(bc.body) == "" || strings.HasPrefix(bc.body, "desktop.") {
					t.Errorf("balloon %q body for %s missing/untranslated: %q", bc.name, lang, bc.body)
				}
				if got := utf16Len(bc.title); got > maxBalloonTitleUnits {
					t.Errorf("balloon %q title for %s exceeds Win32 UTF-16 limit: %d > %d (%q)", bc.name, lang, got, maxBalloonTitleUnits, bc.title)
				}
				if got := utf16Len(bc.body); got > maxBalloonBodyUnits {
					t.Errorf("balloon %q body for %s exceeds Win32 UTF-16 limit: %d > %d (%q)", bc.name, lang, got, maxBalloonBodyUnits, bc.body)
				}
			}

			// 3. All tray menu items (both toggle states) and folder picker title are translated.
			activeMenu := buildTrayMenuLabels(lang, false, false, 15)
			pausedMenu := buildTrayMenuLabels(lang, true, true, 15)
			allLabels := []string{
				activeMenu.OpenWindow,
				activeMenu.OpenBrowser,
				activeMenu.PickFolder,
				activeMenu.OpenFolder,
				activeMenu.CopyURL,
				activeMenu.ToggleDirPause,
				pausedMenu.ToggleDirPause,
				activeMenu.TogglePause,
				pausedMenu.TogglePause,
				activeMenu.ToggleIdle,
				activeMenu.AllowFirewall,
				activeMenu.About,
				activeMenu.Quit,
				folderPickerTitle(lang),
			}
			for i, lbl := range allLabels {
				if strings.TrimSpace(lbl) == "" || strings.HasPrefix(lbl, "desktop.") {
					t.Errorf("menu/dialog label[%d] for %s missing/untranslated: %q", i, lang, lbl)
				}
			}
			if activeMenu.TogglePause == pausedMenu.TogglePause {
				t.Errorf("expected distinct pause/resume menu labels for %s, got %q", lang, activeMenu.TogglePause)
			}
			if activeMenu.ToggleDirPause == pausedMenu.ToggleDirPause {
				t.Errorf("expected distinct dir pause/resume menu labels for %s, got %q", lang, activeMenu.ToggleDirPause)
			}
		})
	}
}

func TestDesktopLocalizationDistinctAcrossLanguagesAndTitleResolution(t *testing.T) {
	zhMenu := buildTrayMenuLabels(i18n.LangZH, false, false, 10)
	jaMenu := buildTrayMenuLabels(i18n.LangJA, false, false, 10)
	enMenu := buildTrayMenuLabels(i18n.LangEN, false, false, 10)

	if zhMenu.OpenWindow == jaMenu.OpenWindow || jaMenu.OpenWindow == enMenu.OpenWindow || zhMenu.OpenWindow == enMenu.OpenWindow {
		t.Fatalf("expected distinct OpenWindow menu labels across languages: zh=%q ja=%q en=%q", zhMenu.OpenWindow, jaMenu.OpenWindow, enMenu.OpenWindow)
	}
	if folderPickerTitle(i18n.LangZH) == folderPickerTitle(i18n.LangJA) || folderPickerTitle(i18n.LangJA) == folderPickerTitle(i18n.LangEN) {
		t.Fatalf("expected distinct folder picker titles across languages")
	}

	// Default title adapts when language switches; custom title is preserved.
	if got := resolveDesktopTitle(share.HostStatus{Language: i18n.LangJA, Title: i18n.DefaultTitleZH}, i18n.DefaultTitleZH); got != i18n.DefaultTitleJA {
		t.Fatalf("resolveDesktopTitle default zh->ja = %q, want %q", got, i18n.DefaultTitleJA)
	}
	if got := resolveDesktopTitle(share.HostStatus{Language: i18n.LangEN, Title: ""}, i18n.DefaultTitleZH); got != i18n.DefaultTitleEN {
		t.Fatalf("resolveDesktopTitle empty->en = %q, want %q", got, i18n.DefaultTitleEN)
	}
	if got := resolveDesktopTitle(share.HostStatus{Language: i18n.LangJA, Title: "Studio Transfer"}, i18n.DefaultTitleZH); got != "Studio Transfer" {
		t.Fatalf("resolveDesktopTitle custom = %q, want Studio Transfer", got)
	}
}

func TestDesktopRestartAndUpdaterErrorLocalization(t *testing.T) {
	prevLang := currentDesktopLanguage()
	t.Cleanup(func() { setCurrentDesktopLanguage(prevLang) })

	tmp := t.TempDir()
	evilZip := filepath.Join(tmp, "evil.zip")
	createTestZip(t, evilZip, map[string][]byte{"../LanBeam.exe": []byte("EVIL")})
	missZip := filepath.Join(tmp, "miss.zip")
	createTestZip(t, missZip, map[string][]byte{"README.md": []byte("hi")})

	now := time.Now().Unix()
	saturatedHistory := fmt.Sprintf("%d,%d,%d", now-5, now-3, now-1)
	t.Setenv(restartHistoryEnvName, saturatedHistory)

	cases := []struct {
		lang        string
		wantRestart string
		wantUnsafe  string
		wantMissing string
	}{
		{i18n.LangZH, "已熔断停止重启", "不安全路径", "未找到 LanBeam.exe"},
		{i18n.LangJA, "自動再起動の頻度が高すぎます", "安全でないパス", "LanBeam.exe が見つかりません"},
		{i18n.LangEN, "circuit breaker tripped", "unsafe path", "LanBeam.exe not found"},
	}

	for _, tc := range cases {
		t.Run(tc.lang, func(t *testing.T) {
			setCurrentDesktopLanguage(tc.lang)

			if err := RelaunchSelf(nil, true); err == nil || !strings.Contains(err.Error(), tc.wantRestart) {
				t.Errorf("RelaunchSelf(%s) err = %v, want substring %q", tc.lang, err, tc.wantRestart)
			}
			if err := ExtractPortableBinaryFromZip(evilZip, "LanBeam.exe", filepath.Join(tmp, tc.lang+"-evil.exe")); err == nil || !strings.Contains(err.Error(), tc.wantUnsafe) {
				t.Errorf("ExtractPortableBinaryFromZip(evil, %s) err = %v, want substring %q", tc.lang, err, tc.wantUnsafe)
			}
			if err := ExtractPortableBinaryFromZip(missZip, "LanBeam.exe", filepath.Join(tmp, tc.lang+"-miss.exe")); err == nil || !strings.Contains(err.Error(), tc.wantMissing) {
				t.Errorf("ExtractPortableBinaryFromZip(miss, %s) err = %v, want substring %q", tc.lang, err, tc.wantMissing)
			}
		})
	}
}
