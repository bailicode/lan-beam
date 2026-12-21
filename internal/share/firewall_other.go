//go:build !windows && !linux

package share

import "errors"

// DiagnoseLANFirewall is a no-op outside Windows and Linux.
func DiagnoseLANFirewall(_ string, _ int) FirewallReport {
	return FirewallReport{}
}

// ApplyFirewallAllow is unsupported outside Windows.
func ApplyFirewallAllow(_ string, _ int, _ FirewallReport) error {
	return errors.New("当前系统不支持自动放行防火墙")
}
