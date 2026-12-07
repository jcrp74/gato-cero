package updater

import (
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"
)

func TestPruneUpdatesKeepsTwoNewestAndDropsOldTmp(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)
	for _, n := range []string{"GatoCero-Setup-0.8.3.exe", "GatoCero-Setup-0.8.10.exe", "GatoCero-Setup-0.8.9.exe", "GatoCero-Setup-0.8.11.exe",
		"otro.exe", "GatoCero-Setup-raro.exe", "applied_update.json", "viejo.exe.tmp", "nuevo.exe.tmp"} {
		if err := os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.Chtimes(filepath.Join(dir, "viejo.exe.tmp"), now.Add(-2*time.Hour), now.Add(-2*time.Hour))
	_ = os.Chtimes(filepath.Join(dir, "nuevo.exe.tmp"), now.Add(-time.Minute), now.Add(-time.Minute))
	removed := PruneUpdates(dir, filepath.Join(dir, "GatoCero-Setup-0.8.11.exe"), KeepInstallers, now)
	sort.Strings(removed)
	want := []string{"GatoCero-Setup-0.8.3.exe", "GatoCero-Setup-0.8.9.exe", "viejo.exe.tmp"}
	if len(removed) != len(want) {
		t.Fatalf("borrados=%v", removed)
	}
	for i := range want {
		if removed[i] != want[i] {
			t.Fatalf("borrados=%v, quería %v", removed, want)
		}
	}
	for _, n := range []string{"GatoCero-Setup-0.8.11.exe", "GatoCero-Setup-0.8.10.exe", "otro.exe", "GatoCero-Setup-raro.exe", "applied_update.json", "nuevo.exe.tmp"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("%s debía quedar: %v", n, err)
		}
	}
}

func TestPruneUpdatesNeverRemovesTheStagedOne(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	// El preparado es más viejo que otros que hay en la carpeta (por ejemplo, un latest.json que retrocedió).
	for _, n := range []string{"GatoCero-Setup-0.9.0.exe", "GatoCero-Setup-0.9.1.exe", "GatoCero-Setup-0.8.5.exe"} {
		_ = os.WriteFile(filepath.Join(dir, n), []byte("x"), 0o600)
	}
	PruneUpdates(dir, filepath.Join(dir, "GatoCero-Setup-0.8.5.exe"), 2, time.Now())
	for _, n := range []string{"GatoCero-Setup-0.8.5.exe", "GatoCero-Setup-0.9.1.exe"} {
		if _, err := os.Stat(filepath.Join(dir, n)); err != nil {
			t.Errorf("%s debía quedar: %v", n, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "GatoCero-Setup-0.9.0.exe")); !os.IsNotExist(err) {
		t.Error("0.9.0 debía borrarse (quedan 2)")
	}
}
