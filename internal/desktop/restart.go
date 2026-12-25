package desktop

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/bailicode/lan-beam/internal/i18n"
)

const (
	restartHistoryEnvName    = "LANBEAM_RESTART_HISTORY"
	defaultAutoRestartMax    = 3
	defaultAutoRestartWindow = 60 * time.Second
)

// BuildRestartArgs returns a safe argv copy for self-restart.
// It always strips --https/-https so persisted config.json state takes precedence,
// and strips --tray/-tray when openWindow is true so the relaunched app shows its window.
func BuildRestartArgs(origArgs []string, openWindow bool) []string {
	var out []string
	for i := 0; i < len(origArgs); i++ {
		arg := origArgs[i]
		if arg == "--" {
			out = append(out, origArgs[i:]...)
			break
		}
		if isBoolFlagMatch(arg, "https") {
			continue
		}
		if openWindow && isBoolFlagMatch(arg, "tray") {
			continue
		}
		out = append(out, arg)
	}
	return out
}

func isBoolFlagMatch(arg, name string) bool {
	return arg == "--"+name ||
		arg == "-"+name ||
		strings.HasPrefix(arg, "--"+name+"=") ||
		strings.HasPrefix(arg, "-"+name+"=")
}

// EvaluateRestartBudget checks whether another automatic restart is allowed within window
// and returns the updated comma-separated Unix-second history env string.
func EvaluateRestartBudget(historyEnv string, now time.Time, maxCount int, window time.Duration) (bool, string) {
	if maxCount <= 0 {
		maxCount = defaultAutoRestartMax
	}
	if window <= 0 {
		window = defaultAutoRestartWindow
	}
	cutoff := now.Add(-window).Unix()
	maxValid := now.Add(5 * time.Second).Unix()

	var recent []string
	for _, part := range strings.Split(historyEnv, ",") {
		s := strings.TrimSpace(part)
		if s == "" {
			continue
		}
		ts, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			continue
		}
		if ts < cutoff || ts > maxValid {
			continue
		}
		recent = append(recent, strconv.FormatInt(ts, 10))
	}
	if len(recent) >= maxCount {
		return false, strings.Join(recent, ",")
	}
	recent = append(recent, strconv.FormatInt(now.Unix(), 10))
	return true, strings.Join(recent, ",")
}

func buildEnvWithRestartHistory(baseEnv []string, nextHistory string) []string {
	prefix := restartHistoryEnvName + "="
	out := make([]string, 0, len(baseEnv)+1)
	replaced := false
	for _, entry := range baseEnv {
		eq := strings.IndexByte(entry, '=')
		if eq > 0 && strings.EqualFold(entry[:eq], restartHistoryEnvName) {
			if !replaced {
				out = append(out, prefix+nextHistory)
				replaced = true
			}
			continue
		}
		out = append(out, entry)
	}
	if !replaced {
		out = append(out, prefix+nextHistory)
	}
	return out
}

// RelaunchSelf spawns a fresh copy of the current executable with a restart circuit breaker.
// Callers must release the TCP listener port and single-instance mutex before invoking RelaunchSelf.
func RelaunchSelf(origArgs []string, openWindow bool) error {
	allowed, nextHistory := EvaluateRestartBudget(
		os.Getenv(restartHistoryEnvName),
		time.Now(),
		defaultAutoRestartMax,
		defaultAutoRestartWindow,
	)
	lang := currentDesktopLanguage()
	if !allowed {
		return errors.New(i18n.T(lang, "desktop.err.restart_rate_limited", int(defaultAutoRestartWindow.Seconds()), defaultAutoRestartMax))
	}
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return fmt.Errorf("%s: %w", i18n.T(lang, "desktop.err.locate_executable"), err)
	}
	args := BuildRestartArgs(origArgs, openWindow)
	cmd := exec.Command(exePath, args...)
	cmd.Env = buildEnvWithRestartHistory(os.Environ(), nextHistory)
	if workDir, wdErr := os.Getwd(); wdErr == nil && workDir != "" {
		cmd.Dir = workDir
	} else {
		cmd.Dir = filepath.Dir(exePath)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "desktop.err.launch_process"), err)
	}
	return nil
}
