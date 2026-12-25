package desktop

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/bailicode/lan-beam/internal/i18n"
)

const maxExtractedBinaryBytes = 150 << 20 // 150 MiB zip-bomb guard

// ExtractPortableBinaryFromZip safely extracts targetFileName (e.g. "LanBeam.exe") from zipPath
// into destPath while blocking Zip-Slip path traversal and oversized uncompressed entries.
func ExtractPortableBinaryFromZip(zipPath, targetFileName, destPath string) error {
	lang := currentDesktopLanguage()
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "desktop.err.open_update_zip"), err)
	}
	defer zr.Close()

	var matched *zip.File
	for _, f := range zr.File {
		if strings.Contains(f.Name, "..") || strings.HasPrefix(f.Name, "/") || strings.HasPrefix(f.Name, `\`) || strings.ContainsRune(f.Name, ':') {
			return errors.New(i18n.T(lang, "desktop.err.unsafe_zip_path", f.Name))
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
		return errors.New(i18n.T(lang, "desktop.err.zip_binary_missing", targetFileName))
	}
	if matched.UncompressedSize64 > maxExtractedBinaryBytes {
		return errors.New(i18n.T(lang, "desktop.err.zip_binary_too_large", targetFileName))
	}

	rc, err := matched.Open()
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "desktop.err.read_zip_binary", targetFileName), err)
	}
	defer rc.Close()

	if err := os.MkdirAll(filepath.Dir(destPath), 0o700); err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "desktop.err.create_staging_dir"), err)
	}
	out, err := os.OpenFile(destPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return fmt.Errorf("%s: %w", i18n.T(lang, "desktop.err.create_staged_binary"), err)
	}
	written, copyErr := io.Copy(out, io.LimitReader(rc, maxExtractedBinaryBytes+1))
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("%s: %w", i18n.T(lang, "desktop.err.extract_update_file"), copyErr)
	}
	if closeErr != nil {
		_ = os.Remove(destPath)
		return fmt.Errorf("%s: %w", i18n.T(lang, "desktop.err.save_staged_binary"), closeErr)
	}
	if written == 0 || written > maxExtractedBinaryBytes {
		_ = os.Remove(destPath)
		return errors.New(i18n.T(lang, "desktop.err.extracted_binary_size"))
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
