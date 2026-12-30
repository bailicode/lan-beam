package share

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	inboxCleanupInterval = 10 * time.Minute
	inboxCleanupDebounce = 300 * time.Millisecond
	inboxCleanupGrace    = 2 * time.Minute
)

// InboxCleanupSnapshot describes the inbox cleanup policy, current disk usage,
// and the outcome of the most recent cleanup run (host-only API payload).
type InboxCleanupSnapshot struct {
	Enabled      bool   `json:"enabled"`
	MaxMB        int    `json:"maxMB"`
	MaxBytes     int64  `json:"maxBytes"`
	RetainDays   int    `json:"retainDays"`
	UsageBytes   int64  `json:"usageBytes"`
	FileCount    int    `json:"fileCount"`
	LastRunAt    int64  `json:"lastRunAt,omitempty"`
	DeletedCount int    `json:"deletedCount"`
	DeletedBytes int64  `json:"deletedBytes"`
	LastError    string `json:"lastError,omitempty"`
	Deferred     bool   `json:"deferred,omitempty"`
}

type inboxFile struct {
	path    string
	modTime time.Time
	size    int64
}

type inboxCleanupResult struct {
	UsageBytes   int64
	FileCount    int
	DeletedCount int
	DeletedBytes int64
}

func isInboxInternalName(name string) bool {
	if isInternalUploadTempName(name) {
		return true
	}
	return strings.HasPrefix(name, resumableFilePrefix)
}

func scanInboxFiles(storageRoot, inboxDir string) (string, []inboxFile, []string, error) {
	dir := storageRoot
	if inboxDir != "" {
		resolved, _, err := SafeResolve(storageRoot, inboxDir)
		if err != nil {
			return "", nil, nil, err
		}
		dir = resolved
	}
	if eval, err := filepath.EvalSymlinks(dir); err == nil {
		if !isWithinRoot(storageRoot, eval) {
			return "", nil, nil, os.ErrPermission
		}
		dir = eval
	}
	var files []inboxFile
	var dirs []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if p != dir {
				dirs = append(dirs, p)
			}
			if d.Name() == ".lanbeam" {
				return filepath.SkipDir
			}
			if d.Type()&os.ModeSymlink != 0 {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if isInboxInternalName(d.Name()) {
			return nil
		}
		if !isWithinRoot(storageRoot, p) || !isWithinRoot(dir, p) {
			return nil
		}
		info, err := d.Info()
		if err != nil || !info.Mode().IsRegular() {
			return nil
		}
		files = append(files, inboxFile{path: p, modTime: info.ModTime(), size: info.Size()})
		return nil
	})
	if err != nil {
		return dir, nil, nil, err
	}
	return dir, files, dirs, nil
}

// runInboxCleanup deletes inbox files older than retainDays and, if the remaining
// total still exceeds maxBytes, deletes the oldest files until it fits.
// Internal upload fragments and active/symlinked files are never touched.
func runInboxCleanup(storageRoot, inboxDir string, maxBytes int64, retainDays int, now time.Time, grace time.Duration, skipActive func(string) bool) (inboxCleanupResult, error) {
	dir, files, dirs, err := scanInboxFiles(storageRoot, inboxDir)
	if err != nil {
		if os.IsNotExist(err) {
			return inboxCleanupResult{}, nil
		}
		return inboxCleanupResult{}, err
	}
	var res inboxCleanupResult
	for _, f := range files {
		res.UsageBytes += f.size
		res.FileCount++
	}
	clearAll := retainDays <= 0
	retentionCutoff := now.Add(-time.Duration(retainDays) * 24 * time.Hour)
	remaining := make([]inboxFile, 0, len(files))
	toDelete := make([]inboxFile, 0)
	for _, f := range files {
		if skipActive != nil && skipActive(f.path) {
			remaining = append(remaining, f)
			continue
		}
		if grace > 0 && now.Sub(f.modTime) < grace {
			remaining = append(remaining, f)
			continue
		}
		if clearAll || f.modTime.Before(retentionCutoff) {
			toDelete = append(toDelete, f)
			continue
		}
		remaining = append(remaining, f)
	}

	if maxBytes > 0 {
		sort.Slice(remaining, func(i, j int) bool {
			if !remaining[i].modTime.Equal(remaining[j].modTime) {
				return remaining[i].modTime.Before(remaining[j].modTime)
			}
			return remaining[i].path < remaining[j].path
		})
		total := int64(0)
		for _, f := range remaining {
			total += f.size
		}
		for _, f := range remaining {
			if total <= maxBytes {
				break
			}
			toDelete = append(toDelete, f)
			total -= f.size
		}
	}

	for _, f := range toDelete {
		if err := os.Remove(f.path); err == nil {
			res.DeletedCount++
			res.DeletedBytes += f.size
			res.UsageBytes -= f.size
			res.FileCount--
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return len(dirs[i]) > len(dirs[j]) })
	for _, d := range dirs {
		if !isWithinRoot(dir, d) {
			continue
		}
		_ = os.Remove(d)
	}
	return res, nil
}

