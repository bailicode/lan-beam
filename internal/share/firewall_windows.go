//go:build windows

package share

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"syscall"
	"time"
	"unsafe"

	"github.com/bailicode/lan-beam/internal/i18n"
)

const (
	seeMaskNoCloseProcess = 0x00000040
	swHide                = 0
	errCancelled          = syscall.Errno(1223)
)

type shellExecuteInfoW struct {
	cbSize         uint32
	fMask          uint32
	hwnd           uintptr
	lpVerb         *uint16
	lpFile         *uint16
	lpParameters   *uint16
	lpDirectory    *uint16
	nShow          int32
	hInstApp       uintptr
	lpIDList       uintptr
	lpClass        *uint16
	hkeyClass      uintptr
	dwHotKey       uint32
	hIconOrMonitor uintptr
	hProcess       syscall.Handle
}

var (
	shell32DLL          = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteExW = shell32DLL.NewProc("ShellExecuteExW")
	kernel32DLL         = syscall.NewLazyDLL("kernel32.dll")
	procGetExitCodeProc = kernel32DLL.NewProc("GetExitCodeProcess")
)

// DiagnoseLANFirewall inspects Windows Defender Firewall via read-only netsh queries.
func DiagnoseLANFirewall(exePath string, port int) FirewallReport {
	return DiagnoseLANFirewallForLang(exePath, port, "")
}

// DiagnoseLANFirewallForLang inspects Windows Defender Firewall and formats Reason in lang.
func DiagnoseLANFirewallForLang(exePath string, port int, lang string) FirewallReport {
	profCtx, profCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer profCancel()
	profCmd := exec.CommandContext(profCtx, "netsh", "advfirewall", "show", "currentprofile")
	profCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	profileOut, err := profCmd.Output()
	if err != nil {
		return FirewallReport{}
	}
	profileStr := string(profileOut)
	if profile, stateOn, _, _ := parseCurrentProfile(profileStr); !stateOn {
		return FirewallReport{Blocked: false, Profile: profile}
	}

	rulesCtx, rulesCancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer rulesCancel()
	rulesCmd := exec.CommandContext(rulesCtx, "netsh", "advfirewall", "firewall", "show", "rule", "name=all", "dir=in", "verbose")
	rulesCmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	stdout, err := rulesCmd.StdoutPipe()
	if err != nil {
		return AnalyzeWindowsFirewallReaderForLang(profileStr, nil, exePath, port, lang)
	}
	if err := rulesCmd.Start(); err != nil {
		return AnalyzeWindowsFirewallReaderForLang(profileStr, nil, exePath, port, lang)
	}
	rep := AnalyzeWindowsFirewallReaderForLang(profileStr, stdout, exePath, port, lang)
	_, _ = io.Copy(io.Discard, stdout)
	_ = stdout.Close()
	_ = rulesCmd.Wait()
	return rep
}

// ApplyFirewallAllow triggers a standard Windows UAC prompt ("runas") to clear any stale
// explicit block rule on exePath and add an inbound allow rule for profile=any.
func ApplyFirewallAllow(exePath string, port int, report FirewallReport) error {
	return ApplyFirewallAllowForLang(exePath, port, report, "")
}

// ApplyFirewallAllowForLang triggers a standard Windows UAC prompt ("runas") and localizes error messages in lang.
func ApplyFirewallAllowForLang(exePath string, _ int, report FirewallReport, lang string) error {
	resolvedLang := i18n.Resolve(lang)
	if exePath == "" {
		return errors.New(i18n.T(resolvedLang, "firewall.err.no_exe_path"))
	}
	script := BuildWindowsFirewallFixScript(exePath, report.BlockRuleName)
	encoded := EncodePowerShellUTF16LE(script)
	return runElevatedPowerShell(encoded, resolvedLang)
}

func runElevatedPowerShell(encoded, lang string) error {
	verb, err := syscall.UTF16PtrFromString("runas")
	if err != nil {
		return err
	}
	file, err := syscall.UTF16PtrFromString("powershell.exe")
	if err != nil {
		return err
	}
	params, err := syscall.UTF16PtrFromString("-NoProfile -NonInteractive -WindowStyle Hidden -EncodedCommand " + encoded)
	if err != nil {
		return err
	}

	sei := shellExecuteInfoW{
		cbSize:       uint32(unsafe.Sizeof(shellExecuteInfoW{})),
		fMask:        seeMaskNoCloseProcess,
		lpVerb:       verb,
		lpFile:       file,
		lpParameters: params,
		nShow:        swHide,
	}

	r1, _, callErr := procShellExecuteExW.Call(uintptr(unsafe.Pointer(&sei)))
	if r1 == 0 {
		if errors.Is(callErr, errCancelled) {
			return errors.New(i18n.T(lang, "firewall.err.uac_canceled"))
		}
		return fmt.Errorf("%s: %w", i18n.T(lang, "firewall.err.uac_trigger_failed"), callErr)
	}
	if sei.hProcess == 0 {
		return nil
	}
	defer syscall.CloseHandle(sei.hProcess)

	waitRes, waitErr := syscall.WaitForSingleObject(sei.hProcess, 15000)
	if waitErr != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "firewall.err.wait_failed"), waitErr)
	}
	if waitRes == syscall.WAIT_TIMEOUT {
		return errors.New(i18n.T(lang, "firewall.err.wait_timeout"))
	}

	var exitCode uint32
	if r, _, err := procGetExitCodeProc.Call(uintptr(sei.hProcess), uintptr(unsafe.Pointer(&exitCode))); r == 0 {
		return fmt.Errorf("%s: %w", i18n.T(lang, "firewall.err.exit_code_read_failed"), err)
	}
	if exitCode != 0 {
		return errors.New(i18n.T(lang, "firewall.err.netsh_failed", exitCode))
	}
	return nil
}
