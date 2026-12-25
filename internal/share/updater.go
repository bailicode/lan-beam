package share

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bailicode/lan-beam/internal/i18n"
)

const (
	// DefaultUpdateRepo is the official GitHub repository queried for releases.
	DefaultUpdateRepo = "bailicode/lan-beam"
	// DefaultUpdateAPIBase is the GitHub REST API origin.
	DefaultUpdateAPIBase = "https://api.github.com"

	DefaultUpdateStartupDelay    = 5 * time.Minute
	DefaultUpdateNormalIdle      = 3 * time.Minute
	DefaultUpdateNormalInterval  = 24 * time.Hour
	DefaultUpdateDeepIdle        = 30 * time.Minute
	DefaultUpdateDeepInterval    = 4 * time.Hour
	DefaultUpdateMaxChecksPerDay = 3
	DefaultUpdatePollTick        = 1 * time.Minute

	maxUpdateRedirects   = 5
	maxUpdateAssetBytes  = 200 << 20 // 200 MiB safety cap
	maxSHA256SumsBytes   = 1 << 20   // 1 MiB safety cap
	maxUpdateNotesRunes  = 6000
	updateProgressWindow = 200 * time.Millisecond
)

var allowedUpdateHosts = map[string]bool{
	"api.github.com":                        true,
	"github.com":                            true,
	"objects.githubusercontent.com":         true,
	"release-assets.githubusercontent.com":  true,
	"github-releases.githubusercontent.com": true,
}

// UpdateScheduleConfig controls the quiet idle check cadence.
type UpdateScheduleConfig struct {
	StartupDelay    time.Duration
	NormalIdle      time.Duration
	NormalInterval  time.Duration
	DeepIdle        time.Duration
	DeepInterval    time.Duration
	PollTick        time.Duration
	MaxChecksPerDay int
}

func (c UpdateScheduleConfig) withDefaults() UpdateScheduleConfig {
	if c.StartupDelay <= 0 {
		c.StartupDelay = DefaultUpdateStartupDelay
	}
	if c.NormalIdle <= 0 {
		c.NormalIdle = DefaultUpdateNormalIdle
	}
	if c.NormalInterval <= 0 {
		c.NormalInterval = DefaultUpdateNormalInterval
	}
	if c.DeepIdle <= 0 {
		c.DeepIdle = DefaultUpdateDeepIdle
	}
	if c.DeepInterval <= 0 {
		c.DeepInterval = DefaultUpdateDeepInterval
	}
	if c.PollTick <= 0 {
		c.PollTick = DefaultUpdatePollTick
	}
	if c.MaxChecksPerDay <= 0 {
		c.MaxChecksPerDay = DefaultUpdateMaxChecksPerDay
	}
	return c
}

// UpdateState summarizes the live software update status exposed only to the authorized host UI.
type UpdateState struct {
	Enabled         bool   `json:"enabled"`
	Status          string `json:"status"` // idle | checking | up_to_date | available | downloading | verifying | ready | installing | error
	Available       bool   `json:"available"`
	CurrentVersion  string `json:"currentVersion"`
	LatestVersion   string `json:"latestVersion,omitempty"`
	ReleaseName     string `json:"releaseName,omitempty"`
	ReleaseNotes    string `json:"releaseNotes,omitempty"`
	ReleaseURL      string `json:"releaseUrl,omitempty"`
	PublishedAt     string `json:"publishedAt,omitempty"`
	Prerelease      bool   `json:"prerelease,omitempty"`
	Portable        bool   `json:"portable"`
	AssetName       string `json:"assetName,omitempty"`
	AssetSize       int64  `json:"assetSize,omitempty"`
	DownloadedBytes int64  `json:"downloadedBytes,omitempty"`
	TotalBytes      int64  `json:"totalBytes,omitempty"`
	Downloaded      bool   `json:"downloaded,omitempty"`
	SHA256          string `json:"sha256,omitempty"`
	SkippedVersion  string `json:"skippedVersion,omitempty"`
	Skipped         bool   `json:"skipped,omitempty"`
	LastCheckedAt   int64  `json:"lastCheckedAt,omitempty"`
	Error           string `json:"error,omitempty"`
	CanInstall      bool   `json:"canInstall"`
}

// UpdateInstallRequest describes a verified update artifact ready for OS-specific installation.
type UpdateInstallRequest struct {
	Version   string
	AssetName string
	FilePath  string
	SHA256    string
	Portable  bool
}

// UpdateMeta holds persisted scheduling/skip state written back into preferences.
type UpdateMeta struct {
	LastCheckAt     int64
	CheckDay        string
	CheckCountToday int
	SkippedVersion  string
}

// UpdateServiceConfig configures an UpdateService instance.
type UpdateServiceConfig struct {
	Repo            string
	APIBase         string
	AllowLoopback   bool
	Schedule        UpdateScheduleConfig
	TargetOS        string
	TargetArch      string
	Portable        bool
	Enabled         bool
	CurrentVersion  string
	CacheDir        string
	SkippedVersion  string
	LastCheckAt     int64
	CheckDay        string
	CheckCountToday int
	NowFn           func() time.Time
	LanguageFn      func() string
	ActivityFn      func() (inFlight int, lastActivity time.Time, inTray bool, paused bool)
	OnStateChanged  func(UpdateState)
	OnMetaChanged   func(UpdateMeta)
}

