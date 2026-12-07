package cara

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Recuperación del núcleo (7/12, T-gato-autoreparacion). gato-core supervisa a gato-cara, pero nadie supervisaba a
// gato-core: si caía de día, quedaba caído hasta el próximo inicio de sesión. Ahora la cara, cuando la lanzó el núcleo
// (no en modo autónomo ni demo), nota que el núcleo no responde y lo relanza con el MISMO comando del inicio automático
// (`gato-core.exe --watch-cara gato-cara.exe`). Cuando el núcleo nuevo contesta, esta cara se cierra: el núcleo nuevo ya
// abrió la suya. Si gato-core está corriendo (por ejemplo, relanzado por otro vigilante), su tubería responde y aquí no
// se hace nada; un segundo gato-core no puede abrir la misma tubería y sale solo, así que dos vigilantes no se pisan.
const (
	// ReviveDownAfter: cuánto tiempo seguido sin respuesta del núcleo antes de relanzarlo (la cara pregunta cada 900 ms).
	ReviveDownAfter = 15 * time.Second
	// ReviveMaxPerHour: tope de relanzamientos por hora, contado en disco (core_revive.json) para que valga entre caras.
	ReviveMaxPerHour = 3
	reviveFileName   = "core_revive.json"
)

// CoreReviver decide cuándo relanzar gato-core. Sin goroutines ni sleeps: se le pasa la hora en cada observación.
type CoreReviver struct {
	mu        sync.Mutex
	dataDir   string
	downAfter time.Duration
	maxHour   int
	disabled  bool
	downSince time.Time
	waiting   bool // ya se relanzó y se espera que el núcleo nuevo conteste
}

// NewCoreReviver crea el vigilante del núcleo. dataDir guarda el conteo por hora.
func NewCoreReviver(dataDir string) *CoreReviver {
	return &CoreReviver{dataDir: dataDir, downAfter: ReviveDownAfter, maxHour: ReviveMaxPerHour}
}

// Disable apaga el vigilante para siempre (la persona eligió «Salir de Gato Cero»: el núcleo se cierra a propósito).
func (r *CoreReviver) Disable() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.disabled = true
}

// ReviveAction es lo que debe hacer la cara después de una observación.
type ReviveAction int

const (
	// ReviveNothing indica seguir igual.
	ReviveNothing ReviveAction = iota
	// ReviveLaunch indica lanzar gato-core ahora (el conteo por hora ya quedó anotado).
	ReviveLaunch
	// ReviveQuit indica que el núcleo relanzado ya contesta y esta cara debe cerrarse (el núcleo nuevo abrió otra).
	ReviveQuit
)

// Observe recibe si el núcleo contestó en esta vuelta y devuelve qué hacer.
func (r *CoreReviver) Observe(now time.Time, connected bool) ReviveAction {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.disabled {
		return ReviveNothing
	}
	if connected {
		r.downSince = time.Time{}
		if r.waiting {
			r.waiting = false
			r.disabled = true
			return ReviveQuit
		}
		return ReviveNothing
	}
	if r.downSince.IsZero() {
		r.downSince = now
		return ReviveNothing
	}
	if now.Sub(r.downSince) < r.downAfter {
		return ReviveNothing
	}
	r.downSince = now // la próxima prueba, otra espera completa
	if !r.takeSlot(now) {
		return ReviveNothing
	}
	r.waiting = true
	return ReviveLaunch
}

// LaunchFailed deshace la espera si no se pudo lanzar el núcleo (el intento igual cuenta para el tope).
func (r *CoreReviver) LaunchFailed() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.waiting = false
}

type reviveLog struct {
	T []int64 `json:"t"`
}

// takeSlot anota un relanzamiento si en la última hora hubo menos de maxHour (requiere r.mu).
func (r *CoreReviver) takeSlot(now time.Time) bool {
	path := filepath.Join(r.dataDir, reviveFileName)
	var log reviveLog
	if data, err := os.ReadFile(path); err == nil { //nolint:gosec // G304: ruta propia en LOCALAPPDATA
		_ = json.Unmarshal(data, &log)
	}
	keep := log.T[:0]
	for _, t := range log.T {
		if age := now.Sub(time.UnixMilli(t)); age >= 0 && age < time.Hour {
			keep = append(keep, t)
		}
	}
	if len(keep) >= r.maxHour {
		return false
	}
	keep = append(keep, now.UnixMilli())
	data, _ := json.Marshal(reviveLog{T: keep})
	if r.dataDir == "" || os.MkdirAll(r.dataDir, 0o700) != nil || os.WriteFile(path, data, 0o600) != nil {
		return false // sin poder contar, no se relanza (evita un bucle sin tope)
	}
	return true
}

// CoreRunCommand arma el comando del inicio automático (igual que installer.Install): gato-core.exe junto a la cara.
func CoreRunCommand(caraExe string) (program string, args []string) {
	dir := filepath.Dir(caraExe)
	return filepath.Join(dir, "gato-core.exe"), []string{"--watch-cara", caraExe}
}

// CleanCoreEnv quita del entorno las variables GATO_* que el núcleo viejo le pasó a la cara, para que el núcleo nuevo
// arranque igual que desde el inicio automático (sin heredar, por ejemplo, la llave efímera del ingreso local).
func CleanCoreEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if strings.HasPrefix(strings.ToUpper(kv), "GATO_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}
