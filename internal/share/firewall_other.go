//go:build !windows && !linux

package share

import (
	"errors"

	"github.com/bailicode/lan-beam/internal/i18n"
)

// DiagnoseLANFirewall is a no-op outside Windows and Linux.
func DiagnoseLANFirewall(exePath string, port int) FirewallReport {
	return DiagnoseLANFirewallForLang(exePath, port, "")
}

// DiagnoseLANFirewallForLang is a no-op outside Windows and Linux.
func DiagnoseLANFirewallForLang(_ string, _ int, _ string) FirewallReport {
	return FirewallReport{}
}

// ApplyFirewallAllow is unsupported outside Windows.
func ApplyFirewallAllow(exePath string, port int, report FirewallReport) error {
	return ApplyFirewallAllowForLang(exePath, port, report, "")
}

// ApplyFirewallAllowForLang returns a localized unsupported error outside Windows and Linux.
func ApplyFirewallAllowForLang(_ string, _ int, _ FirewallReport, lang string) error {
	return errors.New(i18n.T(lang, "firewall.err.unsupported"))
}