// SemVer represents a parsed Semantic Version 2.0.0 tag.
type SemVer struct {
	Major      int
	Minor      int
	Patch      int
	Prerelease []string
}

// IsPrerelease reports whether v has a prerelease suffix (e.g. -pre.1, -beta.2, -rc.1).
func (v SemVer) IsPrerelease() bool {
	return len(v.Prerelease) > 0
}

// String formats v without a leading "v".
func (v SemVer) String() string {
	base := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if len(v.Prerelease) == 0 {
		return base
	}
	return base + "-" + strings.Join(v.Prerelease, ".")
}

// ParseSemVer parses strings like "v1.2.3", "1.2.3", or "v0.1.0-pre.1+build.4".
func ParseSemVer(raw string) (SemVer, bool) {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "v"), "V")
	if s == "" {
		return SemVer{}, false
	}
	// Strip build metadata (+...).
	if plus := strings.IndexByte(s, '+'); plus >= 0 {
		s = s[:plus]
	}
	var prePart string
	if dash := strings.IndexByte(s, '-'); dash >= 0 {
		prePart = s[dash+1:]
		s = s[:dash]
	}
	core := strings.Split(s, ".")
	if len(core) != 3 {
		return SemVer{}, false
	}
	maj, err := strconv.Atoi(core[0])
	if err != nil || maj < 0 {
		return SemVer{}, false
	}
	min, err := strconv.Atoi(core[1])
	if err != nil || min < 0 {
		return SemVer{}, false
	}
	pat, err := strconv.Atoi(core[2])
	if err != nil || pat < 0 {
		return SemVer{}, false
	}
	var pre []string
	if prePart != "" {
		for _, tok := range strings.Split(prePart, ".") {
			if tok == "" {
				return SemVer{}, false
			}
			pre = append(pre, tok)
		}
	}
	return SemVer{Major: maj, Minor: min, Patch: pat, Prerelease: pre}, true
}

// CompareSemVer returns -1 if a < b, 0 if a == b, and 1 if a > b per SemVer 2.0.0.
func CompareSemVer(a, b SemVer) int {
	if a.Major != b.Major {
		if a.Major < b.Major {
			return -1
		}
		return 1
	}
	if a.Minor != b.Minor {
		if a.Minor < b.Minor {
			return -1
		}
		return 1
	}
	if a.Patch != b.Patch {
		if a.Patch < b.Patch {
			return -1
		}
		return 1
	}
	aPre := len(a.Prerelease) > 0
	bPre := len(b.Prerelease) > 0
	if !aPre && !bPre {
		return 0
	}
	if !aPre && bPre {
		return 1
	}
	if aPre && !bPre {
		return -1
	}
	n := len(a.Prerelease)
	if len(b.Prerelease) < n {
		n = len(b.Prerelease)
	}
	for i := 0; i < n; i++ {
		if a.Prerelease[i] == b.Prerelease[i] {
			continue
		}
		aNum, aErr := strconv.Atoi(a.Prerelease[i])
		bNum, bErr := strconv.Atoi(b.Prerelease[i])
		switch {
		case aErr == nil && bErr == nil:
			if aNum < bNum {
				return -1
			}
			return 1
		case aErr == nil:
			return -1
		case bErr == nil:
			return 1
		default:
			if a.Prerelease[i] < b.Prerelease[i] {
				return -1
			}
			return 1
		}
	}
	if len(a.Prerelease) < len(b.Prerelease) {
		return -1
	}
	if len(a.Prerelease) > len(b.Prerelease) {
		return 1
	}
	return 0
}

func mapReleaseArch(goarch string) string {
	switch strings.ToLower(strings.TrimSpace(goarch)) {
	case "amd64", "x64", "x86_64":
		return "x64"
	case "arm64", "aarch64":
		return "arm64"
	default:
		return strings.ToLower(strings.TrimSpace(goarch))
	}
}

// ExpectedReleaseAssets returns preferred release asset filenames matching the platform and install form.
func ExpectedReleaseAssets(version, goos, goarch string, portable bool) []string {
	v := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(version), "v"), "V")
	arch := mapReleaseArch(goarch)
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "windows":
		if portable {
			return []string{fmt.Sprintf("LanBeam-%s-windows-%s-Portable.zip", v, arch)}
		}
		return []string{fmt.Sprintf("LanBeam-%s-windows-%s-Setup.exe", v, arch)}
	case "darwin":
		if portable {
			return []string{fmt.Sprintf("LanBeam-%s-darwin-%s-Portable.zip", v, arch)}
		}
		return []string{fmt.Sprintf("LanBeam-%s-darwin-%s.dmg", v, arch)}
	case "linux":
		if portable {
			return []string{fmt.Sprintf("LanBeam-%s-linux-%s-Portable.tar.gz", v, arch)}
		}
		return []string{
			fmt.Sprintf("LanBeam-%s-linux-%s.deb", v, arch),
			fmt.Sprintf("LanBeam-%s-linux-%s.rpm", v, arch),
			fmt.Sprintf("LanBeam-%s-linux-%s-Portable.tar.gz", v, arch),
		}
	default:
		return nil
	}
}

