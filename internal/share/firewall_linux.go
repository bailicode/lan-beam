//go:build linux

package share

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

// DiagnoseLANFirewall inspects ufw and firewalld on Linux via read-only commands.
func DiagnoseLANFirewall(_ string, port int) FirewallReport {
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

	return AnalyzeLinuxFirewall(ufwOut, fwState, fwPorts, port)
}

// ApplyFirewallAllow is not automated on Linux; users should run the printed sudo command.
func ApplyFirewallAllow(_ string, _ int, _ FirewallReport) error {
	return errors.New("Linux 请手动执行提示中的 sudo ufw / sudo firewall-cmd 放行命令")
}
