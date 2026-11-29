package cron

import (
	"sync"
	"testing"
	"time"
)

// fixedClock lets tests move time without sleeping.
type fixedClock struct {
	mu  sync.Mutex
	now time.Time
}

func (f *fixedClock) Now() time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.now
}

func (f *fixedClock) Advance(d time.Duration) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.now = f.now.Add(d)
}

func newTestSnitch(window time.Duration) (*Snitch, *fixedClock) {
	clock := &fixedClock{now: time.Date(2026, 11, 30, 9, 0, 0, 0, time.UTC)}
	s := NewSnitch(window)
	s.now = clock.Now
	return s, clock
}

func TestNeverPingedIsOverdue(t *testing.T) {
	s, _ := newTestSnitch(time.Hour)

	state := s.Snapshot()
	if state.HasPinged {
		t.Error("expected HasPinged false")
	}
	if !state.Overdue {
		t.Error("silence must be treated as overdue, not as healthy")
	}
	if state.LastRun != nil {
		t.Errorf("expected nil LastRun, got %v", state.LastRun)
	}
	if state.Status != "unknown" {
		t.Errorf("expected initial status unknown, got %q", state.Status)
	}
}

func TestPingClearsOverdue(t *testing.T) {
	s, clock := newTestSnitch(time.Hour)

	state := s.Ping(StatusSuccess, 2500, "ok")
	if !state.HasPinged {
		t.Fatal("expected HasPinged true after ping")
	}
	if state.Overdue {
		t.Error("fresh heartbeat must not be overdue")
	}
	if state.ElapsedSeconds != 0 {
		t.Errorf("expected 0 elapsed seconds, got %d", state.ElapsedSeconds)
	}
	if state.Status != StatusSuccess || state.DurationMs != 2500 || state.Message != "ok" {
		t.Errorf("ping fields not stored: %+v", state)
	}

	clock.Advance(59 * time.Minute)
	if s.Snapshot().Overdue {
		t.Error("must not be overdue inside the window")
	}
}

func TestOverdueAfterWindow(t *testing.T) {
	s, clock := newTestSnitch(90 * time.Minute)
	s.Ping(StatusRunning, 10, "")

	clock.Advance(91 * time.Minute)

	state := s.Snapshot()
	if !state.Overdue {
		t.Errorf("expected overdue after 91m (window 90m), elapsed=%ds", state.ElapsedSeconds)
	}
	if state.OverdueAfterSeconds != int64((90 * time.Minute).Seconds()) {
		t.Errorf("unexpected window in state: %d", state.OverdueAfterSeconds)
	}
}

func TestFailedRunStillCountsAsProofOfLife(t *testing.T) {
	s, _ := newTestSnitch(time.Hour)

	state := s.Ping(StatusFailed, 12000, "rsync exit 23")
	if state.Overdue {
		t.Error("a failed-but-heard job is not silent; overdue must stay false")
	}
	if state.Status != StatusFailed {
		t.Errorf("expected failed status, got %q", state.Status)
	}
}

func TestNonPositiveWindowFallsBack(t *testing.T) {
	s := NewSnitch(0)
	if s.overdueAfter != 90*time.Minute {
		t.Errorf("expected 90m fallback, got %v", s.overdueAfter)
	}
}

func TestConcurrentPingAndSnapshot(t *testing.T) {
	s, _ := newTestSnitch(time.Hour)

	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			s.Ping(StatusRunning, 1, "")
		}()
		go func() {
			defer wg.Done()
			s.Snapshot()
		}()
	}
	wg.Wait()
}