// IsAllowedUpdateURL strictly validates update API and download URLs against the GitHub allowlist.
// When allowLoopback is true (tests only), loopback HTTP/HTTPS origins are also permitted.
func IsAllowedUpdateURL(rawURL string, allowLoopback bool) bool {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Host == "" {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.ToLower(u.Hostname())
	if allowLoopback {
		if (scheme == "http" || scheme == "https") && isLoopbackHostAddr(host) {
			return true
		}
	}
	if scheme != "https" {
		return false
	}
	return allowedUpdateHosts[host]
}

// parseSHA256Sums parses standard sha256sum lines ("<64-hex>  <filename>" or "<64-hex> *<filename>").
func parseSHA256Sums(data []byte) map[string]string {
	out := make(map[string]string)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		hash := strings.ToLower(fields[0])
		if len(hash) != 64 {
			continue
		}
		if _, err := hex.DecodeString(hash); err != nil {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		name = filepath.Base(strings.ReplaceAll(name, "\\", "/"))
		out[name] = hash
	}
	return out
}

// IdleCheckInput captures current runtime and persisted state for quiet idle scheduling.
type IdleCheckInput struct {
	Enabled          bool
	Busy             bool
	Paused           bool
	InTray           bool
	HasPendingUpdate bool
	StartedAt        time.Time
	LastActivityAt   time.Time
	LastCheckAt      time.Time
	LastCheckDay     string
	ChecksToday      int
}

// ShouldRunIdleUpdateCheck decides whether a silent background update check should fire now.
func ShouldRunIdleUpdateCheck(now time.Time, in IdleCheckInput, cfg UpdateScheduleConfig) (bool, string) {
	cfg = cfg.withDefaults()
	if !in.Enabled {
		return false, "disabled"
	}
	if in.Busy {
		return false, "busy"
	}
	if !in.StartedAt.IsZero() && now.Sub(in.StartedAt) < cfg.StartupDelay {
		return false, "startup_grace"
	}

	today := now.Format("2006-01-02")
	checksToday := in.ChecksToday
	if in.LastCheckDay != today {
		checksToday = 0
	}
	if checksToday >= cfg.MaxChecksPerDay {
		return false, "daily_cap"
	}

	if in.HasPendingUpdate && !in.LastCheckAt.IsZero() && now.Sub(in.LastCheckAt) < cfg.NormalInterval {
		return false, "pending_update"
	}

	idleRef := in.LastActivityAt
	if idleRef.IsZero() {
		idleRef = in.StartedAt
	}
	idle := now.Sub(idleRef)
	if idle < 0 {
		idle = 0
	}
	normalIdle := idle >= cfg.NormalIdle || in.Paused
	veryIdle := idle >= cfg.DeepIdle || in.Paused
	if !normalIdle {
		return false, "active"
	}
	if in.LastCheckAt.IsZero() {
		return true, "first_idle_check"
	}
	sinceLast := now.Sub(in.LastCheckAt)
	if sinceLast >= cfg.NormalInterval {
		return true, "daily_idle_check"
	}
	if veryIdle && sinceLast >= cfg.DeepInterval {
		return true, "deep_idle_recheck"
	}
	return false, "cooldown"
}

type githubAsset struct {
	Name               string `json:"name"`
	Size               int64  `json:"size"`
	BrowserDownloadURL string `json:"browser_download_url"`
}

type githubRelease struct {
	TagName     string        `json:"tag_name"`
	Name        string        `json:"name"`
	Body        string        `json:"body"`
	HTMLURL     string        `json:"html_url"`
	Draft       bool          `json:"draft"`
	Prerelease  bool          `json:"prerelease"`
	PublishedAt string        `json:"published_at"`
	Assets      []githubAsset `json:"assets"`
}

type releaseCandidate struct {
	ver        SemVer
	tag        string
	name       string
	notes      string
	htmlURL    string
	published  string
	prerelease bool
	asset      githubAsset
	sumsAsset  *githubAsset
}

func selectBestRelease(currentVersion string, releases []githubRelease, goos, goarch string, portable bool) (*releaseCandidate, bool) {
	curSV, ok := ParseSemVer(currentVersion)
	if !ok {
		return nil, false
	}
	allowPre := curSV.IsPrerelease()

	var best *releaseCandidate
	for i := range releases {
		rel := &releases[i]
		if rel.Draft {
			continue
		}
		sv, svOK := ParseSemVer(rel.TagName)
		if !svOK {
			continue
		}
		if !allowPre && (rel.Prerelease || sv.IsPrerelease()) {
			continue
		}
		if CompareSemVer(sv, curSV) <= 0 {
			continue
		}
		if best != nil && CompareSemVer(sv, best.ver) <= 0 {
			continue
		}

		expected := ExpectedReleaseAssets(sv.String(), goos, goarch, portable)
		var matched *githubAsset
		var sums *githubAsset
		for j := range rel.Assets {
			a := &rel.Assets[j]
			if strings.EqualFold(a.Name, "SHA256SUMS.txt") {
				sums = a
			}
		}
		for _, want := range expected {
			for j := range rel.Assets {
				if strings.EqualFold(rel.Assets[j].Name, want) {
					matched = &rel.Assets[j]
					break
				}
			}
			if matched != nil {
				break
			}
		}
		if matched == nil {
			continue
		}
		best = &releaseCandidate{
			ver:        sv,
			tag:        sv.String(),
			name:       strings.TrimSpace(rel.Name),
			notes:      trimNotes(rel.Body),
			htmlURL:    strings.TrimSpace(rel.HTMLURL),
			published:  strings.TrimSpace(rel.PublishedAt),
			prerelease: rel.Prerelease || sv.IsPrerelease(),
			asset:      *matched,
			sumsAsset:  sums,
		}
	}
	if best == nil {
		return nil, false
	}
	return best, true
}

func trimNotes(raw string) string {
	s := strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	r := []rune(s)
	if len(r) > maxUpdateNotesRunes {
		return string(r[:maxUpdateNotesRunes]) + "\n..."
	}
	return s
}

func sanitizeAssetFileName(name string) string {
	base := filepath.Base(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if base == "" || base == "." || base == ".." || strings.ContainsRune(base, ':') {
		return ""
	}
	return base
}

// UpdateService manages quiet idle GitHub Release checks, SHA-256 verified downloads, and install handoff.
type UpdateService struct {
	mu           sync.Mutex
	cfg          UpdateServiceConfig
	startedAt    time.Time
	etag         string
	state        UpdateState
	assetURL     string
	sumsURL      string
	downloadPath string
	checking     bool
	downloading  bool
	dlCancel     context.CancelFunc
	stopOnce     sync.Once
	stopCh       chan struct{}
}

// NewUpdateService constructs an UpdateService initialized from persisted preferences.
func NewUpdateService(cfg UpdateServiceConfig) *UpdateService {
	if strings.TrimSpace(cfg.Repo) == "" {
		cfg.Repo = DefaultUpdateRepo
	}
	if strings.TrimSpace(cfg.APIBase) == "" {
		cfg.APIBase = DefaultUpdateAPIBase
	}
	cfg.APIBase = strings.TrimRight(cfg.APIBase, "/")
	cfg.Schedule = cfg.Schedule.withDefaults()
	if strings.TrimSpace(cfg.TargetOS) == "" {
		cfg.TargetOS = runtime.GOOS
	}
	if strings.TrimSpace(cfg.TargetArch) == "" {
		cfg.TargetArch = runtime.GOARCH
	}
	if strings.TrimSpace(cfg.CacheDir) == "" {
		cfg.CacheDir = filepath.Join(os.TempDir(), "LanBeam", "updates")
	}
	if cfg.NowFn == nil {
		cfg.NowFn = time.Now
	}
	now := cfg.NowFn()
	u := &UpdateService{
		cfg:       cfg,
		startedAt: now,
		stopCh:    make(chan struct{}),
		state: UpdateState{
			Enabled:        cfg.Enabled,
			Status:         "idle",
			CurrentVersion: strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(cfg.CurrentVersion), "v"), "V"),
			Portable:       cfg.Portable,
			SkippedVersion: strings.TrimSpace(cfg.SkippedVersion),
			LastCheckedAt:  cfg.LastCheckAt,
		},
	}
	return u
}

