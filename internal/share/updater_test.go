package share

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSemVerAndSmartChannelMatching(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"v0.1.0-pre.1", "v0.1.0-pre.2", -1},
		{"v0.1.0-pre.1", "v0.1.0", -1},
		{"v0.1.0", "v0.1.0-pre.9", 1},
		{"v0.1.0", "v0.2.0", -1},
		{"v1.2.3+build.1", "1.2.3", 0},
		{"v1.2.3-alpha.1", "v1.2.3-beta.1", -1},
	}
	for _, tc := range cases {
		sa, okA := ParseSemVer(tc.a)
		sb, okB := ParseSemVer(tc.b)
		if !okA || !okB {
			t.Fatalf("failed to parse %q or %q", tc.a, tc.b)
		}
		if got := CompareSemVer(sa, sb); got != tc.want {
			t.Fatalf("CompareSemVer(%s, %s) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}

	releases := []githubRelease{
		{
			TagName:    "v0.2.0-beta.1",
			Prerelease: true,
			Assets: []githubAsset{
				{Name: "LanBeam-0.2.0-beta.1-windows-x64-Setup.exe", BrowserDownloadURL: "https://github.com/a"},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://github.com/s"},
			},
		},
		{
			TagName:    "v0.1.5",
			Prerelease: false,
			Assets: []githubAsset{
				{Name: "LanBeam-0.1.5-windows-x64-Setup.exe", BrowserDownloadURL: "https://github.com/a2"},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://github.com/s2"},
			},
		},
		{
			TagName:    "v0.9.0",
			Draft:      true,
			Prerelease: false,
			Assets: []githubAsset{
				{Name: "LanBeam-0.9.0-windows-x64-Setup.exe", BrowserDownloadURL: "https://github.com/draft"},
				{Name: "SHA256SUMS.txt", BrowserDownloadURL: "https://github.com/sdraft"},
			},
		},
	}

	// Stable channel ignores prerelease & draft -> selects v0.1.5.
	candStable, ok := selectBestRelease("0.1.0", releases, "windows", "amd64", false)
	if !ok || candStable.tag != "0.1.5" {
		t.Fatalf("stable channel got (%v, %+v), want 0.1.5", ok, candStable)
	}

	// Prerelease channel accepts newer prerelease & stable (ignores draft) -> selects v0.2.0-beta.1.
	candPre, ok := selectBestRelease("0.1.0-pre.1", releases, "windows", "amd64", false)
	if !ok || candPre.tag != "0.2.0-beta.1" {
		t.Fatalf("prerelease channel got (%v, %+v), want 0.2.0-beta.1", ok, candPre)
	}

	// Portable windows arm64 asset matching.
	if got := ExpectedReleaseAssets("1.2.3", "windows", "arm64", true); len(got) != 1 || got[0] != "LanBeam-1.2.3-windows-arm64-Portable.zip" {
		t.Fatalf("unexpected portable assets: %v", got)
	}
}

func TestUpdateIdleSchedulerPolicy(t *testing.T) {
	cfg := UpdateScheduleConfig{
		StartupDelay:    5 * time.Minute,
		NormalIdle:      3 * time.Minute,
		NormalInterval:  24 * time.Hour,
		DeepIdle:        30 * time.Minute,
		DeepInterval:    4 * time.Hour,
		MaxChecksPerDay: 3,
	}
	base := time.Date(2026, 12, 24, 10, 0, 0, 0, time.Local)

	// 1. Disabled -> never check.
	if ok, _ := ShouldRunIdleUpdateCheck(base.Add(time.Hour), IdleCheckInput{Enabled: false, StartedAt: base}, cfg); ok {
		t.Fatal("disabled updater must not check")
	}

	// 2. Startup grace (first 5 minutes) -> never check immediately.
	if ok, reason := ShouldRunIdleUpdateCheck(base.Add(4*time.Minute), IdleCheckInput{Enabled: true, StartedAt: base, LastActivityAt: base}, cfg); ok || reason != "startup_grace" {
		t.Fatalf("expected startup_grace block, got ok=%v reason=%q", ok, reason)
	}

	// 3. Active / busy -> never check.
	if ok, reason := ShouldRunIdleUpdateCheck(base.Add(10*time.Minute), IdleCheckInput{Enabled: true, Busy: true, StartedAt: base, LastActivityAt: base}, cfg); ok || reason != "busy" {
		t.Fatalf("expected busy block, got ok=%v reason=%q", ok, reason)
	}
	if ok, reason := ShouldRunIdleUpdateCheck(base.Add(10*time.Minute), IdleCheckInput{Enabled: true, StartedAt: base, LastActivityAt: base.Add(9 * time.Minute)}, cfg); ok || reason != "active" {
		t.Fatalf("expected active block, got ok=%v reason=%q", ok, reason)
	}

	// 4. First normal idle check after startup grace -> allowed.
	if ok, _ := ShouldRunIdleUpdateCheck(base.Add(10*time.Minute), IdleCheckInput{Enabled: true, StartedAt: base, LastActivityAt: base.Add(5 * time.Minute)}, cfg); !ok {
		t.Fatal("expected first idle check allowed")
	}

	// 5. Normal idle within 24h -> cooldown blocked.
	if ok, reason := ShouldRunIdleUpdateCheck(base.Add(2*time.Hour), IdleCheckInput{
		Enabled:        true,
		StartedAt:      base,
		LastActivityAt: base.Add(110 * time.Minute),
		LastCheckAt:    base.Add(10 * time.Minute),
		LastCheckDay:   "2026-12-24",
		ChecksToday:    1,
	}, cfg); ok || reason != "cooldown" {
		t.Fatalf("expected normal idle cooldown within 24h, got ok=%v reason=%q", ok, reason)
	}

	// 6. Very idle (>=30m) and >=4h since last check -> allowed (2nd check today).
	if ok, reason := ShouldRunIdleUpdateCheck(base.Add(5*time.Hour), IdleCheckInput{
		Enabled:        true,
		StartedAt:      base,
		LastActivityAt: base.Add(4 * time.Hour),
		LastCheckAt:    base.Add(10 * time.Minute),
		LastCheckDay:   "2026-12-24",
		ChecksToday:    1,
	}, cfg); !ok || reason != "deep_idle_recheck" {
		t.Fatalf("expected deep_idle_recheck allowed, got ok=%v reason=%q", ok, reason)
	}

	// 7. Paused state counts as very idle.
	if ok, reason := ShouldRunIdleUpdateCheck(base.Add(5*time.Hour), IdleCheckInput{
		Enabled:        true,
		Paused:         true,
		StartedAt:      base,
		LastActivityAt: base.Add(5 * time.Hour),
		LastCheckAt:    base.Add(10 * time.Minute),
		LastCheckDay:   "2026-12-24",
		ChecksToday:    1,
	}, cfg); !ok || reason != "deep_idle_recheck" {
		t.Fatalf("expected paused state to allow deep_idle_recheck, got ok=%v reason=%q", ok, reason)
	}

	// 8. Daily hard cap (3/day) -> blocked.
	if ok, reason := ShouldRunIdleUpdateCheck(base.Add(12*time.Hour), IdleCheckInput{
		Enabled:        true,
		Paused:         true,
		StartedAt:      base,
		LastActivityAt: base,
		LastCheckAt:    base.Add(6 * time.Hour),
		LastCheckDay:   "2026-12-24",
		ChecksToday:    3,
	}, cfg); ok || reason != "daily_cap" {
		t.Fatalf("expected daily_cap block, got ok=%v reason=%q", ok, reason)
	}

	// 9. Next calendar day resets daily cap -> allowed.
	nextDay := base.Add(25 * time.Hour)
	if ok, _ := ShouldRunIdleUpdateCheck(nextDay, IdleCheckInput{
		Enabled:        true,
		StartedAt:      base,
		LastActivityAt: base,
		LastCheckAt:    base.Add(12 * time.Hour),
		LastCheckDay:   "2026-12-24",
		ChecksToday:    3,
	}, cfg); !ok {
		t.Fatal("expected next day to reset daily cap")
	}
}

func TestUpdateStatusPollingDoesNotResetTrayIdleTimer(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/host/update/status", nil)
	if isTrackableActivityRequest(req) {
		t.Fatal("GET /api/host/update/status must NOT count as trackable activity (would defeat tray idle pause)")
	}
}

func TestUpdateDownloadSHA256AndSecurityGuards(t *testing.T) {
	// Strict production allowlist rejects HTTP, arbitrary domains, and lookalikes.
	if IsAllowedUpdateURL("http://api.github.com/repos/bailicode/lan-beam/releases", false) {
		t.Fatal("plain HTTP must be rejected in production")
	}
	if IsAllowedUpdateURL("https://evil.example.com/LanBeam.exe", false) {
		t.Fatal("untrusted host must be rejected")
	}
	if IsAllowedUpdateURL("https://github.com.evil.com/a", false) {
		t.Fatal("lookalike host must be rejected")
	}
	if !IsAllowedUpdateURL("https://objects.githubusercontent.com/pkg.zip", false) {
		t.Fatal("official GitHub release host should be allowed")
	}

	goodPayload := []byte("fake-verified-setup-exe-payload")
	goodSum := sha256.Sum256(goodPayload)
	goodHex := hex.EncodeToString(goodSum[:])
	assetName := "LanBeam-9.9.9-windows-x64-Setup.exe"

	var mu sync.Mutex
	tamper := false
	var apiSrv *httptest.Server
	apiSrv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/bailicode/lan-beam/releases":
			rels := []githubRelease{{
				TagName: "v9.9.9",
				Name:    "LanBeam v9.9.9",
				Body:    "Added awesome things",
				HTMLURL: apiSrv.URL + "/releases/v9.9.9",
				Assets: []githubAsset{
					{Name: assetName, Size: int64(len(goodPayload)), BrowserDownloadURL: apiSrv.URL + "/dl/" + assetName},
					{Name: "SHA256SUMS.txt", BrowserDownloadURL: apiSrv.URL + "/dl/SHA256SUMS.txt"},
				},
			}}
			_ = json.NewEncoder(w).Encode(rels)
		case "/dl/SHA256SUMS.txt":
			fmt.Fprintf(w, "%s  %s\n", goodHex, assetName)
		case "/dl/" + assetName:
			mu.Lock()
			tamp := tamper
			mu.Unlock()
			if tamp {
				_, _ = w.Write([]byte("TAMPERED-PAYLOAD"))
				return
			}
			_, _ = w.Write(goodPayload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer apiSrv.Close()

	cacheDir := t.TempDir()
	svc := NewUpdateService(UpdateServiceConfig{
		APIBase:        apiSrv.URL,
		AllowLoopback:  true,
		TargetOS:       "windows",
		TargetArch:     "amd64",
		Portable:       false,
		Enabled:        true,
		CurrentVersion: "0.1.0-pre.1",
		CacheDir:       cacheDir,
	})
	defer svc.Close()

	st := svc.Check(context.Background(), true)
	if !st.Available || st.LatestVersion != "9.9.9" || !st.CanInstall {
		t.Fatalf("expected available v9.9.9, got %+v", st)
	}

	// Tampered download MUST fail SHA-256 and delete temp file.
	mu.Lock()
	tamper = true
	mu.Unlock()
	if _, err := svc.StartDownload(context.Background()); err != nil {
		t.Fatalf("StartDownload tampered: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cur := svc.State()
		if cur.Status == "error" || cur.Status == "ready" {
			if cur.Status != "error" || !strings.Contains(cur.Error, "SHA-256") {
				t.Fatalf("expected SHA-256 error on tampered payload, got %+v", cur)
			}
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if entries, _ := os.ReadDir(cacheDir); len(entries) != 0 {
		t.Fatalf("tampered temp files must be deleted, found %v", entries)
	}

	// Valid download succeeds and exposes PreparedInstallRequest.
	mu.Lock()
	tamper = false
	mu.Unlock()
	if _, err := svc.StartDownload(context.Background()); err != nil {
		t.Fatalf("StartDownload valid: %v", err)
	}
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cur := svc.State()
		if cur.Status == "ready" {
			if cur.SHA256 != goodHex || !cur.Downloaded {
				t.Fatalf("unexpected ready state: %+v", cur)
			}
			break
		}
		if cur.Status == "error" {
			t.Fatalf("unexpected download error: %+v", cur)
		}
		time.Sleep(20 * time.Millisecond)
	}
	req, err := svc.PreparedInstallRequest()
	if err != nil || req.SHA256 != goodHex || req.Version != "9.9.9" {
		t.Fatalf("PreparedInstallRequest failed: req=%+v err=%v", req, err)
	}
}

func TestManagerUpdateEndpointsIsolationSSEAndFlow(t *testing.T) {
	payload := []byte("portable-zip-bytes")
	sum := sha256.Sum256(payload)
	sumHex := hex.EncodeToString(sum[:])
	assetName := "LanBeam-2.0.0-windows-x64-Portable.zip"

	var mockGH *httptest.Server
	mockGH = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/bailicode/lan-beam/releases":
			_ = json.NewEncoder(w).Encode([]githubRelease{{
				TagName: "v2.0.0",
				Name:    "LanBeam v2.0.0",
				Body:    "Release note line",
				HTMLURL: mockGH.URL + "/releases/v2.0.0",
				Assets: []githubAsset{
					{Name: assetName, Size: int64(len(payload)), BrowserDownloadURL: mockGH.URL + "/dl/" + assetName},
					{Name: "SHA256SUMS.txt", BrowserDownloadURL: mockGH.URL + "/dl/SHA256SUMS.txt"},
				},
			}})
		case "/dl/SHA256SUMS.txt":
			fmt.Fprintf(w, "%s  %s\n", sumHex, assetName)
		case "/dl/" + assetName:
			_, _ = w.Write(payload)
		default:
			http.NotFound(w, r)
		}
	}))
	defer mockGH.Close()

	installedCh := make(chan UpdateInstallRequest, 1)
	mgr, err := NewManager(Options{
		RootDir:        t.TempDir(),
		Host:           "127.0.0.1",
		Port:           0,
		Version:        "1.0.0",
		Portable:       true,
		UpdateCacheDir: t.TempDir(),
	}, true, HostActions{
		InstallUpdate: func(req UpdateInstallRequest) error {
			installedCh <- req
			return nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	mgr.ConfigureUpdaterForTest(mockGH.URL, UpdateScheduleConfig{
		StartupDelay:   time.Hour,
		PollTick:       time.Hour,
		NormalIdle:     time.Hour,
		NormalInterval: time.Hour,
		DeepIdle:       time.Hour,
		DeepInterval:   time.Hour,
	}, "windows", "amd64", true, time.Now)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	st, err := mgr.Start(ctx)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer mgr.Close()

	// Remote / unauthorized call must receive 403.
	unauthReq := httptest.NewRequest(http.MethodGet, "/api/host/update/status", nil)
	unauthReq.RemoteAddr = "192.168.1.99:5555"
	unauthRec := httptest.NewRecorder()
	mgr.Handler().ServeHTTP(unauthRec, unauthReq)
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("remote /api/host/update/status = %d, want 403", unauthRec.Code)
	}

	// Subscribe both host and remote SSE clients to verify host.update never leaks to remote.
	hostEvents := make(chan string, 16)
	remoteEvents := make(chan string, 16)
	listenSSE := func(withToken bool, ch chan string) func() {
		sCtx, sCancel := context.WithCancel(ctx)
		req, _ := http.NewRequestWithContext(sCtx, http.MethodGet, fmt.Sprintf("http://127.0.0.1:%d/api/events?clientId=%v", st.Port, withToken), nil)
		if withToken {
			req.Header.Set("X-LanBeam-Host-Token", mgr.HostToken())
		} else {
			// Use direct httptest server? Manager bound loopback only, so unauthenticated loopback without token is non-host!
		}
		go func() {
			resp, rErr := http.DefaultClient.Do(req)
			if rErr != nil {
				return
			}
			defer resp.Body.Close()
			sc := bufio.NewScanner(resp.Body)
			for sc.Scan() {
				line := sc.Text()
				if strings.HasPrefix(line, "event: ") {
					ch <- strings.TrimPrefix(line, "event: ")
				}
			}
		}()
		return sCancel
	}
	stopHostSSE := listenSSE(true, hostEvents)
	defer stopHostSSE()
	stopRemoteSSE := listenSSE(false, remoteEvents)
	defer stopRemoteSSE()
	time.Sleep(100 * time.Millisecond)

	// Host triggers check -> download -> install.
	base := fmt.Sprintf("http://127.0.0.1:%d", st.Port)
	doHost := func(method, path, body string) *http.Response {
		req, _ := http.NewRequest(method, base+path, strings.NewReader(body))
		req.Header.Set("X-LanBeam-Host-Token", mgr.HostToken())
		req.Header.Set("Content-Type", "application/json")
		resp, dErr := http.DefaultClient.Do(req)
		if dErr != nil {
			t.Fatalf("%s %s failed: %v", method, path, dErr)
		}
		return resp
	}

	chkResp := doHost(http.MethodPost, "/api/host/update/check", "")
	_ = chkResp.Body.Close()
	if chkResp.StatusCode != http.StatusOK {
		t.Fatalf("check status = %d", chkResp.StatusCode)
	}

	dlResp := doHost(http.MethodPost, "/api/host/update/download", "")
	_ = dlResp.Body.Close()
	if dlResp.StatusCode != http.StatusOK {
		t.Fatalf("download status = %d", dlResp.StatusCode)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if mgr.UpdateService().State().Status == "ready" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	// Skip then un-skip isn't needed; verify skip marks Skipped=true.
	skipResp := doHost(http.MethodPost, "/api/host/update/skip", `{"version":"2.0.0"}`)
	var skipSt UpdateState
	_ = json.NewDecoder(skipResp.Body).Decode(&skipSt)
	_ = skipResp.Body.Close()
	if !skipSt.Skipped {
		t.Fatalf("expected skipped=true, got %+v", skipSt)
	}

	instResp := doHost(http.MethodPost, "/api/host/update/install", "")
	_ = instResp.Body.Close()
	if instResp.StatusCode != http.StatusOK {
		t.Fatalf("install status = %d", instResp.StatusCode)
	}

	select {
	case req := <-installedCh:
		if req.Version != "2.0.0" || !req.Portable || req.SHA256 != sumHex {
			t.Fatalf("unexpected install req: %+v", req)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for InstallUpdate hook")
	}

	// Host SSE must have seen host.update; non-host SSE must NOT.
	sawHostUpdate := false
	for {
		select {
		case ev := <-hostEvents:
			if ev == "host.update" {
				sawHostUpdate = true
			}
		default:
			goto doneHost
		}
	}
doneHost:
	if !sawHostUpdate {
		t.Fatal("expected host SSE to receive host.update")
	}
	for {
		select {
		case ev := <-remoteEvents:
			if ev == "host.update" {
				t.Fatal("non-host SSE leaked host.update event")
			}
		default:
			goto doneRemote
		}
	}
doneRemote:
}

func TestEmbeddedWebUIUpdateGuardrails(t *testing.T) {
	htmlBytes, err := webFS.ReadFile("web/index.html")
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	appBytes, err := webFS.ReadFile("web/app.js")
	if err != nil {
		t.Fatalf("read app.js: %v", err)
	}
	for _, needle := range []string{
		`id="host-update-btn"`,
		`id="host-update-modal"`,
		`id="hs-auto-update"`,
		`id="about-check-update-btn"`,
		`id="update-action-btn"`,
		`id="update-skip-btn"`,
	} {
		if !strings.Contains(string(htmlBytes), needle) {
			t.Fatalf("index.html missing %q", needle)
		}
	}
	for _, needle := range []string{
		`host.update`,
		`/api/host/update/status`,
		`/api/host/update/check`,
		`/api/host/update/download`,
		`/api/host/update/install`,
		`/api/host/update/skip`,
		`autoUpdate`,
	} {
		if !strings.Contains(string(appBytes), needle) {
			t.Fatalf("app.js missing %q", needle)
		}
	}
}
