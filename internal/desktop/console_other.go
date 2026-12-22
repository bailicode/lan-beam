//go:build !windows

package desktop

// AttachParentConsole is a no-op outside Windows.
func AttachParentConsole() {}
