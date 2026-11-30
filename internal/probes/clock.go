package probes

import (
	"sync"
	"time"
)

// SystemClock implementa Clock usando el reloj real del sistema.
type SystemClock struct{}

// NowMs devuelve los milisegundos desde la época Unix, acotado a >= 0.
func (SystemClock) NowMs() uint64 {
	ms := time.Now().UnixMilli()
	if ms < 0 {
		return 0
	}
	return uint64(ms) //nolint:gosec // G115: rango verificado (ms >= 0)
}

// LocalHourMinute devuelve la hora y minuto actuales delegando a localHourMinuteOS.
func (SystemClock) LocalHourMinute() (uint8, uint8) {
	return localHourMinuteOS()
}

// FakeClock es un reloj determinista seguro para concurrencia, útil en pruebas.
type FakeClock struct {
	mu     sync.Mutex
	nowMs  uint64
	hour   uint8
	minute uint8
}

// NewFakeClock crea un FakeClock con el valor inicial de milisegundos y hora/minuto.
func NewFakeClock(startMs uint64, hour, minute uint8) *FakeClock {
	return &FakeClock{
		nowMs:  startMs,
		hour:   hour,
		minute: minute,
	}
}

// Advance avanza el reloj simulado deltaMs milisegundos.
func (fc *FakeClock) Advance(deltaMs uint64) {
	fc.mu.Lock()
	fc.nowMs += deltaMs
	fc.mu.Unlock()
}

// SetNowMs fija el valor absoluto del reloj simulado.
func (fc *FakeClock) SetNowMs(ms uint64) {
	fc.mu.Lock()
	fc.nowMs = ms
	fc.mu.Unlock()
}

// SetLocalHourMinute fija la hora y minuto simulados.
func (fc *FakeClock) SetLocalHourMinute(hour, minute uint8) {
	fc.mu.Lock()
	fc.hour = hour
	fc.minute = minute
	fc.mu.Unlock()
}

// NowMs devuelve los milisegundos actuales del reloj simulado.
func (fc *FakeClock) NowMs() uint64 {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return fc.nowMs
}

// LocalHourMinute devuelve la hora y minuto simulados.
func (fc *FakeClock) LocalHourMinute() (uint8, uint8) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return fc.hour, fc.minute
}
