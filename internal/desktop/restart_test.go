package desktop

import (
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestBuildRestartArgs(t *testing.T) {
	orig := []string{
		"--portable",
		"--tray",
		"-tray=true",
		"--https",
		"-https=false",
		"--no-single-instance",
		"-p", "7010",
		"./share",
		"--",
		"--https",
		"--tray",
	}

	gotOpen := BuildRestartArgs(orig, true)
	wantOpen := []string{
		"--portable",
		"--no-single-instance",
		"-p", "7010",
		"./share",
		"--",
		"--https",
		"--tray",
	}
	if !reflect.DeepEqual(gotOpen, wantOpen) {
		t.Fatalf("BuildRestartArgs(openWindow=true) = %v, want %v", gotOpen, wantOpen)
	}

	gotKeepTray := BuildRestartArgs([]string{"--portable", "--tray", "--https=true", "-https", "./dir"}, false)
	wantKeepTray := []string{"--portable", "--tray", "./dir"}
	if !reflect.DeepEqual(gotKeepTray, wantKeepTray) {
		t.Fatalf("BuildRestartArgs(openWindow=false) = %v, want %v", gotKeepTray, wantKeepTray)
	}
}

func TestEvaluateRestartBudgetCircuitBreaker(t *testing.T) {
	base := time.Unix(1_700_000_000, 0)
	window := 60 * time.Second

	// 1st restart allowed
	ok, h := EvaluateRestartBudget("", base, 3, window)
	if !ok {
		t.Fatal("1st restart should be allowed")
	}

	// 2nd restart allowed
	ok, h = EvaluateRestartBudget(h, base.Add(10*time.Second), 3, window)
	if !ok {
		t.Fatal("2nd restart should be allowed")
	}

	// 3rd restart allowed
	ok, h = EvaluateRestartBudget(h, base.Add(20*time.Second), 3, window)
	if !ok {
		t.Fatal("3rd restart should be allowed")
	}

	// 4th restart within 60s window MUST be blocked (circuit breaker)
	ok, hBlocked := EvaluateRestartBudget(h, base.Add(30*time.Second), 3, window)
	if ok {
		t.Fatalf("4th restart within window must be blocked, got history=%q", hBlocked)
	}

	// After the earliest entry expires (>60s), restart is allowed again
	ok, hAfter := EvaluateRestartBudget(hBlocked, base.Add(61*time.Second), 3, window)
	if !ok {
		t.Fatalf("restart after window expiry should be allowed, got history=%q", hAfter)
	}
	if strings.Count(hAfter, ",") != 2 {
		t.Fatalf("expected pruned history with 3 timestamps, got %q", hAfter)
	}

	// Malformed and far-future entries are ignored safely
	dirty := "bad,notanumber," + "99999999999," + "1699999000"
	ok, hClean := EvaluateRestartBudget(dirty, base, 3, window)
	if !ok || hClean != "1700000000" {
		t.Fatalf("expected clean history after dropping invalid entries, got ok=%v history=%q", ok, hClean)
	}
}

func TestBuildEnvWithRestartHistory(t *testing.T) {
	base := []string{"FOO=bar", "lanbeam_restart_history=1,2", "PATH=/bin", "LANBEAM_RESTART_HISTORY=3"}
	got := buildEnvWithRestartHistory(base, "100,200")
	count := 0
	var val string
	for _, entry := range got {
		if strings.HasPrefix(strings.ToUpper(entry), restartHistoryEnvName+"=") {
			count++
			val = entry
		}
	}
	if count != 1 || val != restartHistoryEnvName+"=100,200" {
		t.Fatalf("expected single replaced history entry, got count=%d val=%q all=%v", count, val, got)
	}

	appended := buildEnvWithRestartHistory([]string{"A=1"}, "42")
	wantAppended := []string{"A=1", restartHistoryEnvName + "=42"}
	if !reflect.DeepEqual(appended, wantAppended) {
		t.Fatalf("expected appended entry %v, got %v", wantAppended, appended)
	}
}
