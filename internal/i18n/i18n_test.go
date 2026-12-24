package i18n

import (
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	cases := []struct {
		raw    string
		want   string
		wantOK bool
	}{
		{"zh", LangZH, true},
		{"zh-CN", LangZH, true},
		{"zh_CN", LangZH, true},
		{"ZH-TW", LangZH, true},
		{"zh-Hans-CN", LangZH, true},
		{"  zh_SG  ", LangZH, true},
		{"ja", LangJA, true},
		{"JP", LangJA, true},
		{"ja-JP", LangJA, true},
		{"ja_JP", LangJA, true},
		{"en", LangEN, true},
		{"en-US", LangEN, true},
		{"EN_GB", LangEN, true},
		{"auto", "", false},
		{"", "", false},
		{"   ", "", false},
		{"fr-FR", "", false},
		{"de", "", false},
		{"ko-KR", "", false},
		{"jp-JP", "", false},
	}

	for _, tc := range cases {
		got, ok := Normalize(tc.raw)
		if got != tc.want || ok != tc.wantOK {
			t.Errorf("Normalize(%q) = (%q, %v), want (%q, %v)", tc.raw, got, ok, tc.want, tc.wantOK)
		}
	}
}

func TestResolveAndOSHook(t *testing.T) {
	orig := detectOSFunc
	t.Cleanup(func() { detectOSFunc = orig })

	detectOSFunc = func() string { return LangJA }
	if got := Resolve(""); got != LangJA {
		t.Fatalf("Resolve(\"\") = %q, want %q", got, LangJA)
	}
	if got := Resolve("auto"); got != LangJA {
		t.Fatalf("Resolve(\"auto\") = %q, want %q", got, LangJA)
	}
	if got := Resolve("  AUTO "); got != LangJA {
		t.Fatalf("Resolve(\"  AUTO \") = %q, want %q", got, LangJA)
	}
	if got := Resolve("zh_TW"); got != LangZH {
		t.Fatalf("Resolve(\"zh_TW\") = %q, want %q", got, LangZH)
	}
	if got := Resolve("en-GB"); got != LangEN {
		t.Fatalf("Resolve(\"en-GB\") = %q, want %q", got, LangEN)
	}
	if got := Resolve("fr-FR"); got != LangEN {
		t.Fatalf("Resolve(\"fr-FR\") = %q, want %q", got, LangEN)
	}

	detectOSFunc = func() string { return "unsupported" }
	if got := DetectOSLanguage(); got != LangEN {
		t.Fatalf("DetectOSLanguage() with invalid hook = %q, want %q", got, LangEN)
	}
}

func TestDetectOSLanguageEnvOverride(t *testing.T) {
	t.Setenv("LANBEAM_LANG", "ja-JP")
	if got := detectOSLanguage(); got != LangJA {
		t.Fatalf("detectOSLanguage() with LANBEAM_LANG=ja-JP = %q, want %q", got, LangJA)
	}

	t.Setenv("LANBEAM_LANG", "zh_CN")
	if got := detectOSLanguage(); got != LangZH {
		t.Fatalf("detectOSLanguage() with LANBEAM_LANG=zh_CN = %q, want %q", got, LangZH)
	}

	t.Setenv("LANBEAM_LANG", "en-US")
	if got := detectOSLanguage(); got != LangEN {
		t.Fatalf("detectOSLanguage() with LANBEAM_LANG=en-US = %q, want %q", got, LangEN)
	}
}

