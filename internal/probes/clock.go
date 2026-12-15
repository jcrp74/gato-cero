package probes

import (
	"sync"
	"time"
)

// SystemClock implementa Clock usando el reloj real del sistema.
type SystemClock struct{}

var processStartMono = time.Now()

// NowMs devuelve los milisegundos desde la época Unix, acotado a >= 0.
func (SystemClock) NowMs() uint64 {
	ms := time.Now().UnixMilli()
	if ms < 0 {
		return 0
	}
	return uint64(ms) //nolint:gosec // G115: rango verificado (ms >= 0)
}

// MonoMs devuelve los milisegundos monótonos transcurridos desde el arranque del proceso.
func (SystemClock) MonoMs() uint64 {
	ms := time.Since(processStartMono).Milliseconds()
	if ms < 0 {
		return 0
	}
	return uint64(ms) //nolint:gosec // G115: rango verificado (ms >= 0)
}

// LocalDateYMD devuelve la fecha local actual en formato YYYY-MM-DD.
func (SystemClock) LocalDateYMD() string {
	return time.Now().In(time.Local).Format("2006-01-02")
}

// LocalHourMinute devuelve la hora y minuto actuales delegando a localHourMinuteOS.
func (SystemClock) LocalHourMinute() (uint8, uint8) {
	return localHourMinuteOS()
}

// FakeClock es un reloj determinista seguro para concurrencia, útil en pruebas.
type FakeClock struct {
	mu      sync.Mutex
	nowMs   uint64
	monoMs  uint64
	dateYMD string
	hour    uint8
	minute  uint8
}

// NewFakeClock crea un FakeClock con el valor inicial de milisegundos y hora/minuto.
func NewFakeClock(startMs uint64, hour, minute uint8) *FakeClock {
	return &FakeClock{
		nowMs:  startMs,
		monoMs: 0,
		hour:   hour,
		minute: minute,
	}
}

// Advance avanza el reloj de pared y el monótono deltaMs milisegundos.
func (fc *FakeClock) Advance(deltaMs uint64) {
	fc.mu.Lock()
	fc.nowMs += deltaMs
	fc.monoMs += deltaMs
	fc.mu.Unlock()
}

// AdvanceWallOnly avanza solo el reloj de pared (simula suspensión/hibernación donde el monótono se congela).
func (fc *FakeClock) AdvanceWallOnly(deltaMs uint64) {
	fc.mu.Lock()
	fc.nowMs += deltaMs
	fc.mu.Unlock()
}

// SetWallMs fija solo el reloj de pared sin mover el monótono (simula fallo CMOS o retroceso de reloj).
func (fc *FakeClock) SetWallMs(ms uint64) {
	fc.mu.Lock()
	fc.nowMs = ms
	fc.mu.Unlock()
}

// SetNowMs fija el valor absoluto del reloj simulado.
func (fc *FakeClock) SetNowMs(ms uint64) {
	fc.mu.Lock()
	fc.nowMs = ms
	fc.mu.Unlock()
}

// SetLocalDateYMD fija la fecha local simulada (YYYY-MM-DD).
func (fc *FakeClock) SetLocalDateYMD(ymd string) {
	fc.mu.Lock()
	fc.dateYMD = ymd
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

// MonoMs devuelve el reloj monótono simulado en milisegundos.
func (fc *FakeClock) MonoMs() uint64 {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return fc.monoMs
}

// LocalDateYMD devuelve la fecha local simulada (o la derivada en UTC de nowMs si no se fijó).
func (fc *FakeClock) LocalDateYMD() string {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	if fc.dateYMD != "" {
		return fc.dateYMD
	}
	return time.UnixMilli(int64(fc.nowMs)).UTC().Format("2006-01-02") //nolint:gosec // G115: uso en pruebas
}

// LocalHourMinute devuelve la hora y minuto simulados.
func (fc *FakeClock) LocalHourMinute() (uint8, uint8) {
	fc.mu.Lock()
	defer fc.mu.Unlock()
	return fc.hour, fc.minute
}
