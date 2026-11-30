// Package probes provee las sondas del sistema operativo, reloj inyectable y
// supervisión C1 del proceso hijo gato-cara con backoff acotado, ocultando las
// llamadas nativas de Windows detrás de interfaces con dobles deterministas.
package probes

import "context"

// Constantes de supervisión C1 (puerto 1:1 de watchdog.rs).
const (
	// WatchdogStableResetMs es el tiempo de vida estable (15 s) que reinicia el backoff a 300 ms.
	WatchdogStableResetMs uint64 = 15_000
)

// DefaultWatchdogBackoffMs devuelve la tabla inmutable de reintentos C1 en milisegundos.
func DefaultWatchdogBackoffMs() []uint64 {
	return []uint64{300, 500, 800, 1500, 3000, 5000}
}

// Clock abstrae el reloj del sistema para permitir pruebas deterministas sin time.Sleep.
type Clock interface {
	NowMs() uint64
	LocalHourMinute() (hour uint8, minute uint8)
}

// SystemProbe consulta el estado local de red del SO y si Chrome está en ejecución.
type SystemProbe interface {
	IsNetworkOnline() bool
	IsChromeRunning() bool
}

// ChildProcess representa una instancia viva del proceso supervisado.
type ChildProcess interface {
	PID() uint32
	Wait() error
	Kill() error
}

// ProcessStarter lanza procesos hijos sin ventana de consola en Windows.
type ProcessStarter interface {
	Start(ctx context.Context, program string, args []string, env []string) (ChildProcess, error)
}

// WatchdogConfig configura el supervisor C1 de gato-cara.exe.
type WatchdogConfig struct {
	Program       string
	Args          []string
	Env           []string
	StableResetMs uint64
	BackoffMs     []uint64
}