func TestFromAcceptLanguage(t *testing.T) {
	orig := detectOSFunc
	t.Cleanup(func() { detectOSFunc = orig })
	detectOSFunc = func() string { return LangJA }

	cases := []struct {
		name     string
		header   string
		fallback string
		want     string
	}{
		{"empty header empty fallback", "", "", LangEN},
		{"empty header explicit zh fallback", "", "zh-CN", LangZH},
		{"empty header explicit ja fallback", "", "ja", LangJA},
		{"empty header auto fallback", "", "auto", LangJA},
		{"whitespace and commas only", " , , ", "zh", LangZH},
		{"direct zh", "zh-CN,en;q=0.9", "en", LangZH},
		{"q weight reorders", "en-US;q=0.7, ja-JP;q=0.9, zh-CN;q=0.8", "en", LangJA},
		{"equal q preserves order", "ja;q=0.8, zh-CN;q=0.8", "en", LangJA},
		{"skip q=0", "zh-CN;q=0, ja;q=0.0, en-US;q=0.5", "zh-CN", LangEN},
		{"all rejected by q=0 falls back to en", "zh-CN;q=0", "zh-CN", LangEN},
		{"unsupported tags fall back to en ignoring fallback", "fr-FR, de-DE;q=0.9", "zh-CN", LangEN},
		{"unsupported first then supported", "fr-FR;q=1.0, ko;q=0.9, zh-TW;q=0.5", "en", LangZH},
		{"wildcard with supported lower q", "*;q=0.9, ja;q=0.5", "zh-CN", LangJA},
		{"invalid q entry ignored", "zh-CN;q=notanumber, ja;q=0.4", "en", LangJA},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := FromAcceptLanguage(tc.header, tc.fallback); got != tc.want {
				t.Errorf("FromAcceptLanguage(%q, %q) = %q, want %q", tc.header, tc.fallback, got, tc.want)
			}
		})
	}
}

func TestDefaultTitlesAndResolveTitle(t *testing.T) {
	orig := detectOSFunc
	t.Cleanup(func() { detectOSFunc = orig })
	detectOSFunc = func() string { return LangEN }

	if got := DefaultTitle(""); got != DefaultTitleZH {
		t.Fatalf("DefaultTitle(\"\") = %q, want %q", got, DefaultTitleZH)
	}
	if got := DefaultTitle(LangZH); got != DefaultTitleZH {
		t.Fatalf("DefaultTitle(LangZH) = %q, want %q", got, DefaultTitleZH)
	}
	if got := DefaultTitle(LangJA); got != DefaultTitleJA {
		t.Fatalf("DefaultTitle(LangJA) = %q, want %q", got, DefaultTitleJA)
	}
	if got := DefaultTitle(LangEN); got != DefaultTitleEN {
		t.Fatalf("DefaultTitle(LangEN) = %q, want %q", got, DefaultTitleEN)
	}
	if got := DefaultTitle("fr"); got != DefaultTitleEN {
		t.Fatalf("DefaultTitle(\"fr\") = %q, want %q", got, DefaultTitleEN)
	}

	for _, dt := range []string{"", "   ", DefaultTitleZH, DefaultTitleJA, DefaultTitleEN, LegacyDefaultTitle} {
		if !IsDefaultTitle(dt) {
			t.Errorf("IsDefaultTitle(%q) = false, want true", dt)
		}
	}
	if IsDefaultTitle("Team Share") {
		t.Errorf("IsDefaultTitle(\"Team Share\") = true, want false")
	}

	if got := ResolveTitle("", LangJA); got != DefaultTitleJA {
		t.Fatalf("ResolveTitle(\"\", ja) = %q, want %q", got, DefaultTitleJA)
	}
	if got := ResolveTitle(DefaultTitleZH, LangEN); got != DefaultTitleEN {
		t.Fatalf("ResolveTitle(DefaultTitleZH, en) = %q, want %q", got, DefaultTitleEN)
	}
	if got := ResolveTitle(LegacyDefaultTitle, "auto"); got != DefaultTitleEN {
		t.Fatalf("ResolveTitle(LegacyDefaultTitle, auto) = %q, want %q", got, DefaultTitleEN)
	}
	if got := ResolveTitle("  My Custom Title  ", LangJA); got != "My Custom Title" {
		t.Fatalf("ResolveTitle(custom, ja) = %q, want %q", got, "My Custom Title")
	}
}

func TestLangIDToLocale(t *testing.T) {
	cases := []struct {
		id   uint16
		want string
	}{
		{0x0804, LangZH}, // zh-CN
		{0x0404, LangZH}, // zh-TW
		{0x0C04, LangZH}, // zh-HK
		{0x1004, LangZH}, // zh-SG
		{0x0411, LangJA}, // ja-JP
		{0x0409, LangEN}, // en-US
		{0x0809, LangEN}, // en-GB
		{0x040C, LangEN}, // fr-FR -> fallback en
		{0x0407, LangEN}, // de-DE -> fallback en
		{0x0000, LangEN},
	}
	for _, tc := range cases {
		if got := LangIDToLocale(tc.id); got != tc.want {
			t.Errorf("LangIDToLocale(0x%04X) = %q, want %q", tc.id, got, tc.want)
		}
	}
}