func (s *Server) isActiveResumablePath(p string) bool {
	if s == nil {
		return false
	}
	s.resumables.mu.Lock()
	defer s.resumables.mu.Unlock()
	cutoff := s.resumables.now().Add(-s.resumables.ttl)
	for _, session := range s.resumables.sessions {
		if session.completed || session.UpdatedAt.Before(cutoff) {
			continue
		}
		if session.PartPath == p || session.MetaPath == p {
			return true
		}
	}
	return false
}

func (m *Manager) inboxDir() (string, error) {
	m.mu.RLock()
	root, inbox := m.opts.StorageRoot, m.opts.InboxDir
	m.mu.RUnlock()
	dir := root
	if inbox != "" {
		resolved, _, err := SafeResolve(root, inbox)
		if err != nil {
			return "", err
		}
		dir = resolved
	}
	if !isWithinRoot(root, dir) {
		return "", os.ErrPermission
	}
	return dir, nil
}

func (m *Manager) stopCleanupTimersLocked() {
	m.cleanupGen++
	m.cleanupDebounceGen++
	if m.cleanupTimer != nil {
		m.cleanupTimer.Stop()
		m.cleanupTimer = nil
	}
	if m.cleanupDebounce != nil {
		m.cleanupDebounce.Stop()
		m.cleanupDebounce = nil
	}
}

func (m *Manager) armCleanupTimerLocked() {
	m.cleanupGen++
	if m.cleanupTimer != nil {
		m.cleanupTimer.Stop()
	}
	interval := m.cleanupInterval
	if interval <= 0 {
		interval = inboxCleanupInterval
	}
	gen := m.cleanupGen
	m.cleanupTimer = time.AfterFunc(interval, func() {
		m.onCleanupTimerFired(gen)
	})
}

func (m *Manager) onCleanupTimerFired(gen uint64) {
	m.mu.Lock()
	if m.closed || gen != m.cleanupGen {
		m.mu.Unlock()
		return
	}
	m.cleanupTimer = nil
	m.mu.Unlock()
	m.RunInboxCleanup()
	m.mu.Lock()
	if !m.closed && gen == m.cleanupGen {
		m.armCleanupTimerLocked()
	}
	m.mu.Unlock()
}

func (m *Manager) startInboxCleanupLoop() {
	m.mu.Lock()
	if !m.closed {
		m.armCleanupTimerLocked()
	}
	m.mu.Unlock()
	go func() {
		defer close(m.startupCleanupDone)
		m.RunInboxCleanup()
	}()
}

// scheduleInboxCleanup coalesces upload completion and config-change triggers
// so a burst of uploads triggers a single cleanup pass.
func (m *Manager) scheduleInboxCleanup() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if m.cleanupDebounce != nil {
		m.cleanupDebounce.Stop()
	}
	m.cleanupDebounceGen++
	gen := m.cleanupDebounceGen
	m.cleanupDebounce = time.AfterFunc(inboxCleanupDebounce, func() {
		m.mu.Lock()
		if m.closed || gen != m.cleanupDebounceGen {
			m.mu.Unlock()
			return
		}
		m.cleanupDebounce = nil
		m.mu.Unlock()
		m.RunInboxCleanup()
	})
	m.mu.Unlock()
}

