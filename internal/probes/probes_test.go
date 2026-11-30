package probes

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
)

func TestFakeAndSystemClockValidRanges(t *testing.T) {
	t.Parallel()

	sys := &SystemClock{}
	now := sys.NowMs()
	if now < 1_700_000_000_000 {
		t.Errorf("expected realistic epoch ms, got %d", now)
	}
	h, m := sys.LocalHourMinute()
	if h >= 24 || m >= 60 {
		t.Errorf("invalid hour/minute from SystemClock: %d:%d", h, m)
	}

	fc := NewFakeClock(1_000, 14, 30)
	if fc.NowMs() != 1_000 {
		t.Fatalf("got %d, want 1000", fc.NowMs())
	}
	fc.Advance(500)
	if fc.NowMs() != 1_500 {
		t.Fatalf("got %d, want 1500", fc.NowMs())
	}
	fc.SetLocalHourMinute(22, 15)
	fh, fm := fc.LocalHourMinute()
	if fh != 22 || fm != 15 {
		t.Errorf("got %d:%d, want 22:15", fh, fm)
	}
	fc.SetNowMs(9_000)
	if fc.NowMs() != 9_000 {
		t.Errorf("got %d, want 9000", fc.NowMs())
	}
}

func TestFakeSystemProbe(t *testing.T) {
	t.Parallel()

	p := NewFakeSystemProbe(true, false)
	if !p.IsNetworkOnline() || p.IsChromeRunning() {
		t.Fatalf("unexpected initial state")
	}
	p.SetOnline(false)
	p.SetChromeRunning(true)
	if p.IsNetworkOnline() || !p.IsChromeRunning() {
		t.Fatalf("unexpected updated state")
	}
}

func TestComputeBackoffScheduleAndReset(t *testing.T) {
	t.Parallel()

	sched := DefaultWatchdogBackoffMs()
	wantDelays := []uint64{300, 500, 800, 1500, 3000, 5000, 5000}
	attempt := 0
	for i, want := range wantDelays {
		got, next := ComputeBackoff(sched, attempt, 1_000, WatchdogStableResetMs)
		if got != want {
			t.Errorf("step %d: delay = %d, want %d", i, got, want)
		}
		attempt = next
	}

	// Uptime >= 15s resets backoff back to 300ms (attempt 0 -> next 1).
	delayAfterStable, nextAfterStable := ComputeBackoff(sched, attempt, WatchdogStableResetMs, WatchdogStableResetMs)
	if delayAfterStable != 300 || nextAfterStable != 1 {
		t.Errorf("after stable uptime: got delay=%d next=%d, want 300, 1", delayAfterStable, nextAfterStable)
	}
}

type fakeChild struct {
	pid    uint32
	exitCh chan struct{}
	killed atomic.Bool
}

func (c *fakeChild) PID() uint32 { return c.pid }

func (c *fakeChild) Wait() error {
	<-c.exitCh
	return errors.New("process exited")
}

func (c *fakeChild) Kill() error {
	if c.killed.CompareAndSwap(false, true) {
		close(c.exitCh)
	}
	return nil
}

type fakeStarter struct {
	mu       sync.Mutex
	nextPID  uint32
	spawned  chan *fakeChild
	children []*fakeChild
}

func newFakeStarter() *fakeStarter {
	return &fakeStarter{
		nextPID: 1000,
		spawned: make(chan *fakeChild, 16),
	}
}

func (s *fakeStarter) Start(ctx context.Context, _ string, _ []string, _ []string) (ChildProcess, error) {
	s.mu.Lock()
	s.nextPID++
	ch := &fakeChild{
		pid:    s.nextPID,
		exitCh: make(chan struct{}),
	}
	s.children = append(s.children, ch)
	s.mu.Unlock()

	go func() {
		<-ctx.Done()
		_ = ch.Kill()
	}()

	s.spawned <- ch
	return ch, nil
}

func TestWatchdogSupervisesRelaunchesAndStopsCleanly(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	fc := NewFakeClock(10_000, 10, 0)
	starter := newFakeStarter()
	var recordedDelays []uint64
	var delayMu sync.Mutex

	waitDelay := func(wctx context.Context, ms uint64) bool {
		delayMu.Lock()
		recordedDelays = append(recordedDelays, ms)
		delayMu.Unlock()
		select {
		case <-wctx.Done():
			return false
		default:
			fc.Advance(ms)
			return true
		}
	}

	wd := StartWatchdog(ctx, WatchdogConfig{
		Program:       "gato-cara.exe",
		StableResetMs: WatchdogStableResetMs,
		BackoffMs:     DefaultWatchdogBackoffMs(),
	}, starter, fc, waitDelay)

	// 1st spawn
	c1 := <-starter.spawned
	if wd.RestartCount() != 0 {
		t.Errorf("expected 0 restarts initially, got %d", wd.RestartCount())
	}

	// Simulate crash after 2s (< 15s) -> relaunches with 300ms backoff
	fc.Advance(2_000)
	_ = c1.Kill()

	c2 := <-starter.spawned
	if c2.PID() == c1.PID() {
		t.Errorf("expected new child PID after restart")
	}

	// Simulate crash after another 2s -> relaunches with 500ms backoff
	fc.Advance(2_000)
	_ = c2.Kill()

	c3 := <-starter.spawned
	if wd.RestartCount() < 1 {
		t.Errorf("expected restart count >= 1, got %d", wd.RestartCount())
	}

	// Stop cleanly: cancel ctx + wd.Stop()
	cancel()
	_ = c3.Kill()
	wd.Stop()

	delayMu.Lock()
	defer delayMu.Unlock()
	if len(recordedDelays) < 2 || recordedDelays[0] != 300 || recordedDelays[1] != 500 {
		t.Errorf("unexpected backoff sequence: %v", recordedDelays)
	}
}