func (u *UpdateService) now() time.Time {
	u.mu.Lock()
	fn := u.cfg.NowFn
	u.mu.Unlock()
	if fn != nil {
		return fn()
	}
	return time.Now()
}

func (u *UpdateService) lang() string {
	u.mu.Lock()
	fn := u.cfg.LanguageFn
	u.mu.Unlock()
	if fn != nil {
		if l := strings.TrimSpace(fn()); l != "" {
			return i18n.Resolve(l)
		}
	}
	return i18n.Resolve("")
}

func (u *UpdateService) newHTTPClient(timeout time.Duration) *http.Client {
	u.mu.Lock()
	allowLoopback := u.cfg.AllowLoopback
	u.mu.Unlock()

	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   10 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout: 10 * time.Second,
	}
	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxUpdateRedirects {
				return errors.New(i18n.T(u.lang(), "server.update.err.too_many_redirects"))
			}
			if !IsAllowedUpdateURL(req.URL.String(), allowLoopback) {
				return errors.New(i18n.T(u.lang(), "server.update.err.blocked_host", req.URL.Host))
			}
			return nil
		},
	}
}

// Start launches the lightweight background idle-check loop.
func (u *UpdateService) Start(ctx context.Context) {
	u.mu.Lock()
	tick := u.cfg.Schedule.PollTick
	u.mu.Unlock()

	go func() {
		ticker := time.NewTicker(tick)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-u.stopCh:
				return
			case <-ticker.C:
				u.EvaluateAndCheckIfIdle(ctx)
			}
		}
	}()
}

