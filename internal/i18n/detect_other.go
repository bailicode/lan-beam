//go:build !windows

package i18n

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

func detectOSLanguage() string {
	if norm, ok := Normalize(os.Getenv("LANBEAM_LANG")); ok {
		return norm
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if loc := ParsePOSIXLocale(os.Getenv(key)); loc != "" {
			return loc
		}
	}
	if raw := os.Getenv("LANGUAGE"); raw != "" {
		sawValid := false
		for _, part := range strings.Split(raw, ":") {
			trimmed := strings.TrimSpace(part)
			if idx := strings.IndexAny(trimmed, ".@"); idx >= 0 {
				trimmed = strings.TrimSpace(trimmed[:idx])
			}
			if trimmed == "" || strings.EqualFold(trimmed, "C") || strings.EqualFold(trimmed, "POSIX") {
				continue
			}
			sawValid = true
			if norm, ok := Normalize(trimmed); ok {
				return norm
			}
		}
		if sawValid {
			return LangEN
		}
	}
	if runtime.GOOS == "darwin" {
		ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
		defer cancel()
		if out, err := exec.CommandContext(ctx, "defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
			if loc := parseAppleLanguages(string(out)); loc != "" {
				return loc
			}
		}
	}
	return LangEN
}