func TestParsePOSIXLocaleAndAppleLanguages(t *testing.T) {
	cases := []struct {
		val  string
		want string
	}{
		{"", ""},
		{"   ", ""},
		{"C", ""},
		{"C.UTF-8", ""},
		{"POSIX", ""},
		{"POSIX.UTF-8", ""},
		{".UTF-8", ""},
		{"zh_CN.UTF-8", LangZH},
		{"zh_TW.Big5", LangZH},
		{"zh_CN@hans", LangZH},
		{"ja_JP.UTF-8", LangJA},
		{"ja_JP.eucJP", LangJA},
		{"en_US.UTF-8", LangEN},
		{"fr_FR.UTF-8@euro", LangEN},
		{"de_DE", LangEN},
	}
	for _, tc := range cases {
		if got := ParsePOSIXLocale(tc.val); got != tc.want {
			t.Errorf("ParsePOSIXLocale(%q) = %q, want %q", tc.val, got, tc.want)
		}
	}

	appleCases := []struct {
		out  string
		want string
	}{
		{"(\n    \"zh-Hans-CN\",\n    \"en-US\"\n)\n", LangZH},
		{"(\n    \"fr-FR\",\n    \"ja-JP\"\n)\n", LangJA},
		{"(\n    \"en-US\",\n    \"zh-Hans-CN\"\n)\n", LangEN},
		{"(\n    \"fr-FR\",\n    \"de-DE\"\n)\n", LangEN},
		{"(\n)\n", ""},
	}
	for _, tc := range appleCases {
		if got := parseAppleLanguages(tc.out); got != tc.want {
			t.Errorf("parseAppleLanguages(%q) = %q, want %q", tc.out, got, tc.want)
		}
	}
}

func TestRegisterDomainAndT(t *testing.T) {
	const domain = "__test_domain_unit"
	t.Cleanup(func() { unregisterDomain(domain) })

	RegisterDomain(
		domain,
		map[string]string{
			"unit.hello":   "你好 %s",
			"unit.pct":     "完成 100%",
			"unit.only_zh": "仅中文",
		},
		map[string]string{
			"unit.hello": "こんにちは %s",
			"unit.pct":   "完了 100%",
		},
		map[string]string{
			"unit.hello":   "Hello %s",
			"unit.pct":     "Done 100%",
			"unit.only_en": "English fallback %d",
		},
	)

	if got := T(LangZH, "unit.hello", "LanBeam"); got != "你好 LanBeam" {
		t.Fatalf("T(zh) = %q", got)
	}
	if got := T("ja-JP", "unit.hello", "LanBeam"); got != "こんにちは LanBeam" {
		t.Fatalf("T(ja) = %q", got)
	}
	if got := T(LangEN, "unit.hello", "LanBeam"); got != "Hello LanBeam" {
		t.Fatalf("T(en) = %q", got)
	}
	// Literal '%' without args must not be mangled.
	if got := T(LangZH, "unit.pct"); got != "完成 100%" {
		t.Fatalf("T(zh, pct) = %q", got)
	}
	// Missing in ja falls back to en.
	if got := T(LangJA, "unit.only_en", 42); got != "English fallback 42" {
		t.Fatalf("T(ja, only_en) = %q", got)
	}
	// Missing everywhere falls back to key itself.
	if got := T(LangEN, "unit.missing"); got != "unit.missing" {
		t.Fatalf("T(en, missing) = %q", got)
	}

	// Catalog returns cloned snapshot with en fallback.
	catJA := Catalog(LangJA)
	if catJA["unit.hello"] != "こんにちは %s" || catJA["unit.only_en"] != "English fallback %d" {
		t.Fatalf("Catalog(ja) unexpected: %+v", catJA)
	}
	catJA["unit.hello"] = "mutated"
	if T(LangJA, "unit.hello", "X") != "こんにちは X" {
		t.Fatal("mutating Catalog() snapshot leaked into registry")
	}

	// RegisteredDomains and DomainCatalogs.
	found := false
	for _, d := range RegisteredDomains() {
		if d == domain {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("RegisteredDomains() missing %q", domain)
	}
	zh, ja, en, ok := DomainCatalogs(domain)
	if !ok || zh["unit.hello"] == "" || ja["unit.hello"] == "" || en["unit.hello"] == "" {
		t.Fatalf("DomainCatalogs(%q) unexpected ok=%v", domain, ok)
	}
	if _, _, _, ok := DomainCatalogs("__does_not_exist"); ok {
		t.Fatal("expected ok=false for missing domain")
	}
}

var fmtVerbPattern = regexp.MustCompile(
	`%(?:%|([+\-#0]*)(\[\d+\])?(\d+|\[\d+\]\*|\*)?(?:\.(\d+|\[\d+\]\*|\*))?(\[\d+\])?([vTtbcdoOqxXUeEfFgGsp]))`,
)

func parseArgIndex(tok string) (int, error) {
	if tok == "" {
		return 0, nil
	}
	trimmed := strings.TrimSuffix(strings.TrimPrefix(tok, "["), "]")
	n, err := strconv.Atoi(trimmed)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("invalid format arg index %q", tok)
	}
	return n, nil
}