// Close stops background polling and cancels any in-flight download cleanly.
func (u *UpdateService) Close() {
	u.stopOnce.Do(func() {
		close(u.stopCh)
	})
	u.mu.Lock()
	cancel := u.dlCancel
	u.dlCancel = nil
	u.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// ConfigureForTest overrides API endpoint, schedule, target platform, and clock for tests.
func (u *UpdateService) ConfigureForTest(apiBase string, schedule UpdateScheduleConfig, targetOS, targetArch string, portable bool, nowFn func() time.Time) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if apiBase != "" {
		u.cfg.APIBase = strings.TrimRight(apiBase, "/")
		u.cfg.AllowLoopback = true
	}
	u.cfg.Schedule = schedule.withDefaults()
	if targetOS != "" {
		u.cfg.TargetOS = targetOS
	}
	if targetArch != "" {
		u.cfg.TargetArch = targetArch
	}
	u.cfg.Portable = portable
	u.state.Portable = portable
	if nowFn != nil {
		u.cfg.NowFn = nowFn
		u.startedAt = nowFn()
	}
}

// State returns a snapshot of the current update state.
func (u *UpdateService) State() UpdateState {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.state
}

// SetEnabled enables or disables background idle checks.
func (u *UpdateService) SetEnabled(enabled bool) UpdateState {
	u.mu.Lock()
	u.cfg.Enabled = enabled
	u.state.Enabled = enabled
	st := u.state
	cb := u.cfg.OnStateChanged
	u.mu.Unlock()
	if cb != nil {
		cb(st)
	}
	return st
}

// SkipVersion marks version as skipped so the header pill stays hidden for it.
func (u *UpdateService) SkipVersion(version string) UpdateState {
	v := strings.TrimPrefix(strings.TrimPrefix(strings.TrimSpace(version), "v"), "V")
	u.mu.Lock()
	if v == "" {
		v = u.state.LatestVersion
	}
	u.cfg.SkippedVersion = v
	u.state.SkippedVersion = v
	u.state.Skipped = v != "" && u.state.LatestVersion == v
	st := u.state
	meta := UpdateMeta{
		LastCheckAt:     u.cfg.LastCheckAt,
		CheckDay:        u.cfg.CheckDay,
		CheckCountToday: u.cfg.CheckCountToday,
		SkippedVersion:  u.cfg.SkippedVersion,
	}
	stateCB := u.cfg.OnStateChanged
	metaCB := u.cfg.OnMetaChanged
	u.mu.Unlock()

	if metaCB != nil {
		metaCB(meta)
	}
	if stateCB != nil {
		stateCB(st)
	}
	return st
}

// EvaluateAndCheckIfIdle checks whether idle policy allows a quiet background check and runs it if so.
func (u *UpdateService) EvaluateAndCheckIfIdle(ctx context.Context) bool {
	u.mu.Lock()
	if u.checking || u.downloading {
		u.mu.Unlock()
		return false
	}
	actFn := u.cfg.ActivityFn
	enabled := u.cfg.Enabled
	startedAt := u.startedAt
	lastCheckUnix := u.cfg.LastCheckAt
	lastDay := u.cfg.CheckDay
	checksToday := u.cfg.CheckCountToday
	hasPending := u.state.Available && !u.state.Skipped
	sched := u.cfg.Schedule
	nowFn := u.cfg.NowFn
	u.mu.Unlock()

	now := nowFn()
	var busy, inTray, paused bool
	var lastAct time.Time
	if actFn != nil {
		var inFlight int
		inFlight, lastAct, inTray, paused = actFn()
		busy = inFlight > 0
	}
	var lastCheck time.Time
	if lastCheckUnix > 0 {
		lastCheck = time.Unix(lastCheckUnix, 0)
	}

	ok, _ := ShouldRunIdleUpdateCheck(now, IdleCheckInput{
		Enabled:          enabled,
		Busy:             busy,
		Paused:           paused,
		InTray:           inTray,
		HasPendingUpdate: hasPending,
		StartedAt:        startedAt,
		LastActivityAt:   lastAct,
		LastCheckAt:      lastCheck,
		LastCheckDay:     lastDay,
		ChecksToday:      checksToday,
	}, sched)
	if !ok {
		return false
	}
	u.Check(ctx, false)
	return true
}

func (u *UpdateService) recordCheckMetaLocked(now time.Time) UpdateMeta {
	today := now.Format("2006-01-02")
	if u.cfg.CheckDay != today {
		u.cfg.CheckDay = today
		u.cfg.CheckCountToday = 0
	}
	u.cfg.CheckCountToday++
	u.cfg.LastCheckAt = now.Unix()
	u.state.LastCheckedAt = u.cfg.LastCheckAt
	return UpdateMeta{
		LastCheckAt:     u.cfg.LastCheckAt,
		CheckDay:        u.cfg.CheckDay,
		CheckCountToday: u.cfg.CheckCountToday,
		SkippedVersion:  u.cfg.SkippedVersion,
	}
}

