// Package cron implements the Hermes dead-man's snitch: the backend assumes
// the scheduled job is broken until a heartbeat proves otherwise.
package cron

import (
	"sync"
	"time"
)

// Heartbeat statuses accepted from Hermes.
const (
	StatusRunning = "running"
	StatusSuccess = "success"
	StatusFailed  = "failed"
)

// State is the JSON-friendly snapshot of the last known heartbeat.
type State struct {
	Status              string     `json:"status"`
	HasPinged           bool       `json:"has_pinged"`
	LastRun             *time.Time `json:"last_run"`
	ElapsedSeconds      int64      `json:"elapsed_seconds"`
	DurationMs          int64      `json:"duration_ms"`
	Message             string     `json:"message"`
	Overdue             bool       `json:"overdue"`
	OverdueAfterSeconds int64      `json:"overdue_after_seconds"`
}

// Snitch stores the newest heartbeat behind an RWMutex.
type Snitch struct {
	mu           sync.RWMutex
	status       string
	lastPing     time.Time
	durationMs   int64
	message      string
	overdueAfter time.Duration

	// now is a seam for deterministic tests; production always uses time.Now.
	now func() time.Time
}

// NewSnitch creates a snitch. A non-positive window falls back to 90 minutes so
// a bad environment variable can never disable overdue detection.
func NewSnitch(overdueAfter time.Duration) *Snitch {
	if overdueAfter <= 0 {
		overdueAfter = 90 * time.Minute
	}
	return &Snitch{
		status:       "unknown",
		overdueAfter: overdueAfter,
		now:          time.Now,
	}
}

// Ping records a heartbeat and returns the resulting state.
// A failed run still proves the job is alive; silence is the only real alarm.
func (s *Snitch) Ping(status string, durationMs int64, message string) State {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Four fields change together as one snapshot. Splitting this into
	// per-field locks would let a reader observe status from one run and
	// last_ping from another.
	s.status = status
	s.lastPing = s.now()
	s.durationMs = durationMs
	s.message = message

	return s.snapshotLocked()
}

// Snapshot returns the current state without mutating anything.
func (s *Snitch) Snapshot() State {
	s.mu.RLock()
	defer s.mu.RUnlock()

	return s.snapshotLocked()
}

// snapshotLocked must only be called with s.mu held (read or write).
func (s *Snitch) snapshotLocked() State {
	state := State{
		Status:              s.status,
		HasPinged:           !s.lastPing.IsZero(),
		DurationMs:          s.durationMs,
		Message:             s.message,
		OverdueAfterSeconds: int64(s.overdueAfter.Seconds()),
	}

	// Never having pinged is an alarm, not an "all clear": a snitch that only
	// alarms after the first heartbeat hides a job that never starts at all.
	if !state.HasPinged {
		state.Overdue = true
		return state
	}

	lastRun := s.lastPing
	state.LastRun = &lastRun
	state.ElapsedSeconds = int64(s.now().Sub(s.lastPing).Seconds())
	state.Overdue = state.ElapsedSeconds > int64(s.overdueAfter.Seconds())

	return state
}
