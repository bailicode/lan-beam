package i18n

import (
	"math"
	"sort"
	"strconv"
	"strings"
)

const (
	// LangZH is the canonical Simplified Chinese locale code.
	LangZH = "zh-CN"
	// LangJA is the canonical Japanese locale code.
	LangJA = "ja"
	// LangEN is the canonical English locale code.
	LangEN = "en"

	// DefaultTitleZH is the default application title in Simplified Chinese.
	DefaultTitleZH = "LanBeam · 局域网快传"
	// DefaultTitleJA is the default application title in Japanese.
	DefaultTitleJA = "LanBeam · LAN 高速共有"
	// DefaultTitleEN is the default application title in English.
	DefaultTitleEN = "LanBeam · LAN Fast Share"
	// LegacyDefaultTitle is the retired v1 default title recognized as non-custom.
	LegacyDefaultTitle = "百里工具箱-共享"
)

// Supported lists all supported canonical language codes in display order.
var Supported = []string{LangZH, LangJA, LangEN}

// detectOSFunc is a package test hook overriding OS language detection.
var detectOSFunc = detectOSLanguage

// Normalize maps a language tag or alias to a canonical code ("zh-CN", "ja", or "en").
func Normalize(raw string) (string, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.ReplaceAll(s, "_", "-")
	switch {
	case s == "zh" || strings.HasPrefix(s, "zh-"):
		return LangZH, true
	case s == "ja" || s == "jp" || strings.HasPrefix(s, "ja-"):
		return LangJA, true
	case s == "en" || strings.HasPrefix(s, "en-"):
		return LangEN, true
	default:
		return "", false
	}
}

// DetectOSLanguage detects the active operating system UI language, falling back to LangEN.
func DetectOSLanguage() string {
	fn := detectOSFunc
	if fn == nil {
		fn = detectOSLanguage
	}
	if norm, ok := Normalize(fn()); ok {
		return norm
	}
	return LangEN
}

// Resolve resolves an explicit language setting ("", "auto", or tag) to a canonical locale.
func Resolve(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" || strings.EqualFold(s, "auto") {
		return DetectOSLanguage()
	}
	if norm, ok := Normalize(s); ok {
		return norm
	}
	return LangEN
}

// FromAcceptLanguage selects the best supported locale from an HTTP Accept-Language header.
// Tags are evaluated in descending q-weight order (skipping q=0). If the header contains
// non-empty tags and none match a supported language, LangEN is returned. If the header is
// empty, Resolve(fallback) is returned when fallback is non-empty, otherwise LangEN.
func FromAcceptLanguage(header, fallback string) string {
	type langPref struct {
		tag string
		q   float64
	}
	var prefs []langPref
	sawAnyTag := false

	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		segments := strings.Split(part, ";")
		tag := strings.TrimSpace(segments[0])
		if tag == "" {
			continue
		}
		sawAnyTag = true
		q := 1.0
		validQ := true
		for _, param := range segments[1:] {
			param = strings.TrimSpace(param)
			if param == "" {
				continue
			}
			k, v, ok := strings.Cut(param, "=")
			if !ok {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(k), "q") {
				parsed, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
				if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) || parsed < 0 || parsed > 1 {
					validQ = false
					break
				}
				q = parsed
			}
		}
		if !validQ || q <= 0 {
			continue
		}
		prefs = append(prefs, langPref{tag: tag, q: q})
	}

	if !sawAnyTag {
		if strings.TrimSpace(fallback) != "" {
			return Resolve(fallback)
		}
		return LangEN
	}

	sort.SliceStable(prefs, func(i, j int) bool {
		return prefs[i].q > prefs[j].q
	})
	for _, p := range prefs {
		if norm, ok := Normalize(p.tag); ok {
			return norm
		}
	}
	return LangEN
}

// DefaultTitle returns the localized default title for lang.
// An empty lang preserves legacy DefaultTitleZH compatibility.
func DefaultTitle(lang string) string {
	if strings.TrimSpace(lang) == "" {
		return DefaultTitleZH
	}
	norm, ok := Normalize(lang)
	if !ok {
		return DefaultTitleEN
	}
	switch norm {
	case LangZH:
		return DefaultTitleZH
	case LangJA:
		return DefaultTitleJA
	default:
		return DefaultTitleEN
	}
}

// IsDefaultTitle reports whether title is empty or matches one of the built-in default titles.
func IsDefaultTitle(title string) bool {
	switch strings.TrimSpace(title) {
	case "", DefaultTitleZH, DefaultTitleJA, DefaultTitleEN, LegacyDefaultTitle:
		return true
	default:
		return false
	}
}

// ResolveTitle returns the localized default title when title is empty or a built-in default,
// or the trimmed custom title otherwise.
func ResolveTitle(title, lang string) string {
	if IsDefaultTitle(title) {
		return DefaultTitle(Resolve(lang))
	}
	return strings.TrimSpace(title)
}

// LangIDToLocale maps a Windows LANGID to a canonical locale using PRIMARYLANGID (low 10 bits).
func LangIDToLocale(langID uint16) string {
	switch langID & 0x03FF {
	case 0x04: // LANG_CHINESE
		return LangZH
	case 0x11: // LANG_JAPANESE
		return LangJA
	default:
		return LangEN
	}
}

// ParsePOSIXLocale parses a POSIX locale string (e.g. "zh_CN.UTF-8", "ja_JP@euro") into a
// canonical locale, returning "" for empty, "C", or "POSIX" values so callers can fall through.
func ParsePOSIXLocale(val string) string {
	s := strings.TrimSpace(val)
	if s == "" {
		return ""
	}
	if idx := strings.IndexAny(s, ".@"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if s == "" || strings.EqualFold(s, "C") || strings.EqualFold(s, "POSIX") {
		return ""
	}
	if norm, ok := Normalize(s); ok {
		return norm
	}
	return LangEN
}

// parseAppleLanguages extracts the highest-priority supported locale from
// `defaults read -g AppleLanguages` output.
func parseAppleLanguages(output string) string {
	sawAny := false
	for _, line := range strings.Split(output, "\n") {
		for _, tok := range strings.Split(line, ",") {
			cleaned := strings.TrimSpace(tok)
			cleaned = strings.Trim(cleaned, "()\"' \t\r")
			if cleaned == "" {
				continue
			}
			sawAny = true
			if norm, ok := Normalize(cleaned); ok {
				return norm
			}
		}
	}
	if sawAny {
		return LangEN
	}
	return ""
}