// Check queries GitHub Releases for a newer matching release.
// Silent background checks (manual=false) never surface network/rate-limit errors to the UI.
func (u *UpdateService) Check(ctx context.Context, manual bool) UpdateState {
	u.mu.Lock()
	if u.checking || u.downloading {
		st := u.state
		u.mu.Unlock()
		return st
	}
	u.checking = true
	apiURL := fmt.Sprintf("%s/repos/%s/releases?per_page=10", u.cfg.APIBase, u.cfg.Repo)
	allowLoopback := u.cfg.AllowLoopback
	etag := u.etag
	curVer := u.state.CurrentVersion
	targetOS := u.cfg.TargetOS
	targetArch := u.cfg.TargetArch
	portable := u.cfg.Portable
	stateCB := u.cfg.OnStateChanged
	metaCB := u.cfg.OnMetaChanged
	if manual {
		u.state.Status = "checking"
		u.state.Error = ""
		st := u.state
		u.mu.Unlock()
		if stateCB != nil {
			stateCB(st)
		}
	} else {
		u.mu.Unlock()
	}

	defer func() {
		u.mu.Lock()
		u.checking = false
		u.mu.Unlock()
	}()

	if !IsAllowedUpdateURL(apiURL, allowLoopback) {
		return u.finishCheckFailure(manual, i18n.T(u.lang(), "server.update.err.disallowed_source"), false)
	}

	reqCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, apiURL, nil)
	if err != nil {
		return u.finishCheckFailure(manual, err.Error(), false)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "LanBeam/"+curVer)
	if !manual && etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	client := u.newHTTPClient(15 * time.Second)
	resp, err := client.Do(req)
	if err != nil {
		return u.finishCheckFailure(manual, i18n.T(u.lang(), "server.update.err.connect_failed"), true)
	}
	defer resp.Body.Close()

	now := u.now()
	if resp.StatusCode == http.StatusNotModified {
		u.mu.Lock()
		meta := u.recordCheckMetaLocked(now)
		if manual && !u.state.Available {
			u.state.Status = "up_to_date"
			u.state.Error = ""
		}
		st := u.state
		u.mu.Unlock()
		if metaCB != nil {
			metaCB(meta)
		}
		if manual && stateCB != nil {
			stateCB(st)
		}
		return st
	}

	if resp.StatusCode != http.StatusOK {
		lang := u.lang()
		msg := i18n.T(lang, "server.update.err.check_http", resp.StatusCode)
		if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests {
			msg = i18n.T(lang, "server.update.err.rate_limited")
		}
		return u.finishCheckFailure(manual, msg, true)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if err != nil {
		return u.finishCheckFailure(manual, i18n.T(u.lang(), "server.update.err.read_response"), true)
	}
	var releases []githubRelease
	if err := json.Unmarshal(body, &releases); err != nil {
		return u.finishCheckFailure(manual, i18n.T(u.lang(), "server.update.err.parse_response"), true)
	}

	newETag := strings.TrimSpace(resp.Header.Get("ETag"))
	cand, found := selectBestRelease(curVer, releases, targetOS, targetArch, portable)

	u.mu.Lock()
	meta := u.recordCheckMetaLocked(now)
	if newETag != "" {
		u.etag = newETag
	}
	u.state.Error = ""
	if !found {
		u.state.Available = false
		u.state.Status = "up_to_date"
		u.state.LatestVersion = ""
		u.state.ReleaseName = ""
		u.state.ReleaseNotes = ""
		u.state.ReleaseURL = ""
		u.state.PublishedAt = ""
		u.state.Prerelease = false
		u.state.AssetName = ""
		u.state.AssetSize = 0
		u.state.Downloaded = false
		u.state.DownloadedBytes = 0
		u.state.TotalBytes = 0
		u.state.SHA256 = ""
		u.state.Skipped = false
		u.state.CanInstall = false
		u.assetURL = ""
		u.sumsURL = ""
		u.downloadPath = ""
	} else {
		sameVersion := u.state.LatestVersion == cand.tag && u.state.AssetName == cand.asset.Name
		u.state.Available = true
		u.state.LatestVersion = cand.tag
		u.state.ReleaseName = cand.name
		u.state.ReleaseNotes = cand.notes
		u.state.ReleaseURL = cand.htmlURL
		u.state.PublishedAt = cand.published
		u.state.Prerelease = cand.prerelease
		u.state.AssetName = cand.asset.Name
		u.state.AssetSize = cand.asset.Size
		u.state.TotalBytes = cand.asset.Size
		u.state.Skipped = u.cfg.SkippedVersion != "" && u.cfg.SkippedVersion == cand.tag
		u.state.CanInstall = cand.sumsAsset != nil
		u.assetURL = cand.asset.BrowserDownloadURL
		if cand.sumsAsset != nil {
			u.sumsURL = cand.sumsAsset.BrowserDownloadURL
		} else {
			u.sumsURL = ""
		}
		if !sameVersion || !u.state.Downloaded {
			u.state.Status = "available"
			u.state.Downloaded = false
			u.state.DownloadedBytes = 0
			u.state.SHA256 = ""
			u.downloadPath = ""
		}
	}
	st := u.state
	u.mu.Unlock()

	if metaCB != nil {
		metaCB(meta)
	}
	if stateCB != nil && (manual || found) {
		stateCB(st)
	}
	return st
}

