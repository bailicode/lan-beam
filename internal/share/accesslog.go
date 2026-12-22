package share

import (
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxAccessLogs           = 200
	defaultRangeDedupWindow = 30 * time.Second
)

// AccessAction describes the type of remote file access performed on a shared resource.
type AccessAction string

const (
	AccessActionPreview  AccessAction = "preview"
	AccessActionDownload AccessAction = "download"
	AccessActionZip      AccessAction = "zip"
)

// AccessLogEntry records a single remote preview, download, or zip access event.
type AccessLogEntry struct {
	ID        string       `json:"id"`
	Action    AccessAction `json:"action"`
	Path      string       `json:"path"`
	Paths     []string     `json:"paths,omitempty"`
	Name      string       `json:"name"`
	Size      int64        `json:"size"`
	PeerIP    string       `json:"peerIP"`
	PeerName  string       `json:"peerName"`
	CreatedAt time.Time    `json:"createdAt"`
}

// FileAccessStats aggregates cumulative remote access counts for a single path.
type FileAccessStats struct {
	PreviewCount  int       `json:"previewCount"`
	DownloadCount int       `json:"downloadCount"`
	LastAction    string    `json:"lastAction,omitempty"`
	LastPeer      string    `json:"lastPeer,omitempty"`
	LastAt        time.Time `json:"lastAt,omitempty"`
}

// AccessLogSnapshot returns the newest-first access log entries and per-path cumulative stats.
type AccessLogSnapshot struct {
	Logs  []AccessLogEntry           `json:"logs"`
	Stats map[string]FileAccessStats `json:"stats"`
}

// AccessLogStore keeps recent remote file access events and cumulative counts in memory.
type AccessLogStore struct {
	mu          sync.RWMutex
	logs        []AccessLogEntry
	stats       map[string]FileAccessStats
	lastSeen    map[string]time.Time
	dedupWindow time.Duration
	nowFn       func() time.Time
}

// NewAccessLogStore constructs an empty in-memory AccessLogStore.
func NewAccessLogStore() *AccessLogStore {
	return &AccessLogStore{
		logs:        make([]AccessLogEntry, 0, 64),
		stats:       make(map[string]FileAccessStats),
		lastSeen:    make(map[string]time.Time),
		dedupWindow: defaultRangeDedupWindow,
		nowFn:       time.Now,
	}
}

func normalizeAccessPath(rel string) string {
	p := strings.Trim(path.Clean(strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")), "/")
	if p == "." {
		return ""
	}
	return p
}

// Record stores an access event (deduplicating Range chunks inside the sliding window)
// and returns the recorded entry plus any updated per-path stats.
func (s *AccessLogStore) Record(entry AccessLogEntry, hasRange bool) (AccessLogEntry, map[string]FileAccessStats, bool) {
	entry.Path = normalizeAccessPath(entry.Path)
	if len(entry.Paths) > 0 {
		normPaths := make([]string, 0, len(entry.Paths))
		for _, p := range entry.Paths {
			normPaths = append(normPaths, normalizeAccessPath(p))
		}
		entry.Paths = normPaths
	}

	key := entry.PeerIP + "|" + string(entry.Action) + "|" + entry.Path
	if len(entry.Paths) > 1 {
		sorted := append([]string(nil), entry.Paths...)
		sort.Strings(sorted)
		key += "|" + strings.Join(sorted, ",")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFn()
	if hasRange {
		if prev, ok := s.lastSeen[key]; ok && now.Sub(prev) < s.dedupWindow {
			s.lastSeen[key] = now
			return AccessLogEntry{}, nil, false
		}
	}
	if len(s.lastSeen) > 1000 {
		for k, ts := range s.lastSeen {
			if now.Sub(ts) >= s.dedupWindow {
				delete(s.lastSeen, k)
			}
		}
	}
	s.lastSeen[key] = now

	if entry.ID == "" {
		entry.ID = randomID(8)
	}
	if entry.CreatedAt.IsZero() {
		entry.CreatedAt = now
	}
	s.logs = append(s.logs, entry)
	if len(s.logs) > maxAccessLogs {
		s.logs = append([]AccessLogEntry(nil), s.logs[len(s.logs)-maxAccessLogs:]...)
	}

	peerDisplay := strings.TrimSpace(entry.PeerName)
	if peerDisplay == "" {
		peerDisplay = entry.PeerIP
	}

	targetPaths := make([]string, 0, len(entry.Paths)+1)
	seen := make(map[string]bool)
	if len(entry.Paths) > 0 {
		for _, p := range entry.Paths {
			if p == "" || seen[p] {
				continue
			}
			seen[p] = true
			targetPaths = append(targetPaths, p)
		}
	} else {
		targetPaths = append(targetPaths, entry.Path)
	}

	affected := make(map[string]FileAccessStats, len(targetPaths))
	for _, p := range targetPaths {
		st := s.stats[p]
		if entry.Action == AccessActionPreview {
			st.PreviewCount++
		} else {
			st.DownloadCount++
		}
		st.LastAction = string(entry.Action)
		st.LastPeer = peerDisplay
		st.LastAt = now
		s.stats[p] = st
		affected[p] = st
	}

	return entry, affected, true
}

// Snapshot returns a copy of access logs (newest first) and cumulative per-path stats.
func (s *AccessLogStore) Snapshot() AccessLogSnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()

	logs := make([]AccessLogEntry, len(s.logs))
	for i := range s.logs {
		e := s.logs[len(s.logs)-1-i]
		if len(e.Paths) > 0 {
			cp := make([]string, len(e.Paths))
			copy(cp, e.Paths)
			e.Paths = cp
		}
		logs[i] = e
	}
	stats := make(map[string]FileAccessStats, len(s.stats))
	for k, v := range s.stats {
		stats[k] = v
	}
	return AccessLogSnapshot{
		Logs:  logs,
		Stats: stats,
	}
}

// Clear removes all recorded access logs, cumulative stats, and dedup state.
func (s *AccessLogStore) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.logs = s.logs[:0]
	s.stats = make(map[string]FileAccessStats)
	s.lastSeen = make(map[string]time.Time)
}
