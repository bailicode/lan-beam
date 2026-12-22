//go:build windows

package desktop

import "testing"

func TestSingleInstanceMutex(t *testing.T) {
	const testMutex = `Local\LANBeam_Test_SingleInstance_Mutex_v1`
	g1, dup1 := acquireNamedMutex(testMutex, false)
	if dup1 || g1 == nil {
		t.Fatalf("first acquire should succeed, got dup=%v guard=%v", dup1, g1)
	}
	defer g1.Release()

	g2, dup2 := acquireNamedMutex(testMutex, false)
	if !dup2 || g2 != nil {
		if g2 != nil {
			g2.Release()
		}
		t.Fatalf("second acquire should report duplicate, got dup=%v guard=%v", dup2, g2)
	}

	g1.Release()

	g3, dup3 := acquireNamedMutex(testMutex, false)
	if dup3 || g3 == nil {
		t.Fatalf("acquire after release should succeed, got dup=%v guard=%v", dup3, g3)
	}
	g3.Release()
}
