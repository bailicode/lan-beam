package share

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

// isTrackableActivityRequest reports whether an HTTP request counts as real host/client usage
// for the tray idle auto-pause timer. SSE keepalives, /api/info polling, /api/host/status,
// and static web assets are intentionally excluded so background tabs never defeat idle pause.
func isTrackableActivityRequest(r *http.Request) bool {
	if r == nil {
		return false
	}
	p := r.URL.Path
	if !strings.HasPrefix(p, "/api/") {
		return false
	}
	switch p {
	case "/api/events", "/api/info", "/api/host/status", "/api/host/update/status":
		return false
	}
	if strings.HasPrefix(p, "/api/host/") {
		return r.Method != http.MethodGet || p == "/api/host/access-logs"
	}
	return true
}

func (m *Manager) nowLocked() time.Time {
	if m.nowFn != nil {
		return m.nowFn()
	}
	return time.Now()
}

func (m *Manager) idleUnitLocked() time.Duration {
	if m.idleUnit > 0 {
		return m.idleUnit
	}
	return time.Minute
}

func (m *Manager) trayIdleTimeoutLocked() time.Duration {
	mins := m.opts.TrayIdleMinutes
	if mins <= 0 {
		mins = DefaultTrayIdlePauseMinutes
	}
	return time.Duration(mins) * m.idleUnitLocked()
}

func (m *Manager) stopIdleTimerLocked() {
	m.idleTimerGen++
	if m.idleTimer != nil {
		m.idleTimer.Stop()
		m.idleTimer = nil
	}
}

func (m *Manager) armIdleTimerLocked(d time.Duration) {
	m.stopIdleTimerLocked()
	gen := m.idleTimerGen
	if d < time.Millisecond {
		d = time.Millisecond
	}
	m.idleTimer = time.AfterFunc(d, func() {
		m.onTrayIdleTimerFired(gen)
	})
}

func (m *Manager) rescheduleIdleTimerLocked() {
	if m.closed || !m.inTray || m.paused || m.opts.TrayIdleAutoPauseDisabled || m.inFlightActivity > 0 {
		m.stopIdleTimerLocked()
		return
	}
	elapsed := m.nowLocked().Sub(m.lastActivity)
	if elapsed < 0 {
		elapsed = 0
	}
	rem := m.trayIdleTimeoutLocked() - elapsed
	if rem <= 0 {
		rem = time.Millisecond
	}
	m.armIdleTimerLocked(rem)
}

func (m *Manager) activitySnapshot() (inFlight int, lastActivity time.Time, inTray bool, paused bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.inFlightActivity, m.lastActivity, m.inTray, m.paused
}

// SetInTray notifies the manager whether the desktop window is currently hidden in the system tray.
// Entering the tray resets the idle countdown; opening the main window cancels it without unpausing.
func (m *Manager) SetInTray(inTray bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed || m.inTray == inTray {
		return
	}
	m.inTray = inTray
	if !inTray {
		m.stopIdleTimerLocked()
		return
	}
	m.lastActivity = m.nowLocked()
	m.rescheduleIdleTimerLocked()
}

// SetAutoPausedHook sets or clears the callback invoked when tray idle auto-pause triggers.
func (m *Manager) SetAutoPausedHook(fn func(idleMinutes int)) {
	m.mu.Lock()
	m.actions.OnAutoPaused = fn
	m.mu.Unlock()
}

// SetStatusChangedHook sets or clears the callback invoked when host status changes.
func (m *Manager) SetStatusChangedHook(fn func(status HostStatus)) {
	m.mu.Lock()
	m.actions.OnStatusChanged = fn
	m.mu.Unlock()
}

func (m *Manager) beginActivity() func() {
	m.mu.Lock()
	m.inFlightActivity++
	m.lastActivity = m.nowLocked()
	m.stopIdleTimerLocked()
	m.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			m.mu.Lock()
			if m.inFlightActivity > 0 {
				m.inFlightActivity--
			}
			m.lastActivity = m.nowLocked()
			m.rescheduleIdleTimerLocked()
			m.mu.Unlock()
		})
	}
}

func (m *Manager) onTrayIdleTimerFired(gen uint64) {
	m.mu.Lock()
	if m.closed || gen != m.idleTimerGen {
		m.mu.Unlock()
		return
	}
	if !m.inTray || m.paused || m.opts.TrayIdleAutoPauseDisabled || m.inFlightActivity > 0 {
		m.idleTimer = nil
		m.mu.Unlock()
		return
	}
	elapsed := m.nowLocked().Sub(m.lastActivity)
	timeout := m.trayIdleTimeoutLocked()
	if elapsed < timeout {
		m.armIdleTimerLocked(timeout - elapsed)
		m.mu.Unlock()
		return
	}

	m.idleTimer = nil
	m.idleTimerGen++
	m.paused = true
	srv := m.server
	status := m.statusLocked()
	minutes := m.opts.TrayIdleMinutes
	onStatusChanged := m.actions.OnStatusChanged
	onAutoPaused := m.actions.OnAutoPaused
	m.mu.Unlock()

	if srv != nil {
		srv.NotifyPausedAndDisconnectRemote(status.DirPaused)
	}
	if onStatusChanged != nil {
		onStatusChanged(status)
	}
	if onAutoPaused != nil {
		onAutoPaused(minutes)
	}
}

// SetTrayIdleAutoPause enables or disables tray idle auto-pause and optionally updates the timeout
// (passing minutes == 0 keeps the current timeout).
func (m *Manager) SetTrayIdleAutoPause(enabled bool, minutes int) (HostStatus, error) {
	if minutes != 0 && (minutes < MinTrayIdlePauseMinutes || minutes > MaxTrayIdlePauseMinutes) {
		return HostStatus{}, fmt.Errorf("空闲暂停时间须为 %d~%d 分钟", MinTrayIdlePauseMinutes, MaxTrayIdlePauseMinutes)
	}

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return HostStatus{}, errors.New("manager is closed")
	}
	prevDisabled := m.opts.TrayIdleAutoPauseDisabled
	prevMinutes := m.opts.TrayIdleMinutes
	m.opts.TrayIdleAutoPauseDisabled = !enabled
	if minutes > 0 {
		m.opts.TrayIdleMinutes = minutes
	}
	changed := prevDisabled != m.opts.TrayIdleAutoPauseDisabled || prevMinutes != m.opts.TrayIdleMinutes
	m.lastActivity = m.nowLocked()
	m.rescheduleIdleTimerLocked()
	srv := m.server
	status := m.statusLocked()
	savedOpts := m.opts
	onConfigChanged := m.actions.OnConfigChanged
	onStatusChanged := m.actions.OnStatusChanged
	m.mu.Unlock()

	if changed {
		if srv != nil {
			srv.Broadcast("host.status", map[string]any{
				"paused":            status.Paused,
				"dirPaused":         status.DirPaused,
				"trayIdleAutoPause": status.TrayIdleAutoPause,
				"trayIdleMinutes":   status.TrayIdleMinutes,
			})
		}
		if onConfigChanged != nil {
			onConfigChanged(savedOpts)
		}
		if onStatusChanged != nil {
			onStatusChanged(status)
		}
	}
	return status, nil
}
