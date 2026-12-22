//go:build windows

package desktop

import (
	"os"
	"syscall"
)

var procAttachConsole = kernel32DLL.NewProc("AttachConsole")

const attachParentProcess = ^uintptr(0) // (DWORD)-1

// AttachParentConsole attaches stdout/stderr/stdin to the parent console when a
// `-H=windowsgui` binary is invoked from a terminal with --cli, -v, or -h.
func AttachParentConsole() {
	r, _, _ := procAttachConsole.Call(attachParentProcess)
	if r == 0 {
		return
	}
	if conOut, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
		os.Stdout = conOut
		os.Stderr = conOut
	}
	if conIn, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
		os.Stdin = conIn
	}
	_ = syscall.Errno(0)
}
