package main

import (
	"context"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gato-cero-go/internal/probes"
)

type fakeChild struct {
	pid    uint32
	done   chan struct{}
	once   sync.Once
	killed atomic.Bool
}

func newFakeChild(pid uint32) *fakeChild {
	return &fakeChild{pid: pid, done: make(chan struct{})}
}

func (c *fakeChild) PID() uint32 { return c.pid }

func (c *fakeChild) Wait() error {
	<-c.done
	return nil
}

func (c *fakeChild) Kill() error {
	c.killed.Store(true)
	c.once.Do(func() { close(c.done) })
	return nil
}

type fakeStarter struct {
	mu      sync.Mutex
	starts  int
	started chan *fakeChild
}

func (s *fakeStarter) Start(_ context.Context, _ string, _ []string, _ []string) (probes.ChildProcess, error) {
	s.mu.Lock()
	s.starts++
	ch := newFakeChild(uint32(1000 + s.starts)) //nolint:gosec // G115: contador pequeño en prueba
	s.mu.Unlock()
	select {
	case s.started <- ch:
	default:
	}
	return ch, nil
}

func (s *fakeStarter) StartCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.starts
}

func TestClearStaleSentinelOnStartup(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	path := shutdownSentinelPath(dir)
	if err := os.WriteFile(path, []byte("stale\n"), 0o600); err != nil {
		t.Fatalf("write stale sentinel: %v", err)
	}

	clearShutdownSentinel(dir)
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("stale sentinel still exists: err=%v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	triggered := atomic.Bool{}
	stop := startShutdownWatcher(ctx, dir, 10*time.Millisecond, func() {
		triggered.Store(true)
		cancel()
	})
	defer stop()

	select {
	case <-ctx.Done():
		t.Fatal("ctx should not cancel after clearing stale sentinel")
	case <-time.After(40 * time.Millisecond):
	}
	if triggered.Load() {
		t.Fatal("watcher triggered unexpectedly after clearing stale sentinel")
	}
}

func TestShutdownSentinelStopsCoreAndWatchdogWithoutRelaunch(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	clearShutdownSentinel(dir)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	stopSentinel := startShutdownWatcher(ctx, dir, 10*time.Millisecond, cancel)
	defer stopSentinel()

	starter := &fakeStarter{started: make(chan *fakeChild, 4)}
	wd := probes.StartWatchdog(ctx, probes.WatchdogConfig{
		Program:       "gato-cara.exe",
		StableResetMs: probes.WatchdogStableResetMs,
		BackoffMs:     []uint64{10, 20},
	}, starter, probes.NewFakeClock(1000, 12, 0), nil)

	var firstChild *fakeChild
	select {
	case firstChild = <-starter.started:
	case <-time.After(2 * time.Second):
		t.Fatal("watchdog did not start initial gato-cara process")
	}

	// Escribe shutdown.req directamente (como hace gato-cara::requestCoreShutdown).
	path := shutdownSentinelPath(dir)
	if err := os.WriteFile(path, []byte("shutdown\n"), 0o600); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}

	select {
	case <-ctx.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("core context was not cancelled by shutdown sentinel")
	}

	// Simula que gato-cara cierra (app.Quit) al recibir confirmación del core; watchdog no debe relanzarla.
	_ = firstChild.Kill()
	stopSentinel()
	wd.Stop()

	if !firstChild.killed.Load() {
		t.Error("expected supervised gato-cara process to be stopped")
	}
	if got := starter.StartCount(); got != 1 {
		t.Errorf("watchdog relaunched gato-cara after shutdown: starts = %d, want 1", got)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("sentinel file should be removed after confirmation, err=%v", err)
	}
}
