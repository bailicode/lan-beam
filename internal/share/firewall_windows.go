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
		return AnalyzeWindowsFirewallReader(profileStr, nil, exePath, port)
	}
	if err := rulesCmd.Start(); err != nil {
		return AnalyzeWindowsFirewallReader(profileStr, nil, exePath, port)
	}
	rep := AnalyzeWindowsFirewallReader(profileStr, stdout, exePath, port)
	_, _ = io.Copy(io.Discard, stdout)
	_ = stdout.Close()
	_ = rulesCmd.Wait()
	return rep
}

// ApplyFirewallAllow triggers a standard Windows UAC prompt ("runas") to clear any stale
// explicit block rule on exePath and add an inbound allow rule for profile=any.
func ApplyFirewallAllow(exePath string, _ int, report FirewallReport) error {
	if exePath == "" {
		return errors.New("无法确定当前可执行文件路径")
	}
	script := BuildWindowsFirewallFixScript(exePath, report.BlockRuleName)
	encoded := EncodePowerShellUTF16LE(script)
	return runElevatedPowerShell(encoded)
}

func runElevatedPowerShell(encoded string) error {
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
			return errors.New("用户取消了管理员授权 (UAC)")
		}
		return fmt.Errorf("触发 UAC 提权失败: %w", callErr)
	}
	if sei.hProcess == 0 {
		return nil
	}
	defer syscall.CloseHandle(sei.hProcess)

	waitRes, waitErr := syscall.WaitForSingleObject(sei.hProcess, 15000)
	if waitErr != nil {
		return fmt.Errorf("等待防火墙配置完成失败: %w", waitErr)
	}
	if waitRes == syscall.WAIT_TIMEOUT {
		return errors.New("等待防火墙配置超时")
	}

	var exitCode uint32
	if r, _, err := procGetExitCodeProc.Call(uintptr(sei.hProcess), uintptr(unsafe.Pointer(&exitCode))); r == 0 {
		return fmt.Errorf("读取提权进程退出码失败: %w", err)
	}
	if exitCode != 0 {
		return fmt.Errorf("netsh 执行失败（退出码 %d）", exitCode)
	}
	return nil
}
