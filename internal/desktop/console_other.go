//go:build !windows

package desktop

// AttachParentConsole is a no-op outside Windows.
func AttachParentConsole() {}

// EnsureConsoleForCLI is a no-op outside Windows (CLI/help output already uses
// the standard streams of the host terminal).
func EnsureConsoleForCLI() {}
