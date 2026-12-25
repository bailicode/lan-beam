package desktop

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

const maxExtractedBinaryBytes = 150 << 20 // 150 MiB zip-bomb guard

// ExtractPortableBinaryFromZip safely extracts targetFileName (e.g. "LanBeam.exe") from zipPath
// into destPath while blocking Zip-Slip path traversal and oversized uncompressed entries.
func ExtractPortableBinaryFromZip(zipPath, targetFileName, destPath string) error {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("打开更新压缩包失败: %w", err)
	}
	defer zr.Close()

	var matched *zip.File
	for _, f := range zr.File {
		if strings.Contains(f.Name, "..") || strings.HasPrefix(f.Name, "/") || strings.HasPrefix(f.Name, `\`) || strings.ContainsRune(f.Name, ':') {
			return fmt.Errorf("更新包包含不安全路径: %q", f.Name)
		}
		if f.FileInfo().IsDir() {
			continue
		}
		clean := filepath.Base(strings.ReplaceAll(f.Name, "\\", "/"))
		if strings.EqualFold(clean, targetFileName) {
			matched = f
			break
		}
	}
	if matched == nil {
		return fmt.Errorf("更新包中未找到 %s", targetFileName)
	}
	if matched.UncompressedSize64 > maxExtractedBinaryBytes {
		return fmt.Errorf("更新包内 %s 体积超出安全上限", targetFileName)
	}

	rc, err := matched.Open()
	if err != nil {
		return fmt.Errorf("读取更新包内 %s 失败: %w", targetFileName, err)
	}
	defer rc.Close()

	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return fmt.Errorf("创建暂存目录失败: %w", err)
	}
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("创建暂存程序失败: %w", err)
	}
	written, copyErr := io.Copy(out, io.LimitReader(rc, maxExtractedBinaryBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("解压更新文件失败: %w", copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("保存暂存程序失败: %w", closeErr)
	}
	if written == 0 || written > maxExtractedBinaryBytes {
		_ = os.Remove(destPath)
		return errors.New("解压后的程序体积异常")
	}
	return nil
}

func psSingleQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// BuildPortableReplacePowerShellScript produces a self-contained PowerShell script that waits for
// oldPID to exit, swaps currentExe with newExe (rolling back automatically on failure), relaunches
// currentExe with sanitized restart args, and cleans up temporary staging files.
func BuildPortableReplacePowerShellScript(oldPID int, currentExe, newExe, stagingDir string, restartArgs []string) string {
	cleanArgs := BuildRestartArgs(restartArgs, true)
	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Stop'\r\n")
	fmt.Fprintf(&b, "$oldPid = %d\r\n", oldPID)
	fmt.Fprintf(&b, "$currentExe = %s\r\n", psSingleQuote(currentExe))
	fmt.Fprintf(&b, "$newExe = %s\r\n", psSingleQuote(newExe))
	fmt.Fprintf(&b, "$stagingDir = %s\r\n", psSingleQuote(stagingDir))
	b.WriteString("$backupExe = $currentExe + '.old'\r\n")
	b.WriteString("Wait-Process -Id $oldPid -Timeout 15 -ErrorAction SilentlyContinue\r\n")
	b.WriteString("Start-Sleep -Milliseconds 300\r\n")
	b.WriteString("if (Test-Path -LiteralPath $backupExe) { Remove-Item -LiteralPath $backupExe -Force -ErrorAction SilentlyContinue }\r\n")
	b.WriteString("try {\r\n")
	b.WriteString("  Move-Item -LiteralPath $currentExe -Destination $backupExe -Force\r\n")
	b.WriteString("  Move-Item -LiteralPath $newExe -Destination $currentExe -Force\r\n")
	b.WriteString("} catch {\r\n")
	b.WriteString("  if ((Test-Path -LiteralPath $backupExe) -and -not (Test-Path -LiteralPath $currentExe)) {\r\n")
	b.WriteString("    Move-Item -LiteralPath $backupExe -Destination $currentExe -Force -ErrorAction SilentlyContinue\r\n")
	b.WriteString("  }\r\n")
	b.WriteString("  throw\r\n")
	b.WriteString("}\r\n")
	b.WriteString("Remove-Item -LiteralPath $backupExe -Force -ErrorAction SilentlyContinue\r\n")
	if len(cleanArgs) > 0 {
		quoted := make([]string, len(cleanArgs))
		for i, a := range cleanArgs {
			quoted[i] = psSingleQuote(a)
		}
		fmt.Fprintf(&b, "Start-Process -FilePath $currentExe -ArgumentList @(%s)\r\n", strings.Join(quoted, ", "))
	} else {
		b.WriteString("Start-Process -FilePath $currentExe\r\n")
	}
	b.WriteString("Remove-Item -LiteralPath $stagingDir -Recurse -Force -ErrorAction SilentlyContinue\r\n")
	return b.String()
}
