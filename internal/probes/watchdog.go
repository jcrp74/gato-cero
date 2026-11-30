package probes

import (
	"context"
	"os/exec"
	"sync"
	"time"
)

// OSSystemProbe implementa SystemProbe usando las sondas nativas del SO.
type OSSystemProbe struct{}

// NewOSSystemProbe crea una OSSystemProbe lista para uso.
func NewOSSystemProbe() *OSSystemProbe {
	return &OSSystemProbe{}
}

// IsNetworkOnline consulta si la red está activa.
func (p *OSSystemProbe) IsNetworkOnline() bool {
	return isNetworkOnlineOS()
}

// IsChromeRunning consulta si Chrome está en ejecución.
func (p *OSSystemProbe) IsChromeRunning() bool {
	return isChromeRunningOS()
}

// FakeSystemProbe es un doble determinista thread-safe para pruebas.
type FakeSystemProbe struct {
	mu     sync.Mutex
	online bool
	chrome bool
}

// NewFakeSystemProbe crea un FakeSystemProbe con valores iniciales.
func NewFakeSystemProbe(online, chrome bool) *FakeSystemProbe {
	return &FakeSystemProbe{online: online, chrome: chrome}
}

// SetOnline fija el estado de red simulado.
func (f *FakeSystemProbe) SetOnline(v bool) {
	f.mu.Lock()
	f.online = v
	f.mu.Unlock()
}

// SetChromeRunning fija el estado de Chrome simulado.
func (f *FakeSystemProbe) SetChromeRunning(v bool) {
	f.mu.Lock()
	f.chrome = v
	f.mu.Unlock()
}

// IsNetworkOnline devuelve el estado de red simulado.
func (f *FakeSystemProbe) IsNetworkOnline() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.online
}

// IsChromeRunning devuelve el estado de Chrome simulado.
func (f *FakeSystemProbe) IsChromeRunning() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.chrome
}

// OSChildProcess envuelve *exec.Cmd implementando ChildProcess.
type OSChildProcess struct {
	cmd *exec.Cmd
}

// PID devuelve el PID del proceso hijo (0 si no hay proceso).
func (c *OSChildProcess) PID() uint32 {
	if c.cmd.Process == nil {
		return 0
	}
	return uint32(c.cmd.Process.Pid) //nolint:gosec // G115: rango verificado (PID > 0)
}

// Wait bloquea hasta que el proceso hijo termine.
func (c *OSChildProcess) Wait() error {
	return c.cmd.Wait()
}

// Kill termina el proceso hijo.
func (c *OSChildProcess) Kill() error {
	if c.cmd.Process == nil {
		return nil
	}
	return c.cmd.Process.Kill()
}

// OSProcessStarter implementa ProcessStarter usando exec.CommandContext.
type OSProcessStarter struct{}

// Start lanza un proceso hijo sin ventana de consola en Windows.
func (s *OSProcessStarter) Start(ctx context.Context, program string, args []string, env []string) (ChildProcess, error) {
	cmd := exec.CommandContext(ctx, program, args...) //nolint:gosec // G204: programa y args provienen de WatchdogConfig controlado
	cmd.Env = env
	cmd.Stdin = nil
	cmd.Stdout = nil
	cmd.Stderr = nil
	configureHiddenProcess(cmd)
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return &OSChildProcess{cmd: cmd}, nil
}

// ComputeBackoff calcula el delay de backoff y el siguiente índice de intento de forma pura.
// Si uptimeMs >= stableResetMs se reinicia attempt a 0.
func ComputeBackoff(backoffSchedule []uint64, attempt int, uptimeMs uint64, stableResetMs uint64) (delayMs uint64, nextAttempt int) {
	if len(backoffSchedule) == 0 {
		return 0, 0
	}
	if uptimeMs >= stableResetMs {
		attempt = 0
	}
	if attempt < 0 {
		attempt = 0
	}
	idx := attempt
	if idx >= len(backoffSchedule) {
		idx = len(backoffSchedule) - 1
	}
	delayMs = backoffSchedule[idx]
	nextAttempt = attempt + 1
	if nextAttempt > len(backoffSchedule)-1 {
		nextAttempt = len(backoffSchedule) - 1
	}
	return delayMs, nextAttempt
}

