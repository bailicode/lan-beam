//go:build !windows

package desktop

// SingleInstanceGuard is a no-op outside Windows.
type SingleInstanceGuard struct{}

// AcquireSingleInstance always succeeds outside Windows.
func AcquireSingleInstance() (*SingleInstanceGuard, bool) {
	return &SingleInstanceGuard{}, false
}

// Release is a no-op outside Windows.
func (g *SingleInstanceGuard) Release() {}
