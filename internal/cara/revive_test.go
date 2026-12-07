package cara

import (
	"path/filepath"
	"testing"
	"time"
)

func TestCoreReviverRelaunchesAfterDownThenQuits(t *testing.T) {
	t.Parallel()
	r := NewCoreReviver(t.TempDir())
	t0 := time.Date(2026, 12, 7, 13, 0, 0, 0, time.UTC)
	if a := r.Observe(t0, true); a != ReviveNothing {
		t.Fatalf("conectado: %v", a)
	}
	if a := r.Observe(t0.Add(time.Second), false); a != ReviveNothing {
		t.Fatalf("recién caído: %v", a)
	}
	if a := r.Observe(t0.Add(10*time.Second), false); a != ReviveNothing {
		t.Fatalf("10 s: %v", a)
	}
	if a := r.Observe(t0.Add(17*time.Second), false); a != ReviveLaunch {
		t.Fatalf("16 s sin núcleo: %v", a)
	}
	if a := r.Observe(t0.Add(18*time.Second), false); a != ReviveNothing {
		t.Fatalf("esperando al núcleo nuevo: %v", a)
	}
	if a := r.Observe(t0.Add(20*time.Second), true); a != ReviveQuit {
		t.Fatalf("el núcleo nuevo contesta: %v", a)
	}
	if a := r.Observe(t0.Add(60*time.Second), false); a != ReviveNothing {
		t.Fatalf("tras cerrar, nada más: %v", a)
	}
}

func TestCoreReviverDisabledOnExitAndCappedPerHourAcrossInstances(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	t0 := time.Date(2026, 12, 7, 13, 0, 0, 0, time.UTC)
	off := NewCoreReviver(dir)
	off.Disable() // «Salir de Gato Cero»
	off.Observe(t0, false)
	if a := off.Observe(t0.Add(time.Minute), false); a != ReviveNothing {
		t.Fatalf("tras Salir no relanza: %v", a)
	}
	launches := 0
	for i := 0; i < 5; i++ { // cada cara nueva cuenta en el mismo archivo
		r := NewCoreReviver(dir)
		base := t0.Add(time.Duration(i) * time.Minute)
		r.Observe(base, false)
		if r.Observe(base.Add(20*time.Second), false) == ReviveLaunch {
			launches++
		}
	}
	if launches != ReviveMaxPerHour {
		t.Fatalf("relanzamientos en una hora=%d, tope %d", launches, ReviveMaxPerHour)
	}
	r := NewCoreReviver(dir)
	later := t0.Add(61 * time.Minute)
	r.Observe(later, false)
	if a := r.Observe(later.Add(20*time.Second), false); a != ReviveLaunch {
		t.Fatalf("pasada la hora vuelve a poder: %v", a)
	}
}

func TestCoreRunCommandAndCleanEnv(t *testing.T) {
	t.Parallel()
	cara := filepath.Join("C:", "Programs", "GatoCero", "gato-cara.exe")
	p, args := CoreRunCommand(cara)
	if p != filepath.Join("C:", "Programs", "GatoCero", "gato-core.exe") || len(args) != 2 || args[0] != "--watch-cara" || args[1] != cara {
		t.Fatalf("p=%q args=%v", p, args)
	}
	env := CleanCoreEnv([]string{"PATH=x", "GATO_PIPE_NAME=p", "gato_local_ingest_token=t", "LOCALAPPDATA=y"})
	if len(env) != 2 || env[0] != "PATH=x" || env[1] != "LOCALAPPDATA=y" {
		t.Fatalf("env=%v", env)
	}
}
