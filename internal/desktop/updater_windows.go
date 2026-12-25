//go:build windows

package desktop

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/bailicode/lan-beam/internal/share"
)

// InstallDownloadedUpdate applies a SHA-256 verified update package on Windows.
// Installer builds launch Setup.exe wizard; portable builds safely extract LanBeam.exe and
// swap it in place via a hidden UTF-8-BOM PowerShell helper while preserving data/.
func InstallDownloadedUpdate(req share.UpdateInstallRequest, origArgs []string, beforeExit func(), quitApp func()) error {
	if _, err := os.Stat(req.FilePath); err != nil {
		return fmt.Errorf("更新安装包不存在: %w", err)
	}

	if !req.Portable {
		if beforeExit != nil {
			beforeExit()
		}
		cmd := exec.Command(req.FilePath)
		cmd.Dir = filepath.Dir(req.FilePath)
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("启动安装向导失败: %w", err)
		}
		if quitApp != nil {
			quitApp()
		}
		return nil
	}

	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return fmt.Errorf("定位当前程序路径失败: %w", err)
	}
	stagingDir, err := os.MkdirTemp("", "lanbeam-apply-*")
	if err != nil {
		return fmt.Errorf("创建更新暂存目录失败: %w", err)
	}
	stagedExe := filepath.Join(stagingDir, "LanBeam.exe")
	if err := ExtractPortableBinaryFromZip(req.FilePath, "LanBeam.exe", stagedExe); err != nil {
		_ = os.RemoveAll(stagingDir)
		return err
	}
	scriptContent := BuildPortableReplacePowerShellScript(os.Getpid(), exePath, stagedExe, stagingDir, origArgs)
	scriptPath := filepath.Join(stagingDir, "apply-update.ps1")
	// Prefix UTF-8 BOM so Windows PowerShell 5.1 reads non-ASCII paths accurately.
	bom := []byte{0xEF, 0xBB, 0xBF}
	if err := os.WriteFile(scriptPath, append(bom, []byte(scriptContent)...), 0o600); err != nil {
		_ = os.RemoveAll(stagingDir)
		return fmt.Errorf("写入替换脚本失败: %w", err)
	}

	if beforeExit != nil {
		beforeExit()
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-WindowStyle", "Hidden", "-File", scriptPath)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("启动便携版替换脚本失败: %w", err)
	}
	if quitApp != nil {
		quitApp()
	}
	return nil
}
