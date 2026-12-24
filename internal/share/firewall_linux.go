//go:build linux

package share

import (
	"context"
	"errors"
	"os/exec"
	"time"

	"github.com/bailicode/lan-beam/internal/i18n"
)

// DiagnoseLANFirewall inspects ufw and firewalld on Linux via read-only commands.
func DiagnoseLANFirewall(exePath string, port int) FirewallReport {
	return DiagnoseLANFirewallForLang(exePath, port, "")
}

// DiagnoseLANFirewallForLang inspects ufw and firewalld on Linux and formats Reason in lang.
func DiagnoseLANFirewallForLang(_ string, port int, lang string) FirewallReport {
	var ufwOut, fwState, fwPorts string

	if _, err := exec.LookPath("ufw"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		out, _ := exec.CommandContext(ctx, "ufw", "status").Output()
		cancel()
		ufwOut = string(out)
	}

	if _, err := exec.LookPath("firewall-cmd"); err == nil {
		ctx1, cancel1 := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		out1, _ := exec.CommandContext(ctx1, "firewall-cmd", "--state").Output()
		cancel1()
		fwState = string(out1)

		ctx2, cancel2 := context.WithTimeout(context.Background(), 1500*time.Millisecond)
		out2, _ := exec.CommandContext(ctx2, "firewall-cmd", "--list-ports").Output()
		cancel2()
		fwPorts = string(out2)
	}

	return AnalyzeLinuxFirewallForLang(ufwOut, fwState, fwPorts, port, lang)
}

// ApplyFirewallAllow is not automated on Linux; users should run the printed sudo command.
func ApplyFirewallAllow(exePath string, port int, report FirewallReport) error {
	return ApplyFirewallAllowForLang(exePath, port, report, "")
}

// ApplyFirewallAllowForLang returns a localized instruction error on Linux.
func ApplyFirewallAllowForLang(_ string, _ int, _ FirewallReport, lang string) error {
	return errors.New(i18n.T(lang, "firewall.err.linux_manual"))
}