// InboxCleanupStatus returns the live policy and current inbox usage without deleting files.
func (m *Manager) InboxCleanupStatus() InboxCleanupSnapshot {
	m.mu.RLock()
	opts := m.opts
	cached := m.cleanupStats
	m.mu.RUnlock()
	snap := InboxCleanupSnapshot{
		Enabled:      !opts.InboxCleanupDisabled,
		MaxMB:        opts.InboxMaxMB,
		MaxBytes:     int64(opts.InboxMaxMB) << 20,
		RetainDays:   opts.InboxRetainDays,
		LastRunAt:    cached.LastRunAt,
		DeletedCount: cached.DeletedCount,
		DeletedBytes: cached.DeletedBytes,
		LastError:    cached.LastError,
		Deferred:     cached.Deferred,
	}
	_, files, _, err := scanInboxFiles(opts.StorageRoot, opts.InboxDir)
	if err != nil {
		if !os.IsNotExist(err) {
			snap.LastError = err.Error()
		}
		return snap
	}
	for _, f := range files {
		snap.UsageBytes += f.size
		snap.FileCount++
	}
	return snap
}

// RunInboxCleanup executes one policy-driven cleanup pass unless the policy is
// disabled or uploads are currently in flight, and returns the resulting snapshot.
func (m *Manager) RunInboxCleanup() InboxCleanupSnapshot {
	return m.runInboxCleanupPass(false)
}

// ClearInboxNow ignores the current cleanup policy (disabled switch, size cap,
// retention days and mtime grace) and deletes all deletable inbox files.
// Active uploads, internal fragments and symlinks are still protected.
func (m *Manager) ClearInboxNow() InboxCleanupSnapshot {
	return m.runInboxCleanupPass(true)
}

func (m *Manager) runInboxCleanupPass(force bool) InboxCleanupSnapshot {
	m.cleanupMu.Lock()
	defer m.cleanupMu.Unlock()

	m.mu.RLock()
	if m.closed {
		cached := m.cleanupStats
		m.mu.RUnlock()
		return cached
	}
	opts := m.opts
	now := m.nowLocked()
	inFlight := m.inFlightActivity
	srv := m.server
	m.mu.RUnlock()

	snap := InboxCleanupSnapshot{
		Enabled:    !opts.InboxCleanupDisabled,
		MaxMB:      opts.InboxMaxMB,
		MaxBytes:   int64(opts.InboxMaxMB) << 20,
		RetainDays: opts.InboxRetainDays,
	}
	if !force && !snap.Enabled {
		m.mu.Lock()
		m.cleanupStats = snap
		m.mu.Unlock()
		return snap
	}
	if inFlight > 0 {
		m.mu.Lock()
		cached := m.cleanupStats
		cached.Deferred = true
		m.cleanupStats = cached
		m.mu.Unlock()
		return cached
	}

	maxBytes := snap.MaxBytes
	retainDays := opts.InboxRetainDays
	grace := inboxCleanupGrace
	if force {
		maxBytes = 0
		retainDays = 0
		grace = 0
	}
	res, err := runInboxCleanup(opts.StorageRoot, opts.InboxDir, maxBytes, retainDays, now, grace, func(p string) bool {
		return srv.isActiveResumablePath(p)
	})
	snap.UsageBytes = res.UsageBytes
	snap.FileCount = res.FileCount
	snap.LastRunAt = now.Unix()
	snap.DeletedCount = res.DeletedCount
	snap.DeletedBytes = res.DeletedBytes
	if err != nil {
		snap.LastError = err.Error()
	}
	m.mu.Lock()
	m.cleanupStats = snap
	m.mu.Unlock()
	return snap
}
