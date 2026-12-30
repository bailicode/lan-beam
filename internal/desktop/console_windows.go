//go:build windows

package desktop

import (
	"os"
	"syscall"
)

var (
	procAttachConsole = kernel32DLL.NewProc("AttachConsole")
	procAllocConsole  = kernel32DLL.NewProc("AllocConsole")
)

const attachParentProcess = ^uintptr(0) // (DWORD)-1

func stdHandleValid(id int) bool {
	h, err := syscall.GetStdHandle(id)
	return err == nil && h != 0 && h != syscall.InvalidHandle
}

func bindConsoleHandles(hasOut, hasErr, hasIn bool) {
	if !hasOut || !hasErr {
		if conOut, err := os.OpenFile("CONOUT$", os.O_WRONLY, 0); err == nil {
			if !hasOut {
				os.Stdout = conOut
			}
			if !hasErr {
				os.Stderr = conOut
			}
		}
	}
	if !hasIn {
		if conIn, err := os.OpenFile("CONIN$", os.O_RDONLY, 0); err == nil {
			os.Stdin = conIn
		}
	}
}

// AttachParentConsole attaches stdout/stderr/stdin to the parent console when a
// `-H=windowsgui` binary has no valid standard handles (no redirection), so
// redirected output (`LanBeam.exe -h > help.txt`) is preserved.
func AttachParentConsole() {
	hasOut := stdHandleValid(syscall.STD_OUTPUT_HANDLE)
	hasErr := stdHandleValid(syscall.STD_ERROR_HANDLE)
	hasIn := stdHandleValid(syscall.STD_INPUT_HANDLE)
	if hasOut && hasErr {
		return
	}
	r, _, _ := procAttachConsole.Call(attachParentProcess)
	if r == 0 {
		return
	}
	bindConsoleHandles(hasOut, hasErr, hasIn)
}

// EnsureConsoleForCLI is used for help/version/CLI paths: when no parent console
// exists and output was not redirected, allocate a console window so the user
// can actually see the help/version output.
func EnsureConsoleForCLI() {
	AttachParentConsole()
	if stdHandleValid(syscall.STD_OUTPUT_HANDLE) && stdHandleValid(syscall.STD_ERROR_HANDLE) {
		return
	}
	if r, _, _ := procAllocConsole.Call(); r == 0 {
		return
	}
	bindConsoleHandles(false, false, false)
}
