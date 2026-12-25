//go:build !windows

package desktop

import (
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/bailicode/lan-beam/internal/share"
)

// InstallDownloadedUpdate opens the verified package (or its parent directory for Linux archives)
// so macOS and Linux users can complete installation safely.
func InstallDownloadedUpdate(req share.UpdateInstallRequest, _ []string, _, _ func()) error {
	target := req.FilePath
	if runtime.GOOS != "darwin" && (strings.HasSuffix(strings.ToLower(target), ".tar.gz") || strings.HasSuffix(strings.ToLower(target), ".zip")) {
		target = filepath.Dir(target)
	}
	var cmd *exec.Cmd
	if runtime.GOOS == "darwin" {
		cmd = exec.Command("open", target)
	} else {
		cmd = exec.Command("xdg-open", target)
	}
	return cmd.Start()
}