func (u *UpdateService) finishCheckFailure(manual bool, msg string, recordAttempt bool) UpdateState {
	u.mu.Lock()
	var meta UpdateMeta
	hasMeta := false
	if recordAttempt {
		meta = u.recordCheckMetaLocked(u.now())
		hasMeta = true
	}
	if manual {
		u.state.Status = "error"
		u.state.Error = msg
	}
	st := u.state
	stateCB := u.cfg.OnStateChanged
	metaCB := u.cfg.OnMetaChanged
	u.mu.Unlock()

	if hasMeta && metaCB != nil {
		metaCB(meta)
	}
	if manual && stateCB != nil {
		stateCB(st)
	}
	return st
}

// StartDownload downloads the matched release asset and verifies its full SHA-256 against SHA256SUMS.txt.
func (u *UpdateService) StartDownload(parentCtx context.Context) (UpdateState, error) {
	lang := u.lang()
	u.mu.Lock()
	if u.downloading {
		st := u.state
		u.mu.Unlock()
		return st, nil
	}
	if !u.state.Available || u.assetURL == "" {
		u.mu.Unlock()
		return u.State(), errors.New(i18n.T(lang, "server.update.err.no_update"))
	}
	if u.sumsURL == "" {
		u.mu.Unlock()
		return u.State(), errors.New(i18n.T(lang, "server.update.err.missing_checksums"))
	}
	assetName := sanitizeAssetFileName(u.state.AssetName)
	if assetName == "" {
		u.mu.Unlock()
		return u.State(), errors.New(i18n.T(lang, "server.update.err.invalid_asset_name"))
	}
	assetURL := u.assetURL
	sumsURL := u.sumsURL
	cacheDir := u.cfg.CacheDir
	allowLoopback := u.cfg.AllowLoopback
	curVer := u.state.CurrentVersion
	if !IsAllowedUpdateURL(assetURL, allowLoopback) || !IsAllowedUpdateURL(sumsURL, allowLoopback) {
		u.mu.Unlock()
		return u.State(), errors.New(i18n.T(lang, "server.update.err.disallowed_download_url"))
	}

	dlCtx, cancel := context.WithCancel(parentCtx)
	u.downloading = true
	u.dlCancel = cancel
	u.state.Status = "downloading"
	u.state.Error = ""
	u.state.Downloaded = false
	u.state.DownloadedBytes = 0
	u.state.TotalBytes = u.state.AssetSize
	st := u.state
	stateCB := u.cfg.OnStateChanged
	u.mu.Unlock()

	if stateCB != nil {
		stateCB(st)
	}

	go u.runDownload(dlCtx, cancel, cacheDir, assetName, assetURL, sumsURL, curVer)
	return st, nil
}