// extractFormatVerbs extracts Go fmt placeholders keyed by 1-based argument index,
// normalizing away explicit [n] positions so reordered translations still match.
func extractFormatVerbs(s string) (map[int]string, error) {
	matches := fmtVerbPattern.FindAllStringSubmatch(s, -1)
	verbs := make(map[int]string)
	nextArg := 1

	record := func(idx int, spec string) error {
		if prev, exists := verbs[idx]; exists && prev != spec {
			return fmt.Errorf("conflicting verbs for arg %d: %q vs %q", idx, prev, spec)
		}
		verbs[idx] = spec
		return nil
	}

	for _, m := range matches {
		if m[0] == "%%" {
			continue
		}
		flags := m[1]
		idxBeforeWidth := m[2]
		width := m[3]
		prec := m[4]
		idxBeforeVerb := m[5]
		verb := m[6]

		if strings.HasSuffix(width, "*") {
			wIdx := nextArg
			if strings.HasPrefix(width, "[") {
				parsed, err := parseArgIndex(strings.TrimSuffix(width, "*"))
				if err != nil {
					return nil, err
				}
				wIdx = parsed
			}
			if err := record(wIdx, "%*"); err != nil {
				return nil, err
			}
			nextArg = wIdx + 1
			width = "*"
		}

		if strings.HasSuffix(prec, "*") {
			pIdx := nextArg
			if strings.HasPrefix(prec, "[") {
				parsed, err := parseArgIndex(strings.TrimSuffix(prec, "*"))
				if err != nil {
					return nil, err
				}
				pIdx = parsed
			}
			if err := record(pIdx, "%.*"); err != nil {
				return nil, err
			}
			nextArg = pIdx + 1
			prec = "*"
		}

		argIdx := nextArg
		idxTok := idxBeforeVerb
		if idxTok == "" {
			idxTok = idxBeforeWidth
		}
		if idxTok != "" {
			parsed, err := parseArgIndex(idxTok)
			if err != nil {
				return nil, err
			}
			argIdx = parsed
		}
		nextArg = argIdx + 1

		var b strings.Builder
		b.WriteByte('%')
		b.WriteString(flags)
		b.WriteString(width)
		if prec != "" {
			b.WriteByte('.')
			b.WriteString(prec)
		}
		b.WriteString(verb)
		if err := record(argIdx, b.String()); err != nil {
			return nil, err
		}
	}
	return verbs, nil
}

