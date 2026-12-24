//go:build !windows

package desktop

// EnsureStandardUserForDesktop is a no-op outside Windows.
func EnsureStandardUserForDesktop(_ bool, _ []string) bool {
	return false
}