// Watchdog supervisa el proceso hijo gato-cara con backoff acotado (invariante C1).
type Watchdog struct {
	cfg       WatchdogConfig
	starter   ProcessStarter
	clock     Clock
	waitDelay func(context.Context, uint64) bool

	mu           sync.Mutex
	childPID     uint32
	restartCount uint64
	stopCh       chan struct{}
	doneCh       chan struct{}
}

// StartWatchdog crea e inicia el supervisor C1 en una goroutine.
func StartWatchdog(ctx context.Context, cfg WatchdogConfig, starter ProcessStarter, clock Clock, waitDelay func(context.Context, uint64) bool) *Watchdog {
	if cfg.StableResetMs == 0 {
		cfg.StableResetMs = WatchdogStableResetMs
	}
	if len(cfg.BackoffMs) == 0 {
		cfg.BackoffMs = DefaultWatchdogBackoffMs()
	}
	if waitDelay == nil {
		waitDelay = defaultWaitDelay
	}
	w := &Watchdog{
		cfg:       cfg,
		starter:   starter,
		clock:     clock,
		waitDelay: waitDelay,
		stopCh:    make(chan struct{}),
		doneCh:    make(chan struct{}),
	}
	go w.run(ctx)
	return w
}

// ChildPID devuelve el PID actual del proceso supervisado (0 si no está activo).
func (w *Watchdog) ChildPID() uint32 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.childPID
}

// RestartCount devuelve el número de reinicios realizados tras un fallo.
func (w *Watchdog) RestartCount() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.restartCount
}

// Stop detiene la supervisión y espera a que la goroutine termine.
func (w *Watchdog) Stop() {
	close(w.stopCh)
	<-w.doneCh
}

func (w *Watchdog) run(ctx context.Context) {
	defer close(w.doneCh)

	attempt := 0
	launchedOnce := false

	for {
		if w.isStopped(ctx) {
			return
		}

		startTime := w.clock.NowMs()

		child, err := w.starter.Start(ctx, w.cfg.Program, w.cfg.Args, w.cfg.Env)
		if err != nil {
			w.setPID(0)
			delay, next := ComputeBackoff(w.cfg.BackoffMs, attempt, 0, w.cfg.StableResetMs)
			attempt = next
			if !w.waitDelay(ctx, delay) {
				return
			}
			continue
		}

		pid := child.PID()
		w.setPID(pid)
		if launchedOnce {
			w.incrementRestart()
		}
		launchedOnce = true

		_ = child.Wait()
		w.setPID(0)

		if w.isStopped(ctx) {
			return
		}

		uptime := w.clock.NowMs() - startTime
		delay, next := ComputeBackoff(w.cfg.BackoffMs, attempt, uptime, w.cfg.StableResetMs)
		attempt = next

		if !w.waitDelay(ctx, delay) {
			return
		}
	}
}

func (w *Watchdog) isStopped(ctx context.Context) bool {
	select {
	case <-w.stopCh:
		return true
	case <-ctx.Done():
		return true
	default:
		return false
	}
}

func (w *Watchdog) setPID(pid uint32) {
	w.mu.Lock()
	w.childPID = pid
	w.mu.Unlock()
}

func (w *Watchdog) incrementRestart() {
	w.mu.Lock()
	w.restartCount++
	w.mu.Unlock()
}

// defaultWaitDelay usa time.NewTimer cancelable por ctx.Done().
func defaultWaitDelay(ctx context.Context, ms uint64) bool {
	if ms == 0 {
		return true
	}
	timer := time.NewTimer(time.Duration(ms) * time.Millisecond) //nolint:gosec // G115: rango verificado (ms >= 0)
	defer timer.Stop()
	select {
	case <-timer.C:
		return true
	case <-ctx.Done():
		return false
	}
}