func (u *UpdateService) runDownload(ctx context.Context, cancel context.CancelFunc, cacheDir, assetName, assetURL, sumsURL, curVer string) {
	defer func() {
		cancel()
		u.mu.Lock()
		u.downloading = false
		u.dlCancel = nil
		u.mu.Unlock()
	}()

	fail := func(msg string) {
		u.mu.Lock()
		u.state.Status = "error"
		u.state.Error = msg
		u.state.Downloaded = false
		u.downloadPath = ""
		st := u.state
		cb := u.cfg.OnStateChanged
		u.mu.Unlock()
		if cb != nil {
			cb(st)
		}
	}

	client := u.newHTTPClient(10 * time.Minute)

	// 1. Download and parse SHA256SUMS.txt first (fail closed).
	sumsReq, err := http.NewRequestWithContext(ctx, http.MethodGet, sumsURL, nil)
	if err != nil {
		fail(i18n.T(u.lang(), "server.update.err.checksum_req_failed"))
		return
	}
	sumsReq.Header.Set("User-Agent", "LanBeam/"+curVer)
	sumsResp, err := client.Do(sumsReq)
	if err != nil {
		fail(i18n.T(u.lang(), "server.update.err.checksum_download_failed", err.Error()))
		return
	}
	sumsData, sumsErr := io.ReadAll(io.LimitReader(sumsResp.Body, maxSHA256SumsBytes))
	_ = sumsResp.Body.Close()
	if sumsResp.StatusCode != http.StatusOK || sumsErr != nil {
		fail(i18n.T(u.lang(), "server.update.err.checksum_http", sumsResp.StatusCode))
		return
	}
	sumsMap := parseSHA256Sums(sumsData)
	expectedHash, ok := sumsMap[assetName]
	if !ok {
		fail(i18n.T(u.lang(), "server.update.err.checksum_missing_entry", assetName))
		return
	}

	// 2. Prepare temp .part file inside cache dir.
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		fail(i18n.T(u.lang(), "server.update.err.cache_dir_failed", err.Error()))
		return
	}
	finalPath := filepath.Join(cacheDir, assetName)
	partPath := finalPath + ".part"
	_ = os.Remove(partPath)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, assetURL, nil)
	if err != nil {
		fail(i18n.T(u.lang(), "server.update.err.download_req_failed"))
		return
	}
	req.Header.Set("User-Agent", "LanBeam/"+curVer)
	resp, err := client.Do(req)
	if err != nil {
		fail(i18n.T(u.lang(), "server.update.err.download_failed", err.Error()))
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fail(i18n.T(u.lang(), "server.update.err.download_http", resp.StatusCode))
		return
	}

	total := resp.ContentLength
	if total <= 0 {
		u.mu.Lock()
		total = u.state.AssetSize
		u.mu.Unlock()
	}

	f, err := os.OpenFile(partPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		fail(i18n.T(u.lang(), "server.update.err.temp_file_failed", err.Error()))
		return
	}

	hasher := sha256.New()
	buf := make([]byte, 128*1024)
	var written int64
	lastEmit := time.Now()
	limited := io.LimitReader(resp.Body, maxUpdateAssetBytes+1)

	for {
		n, rErr := limited.Read(buf)
		if n > 0 {
			written += int64(n)
			if written > maxUpdateAssetBytes {
				_ = f.Close()
				_ = os.Remove(partPath)
				fail(i18n.T(u.lang(), "server.update.err.package_too_large"))
				return
			}
			if _, wErr := f.Write(buf[:n]); wErr != nil {
				_ = f.Close()
				_ = os.Remove(partPath)
				fail(i18n.T(u.lang(), "server.update.err.write_failed", wErr.Error()))
				return
			}
			_, _ = hasher.Write(buf[:n])
			if time.Since(lastEmit) >= updateProgressWindow {
				lastEmit = time.Now()
				u.mu.Lock()
				u.state.DownloadedBytes = written
				u.state.TotalBytes = total
				st := u.state
				cb := u.cfg.OnStateChanged
				u.mu.Unlock()
				if cb != nil {
					cb(st)
				}
			}
		}
		if rErr == io.EOF {
			break
		}
		if rErr != nil {
			_ = f.Close()
			_ = os.Remove(partPath)
			fail(i18n.T(u.lang(), "server.update.err.download_interrupted", rErr.Error()))
			return
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(partPath)
		fail(i18n.T(u.lang(), "server.update.err.save_failed", err.Error()))
		return
	}

	// 3. Verify SHA-256 checksum strictly before accepting the file.
	u.mu.Lock()
	u.state.Status = "verifying"
	u.state.DownloadedBytes = written
	u.state.TotalBytes = written
	st := u.state
	cb := u.cfg.OnStateChanged
	u.mu.Unlock()
	if cb != nil {
		cb(st)
	}

	actualHash := hex.EncodeToString(hasher.Sum(nil))
	if !strings.EqualFold(actualHash, expectedHash) {
		_ = os.Remove(partPath)
		fail(i18n.T(u.lang(), "server.update.err.sha256_mismatch"))
		return
	}

	_ = os.Remove(finalPath)
	if err := os.Rename(partPath, finalPath); err != nil {
		_ = os.Remove(partPath)
		fail(i18n.T(u.lang(), "server.update.err.move_failed", err.Error()))
		return
	}

	u.mu.Lock()
	u.downloadPath = finalPath
	u.state.Status = "ready"
	u.state.Downloaded = true
	u.state.DownloadedBytes = written
	u.state.TotalBytes = written
	u.state.SHA256 = actualHash
	u.state.Error = ""
	st = u.state
	cb = u.cfg.OnStateChanged
	u.mu.Unlock()
	if cb != nil {
		cb(st)
	}
}

// PreparedInstallRequest returns the verified downloaded package info ready for install.
func (u *UpdateService) PreparedInstallRequest() (UpdateInstallRequest, error) {
	lang := u.lang()
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state.Status != "ready" || !u.state.Downloaded || u.downloadPath == "" {
		return UpdateInstallRequest{}, errors.New(i18n.T(lang, "server.update.err.not_ready_to_install"))
	}
	if _, err := os.Stat(u.downloadPath); err != nil {
		u.state.Downloaded = false
		u.state.Status = "available"
		u.downloadPath = ""
		return UpdateInstallRequest{}, errors.New(i18n.T(lang, "server.update.err.downloaded_missing"))
	}
	return UpdateInstallRequest{
		Version:   u.state.LatestVersion,
		AssetName: u.state.AssetName,
		FilePath:  u.downloadPath,
		SHA256:    u.state.SHA256,
		Portable:  u.state.Portable,
	}, nil
}

// MarkInstalling updates status to "installing" and broadcasts to host UI.
func (u *UpdateService) MarkInstalling() UpdateState {
	u.mu.Lock()
	u.state.Status = "installing"
	st := u.state
	cb := u.cfg.OnStateChanged
	u.mu.Unlock()
	if cb != nil {
		cb(st)
	}
	return st
}
