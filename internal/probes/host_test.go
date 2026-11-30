package probes

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"testing"
)

// 28/11: los datos de la PC salen en el diagnóstico; en Windows (CI windows-latest) se leen de verdad.
func TestCollectHost(t *testing.T) {
	h := CollectHost()
	if h.OS == "" || h.CPUs <= 0 || h.Arch == "" {
		t.Fatalf("faltan datos básicos: %+v", h)
	}
	if runtime.GOOS == "windows" {
		if !strings.HasPrefix(h.OS, "windows 10.") {
			t.Fatalf("versión de Windows inesperada: %q", h.OS)
		}
		if h.MemTotalMB == 0 || h.MemFreeMB > h.MemTotalMB || h.MemLoadPct > 100 {
			t.Fatalf("memoria incoherente: %+v", h)
		}
		if h.DiskTotalMB == 0 || h.DiskFreeMB > h.DiskTotalMB {
			t.Fatalf("disco incoherente: %+v", h)
		}
		if h.OSUptimeSec == 0 {
			t.Fatalf("sin tiempo encendido: %+v", h)
		}
	}
	// Privacidad: nunca el nombre del equipo ni del usuario de Windows.
	j, _ := json.Marshal(h)
	for _, k := range []string{"COMPUTERNAME", "USERNAME", "USER"} {
		if v := os.Getenv(k); len(v) >= 3 && strings.Contains(strings.ToLower(string(j)), strings.ToLower(v)) {
			t.Fatalf("el diagnóstico contiene %s: %s", k, j)
		}
	}
	t.Logf("host: %s", j)
}