func TestFormatVerbParityHelper(t *testing.T) {
	samePairs := [][2]string{
		{"Hello %s (%d)", "你好 %s（%d）"},
		{"%s 等 %d 项", "%[2]d items including %[1]s"},
		{"Progress %.1f%% (%d/%d)", "進捗 %.1f%% (%d/%d)"},
		{"100% done", "已完成 100%"},
		{"No placeholders", "プレースホルダなし"},
	}
	for _, p := range samePairs {
		a, err := extractFormatVerbs(p[0])
		if err != nil {
			t.Fatalf("extractFormatVerbs(%q) error: %v", p[0], err)
		}
		b, err := extractFormatVerbs(p[1])
		if err != nil {
			t.Fatalf("extractFormatVerbs(%q) error: %v", p[1], err)
		}
		if !reflect.DeepEqual(a, b) {
			t.Errorf("expected verb parity for %q vs %q: got %v vs %v", p[0], p[1], a, b)
		}
	}

	diffPairs := [][2]string{
		{"Hello %s", "Hello %d"},
		{"%d to %d minutes", "%d minutes"},
		{"%s %d", "%d %s"},
		{"%.1f MB", "%.2f MB"},
	}
	for _, p := range diffPairs {
		a, _ := extractFormatVerbs(p[0])
		b, _ := extractFormatVerbs(p[1])
		if reflect.DeepEqual(a, b) {
			t.Errorf("expected verb mismatch for %q vs %q, both parsed as %v", p[0], p[1], a)
		}
	}
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// TestCatalogParityAndFormatVerbs is a permanent guardrail ensuring every registered domain
// maintains exact key parity, non-empty values, and matching fmt verb signatures across zh-CN/ja/en.
func TestCatalogParityAndFormatVerbs(t *testing.T) {
	for _, domain := range RegisteredDomains() {
		zh, ja, en, ok := DomainCatalogs(domain)
		if !ok {
			t.Fatalf("RegisteredDomains listed %q but DomainCatalogs returned ok=false", domain)
		}

		zhKeys := sortedKeys(zh)
		jaKeys := sortedKeys(ja)
		enKeys := sortedKeys(en)

		if !reflect.DeepEqual(zhKeys, enKeys) {
			t.Errorf("domain %q key mismatch between zh-CN (%d) and en (%d)", domain, len(zhKeys), len(enKeys))
		}
		if !reflect.DeepEqual(jaKeys, enKeys) {
			t.Errorf("domain %q key mismatch between ja (%d) and en (%d)", domain, len(jaKeys), len(enKeys))
		}

		allKeys := make(map[string]struct{}, len(enKeys))
		for _, k := range zhKeys {
			allKeys[k] = struct{}{}
		}
		for _, k := range jaKeys {
			allKeys[k] = struct{}{}
		}
		for _, k := range enKeys {
			allKeys[k] = struct{}{}
		}

		keys := make([]string, 0, len(allKeys))
		for k := range allKeys {
			keys = append(keys, k)
		}
		sort.Strings(keys)

		for _, k := range keys {
			vZH, okZH := zh[k]
			vJA, okJA := ja[k]
			vEN, okEN := en[k]
			if !okZH || strings.TrimSpace(vZH) == "" {
				t.Errorf("domain %q key %q missing or empty in zh-CN", domain, k)
			}
			if !okJA || strings.TrimSpace(vJA) == "" {
				t.Errorf("domain %q key %q missing or empty in ja", domain, k)
			}
			if !okEN || strings.TrimSpace(vEN) == "" {
				t.Errorf("domain %q key %q missing or empty in en", domain, k)
			}
			if !okZH || !okJA || !okEN {
				continue
			}

			verbsEN, err := extractFormatVerbs(vEN)
			if err != nil {
				t.Errorf("domain %q key %q invalid en format string %q: %v", domain, k, vEN, err)
				continue
			}
			verbsZH, err := extractFormatVerbs(vZH)
			if err != nil {
				t.Errorf("domain %q key %q invalid zh-CN format string %q: %v", domain, k, vZH, err)
				continue
			}
			verbsJA, err := extractFormatVerbs(vJA)
			if err != nil {
				t.Errorf("domain %q key %q invalid ja format string %q: %v", domain, k, vJA, err)
				continue
			}
			if !reflect.DeepEqual(verbsZH, verbsEN) {
				t.Errorf("domain %q key %q format verb mismatch zh-CN %v (%q) vs en %v (%q)", domain, k, verbsZH, vZH, verbsEN, vEN)
			}
			if !reflect.DeepEqual(verbsJA, verbsEN) {
				t.Errorf("domain %q key %q format verb mismatch ja %v (%q) vs en %v (%q)", domain, k, verbsJA, vJA, verbsEN, vEN)
			}
		}
	}
}
