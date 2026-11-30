package store

import (
	"encoding/json"
	"os"
	"path/filepath"

	"gato-cero-go/internal/proto"
)

// DefaultDataDir devuelve el directorio de datos local por defecto para GatoCero.
// Prioriza LOCALAPPDATA, luego os.UserConfigDir, y como último respaldo os.TempDir.
func DefaultDataDir() string {
	if local := os.Getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "GatoCero")
	}
	if cfg, err := os.UserConfigDir(); err == nil && cfg != "" {
		return filepath.Join(cfg, "GatoCero")
	}
	return filepath.Join(os.TempDir(), "GatoCero")
}

// LoadPreferences carga las preferencias del usuario desde dataDir/prefs.json.
// Si el archivo no existe o el JSON es inválido, devuelve proto.DefaultUserPreferences().
func LoadPreferences(dataDir string) proto.UserPreferences {
	path := filepath.Join(dataDir, PrefsFileName)
	data, err := os.ReadFile(path) //nolint:gosec // G304: ruta local controlada por configuración
	if err != nil {
		return proto.DefaultUserPreferences()
	}
	var prefs proto.UserPreferences
	if err := json.Unmarshal(data, &prefs); err != nil {
		return proto.DefaultUserPreferences()
	}
	return prefs
}

// SavePreferences serializa prefs a JSON indentado y lo escribe de forma atómica
// en dataDir/prefs.json (escribe a .tmp, elimina destino previo y renombra).
func SavePreferences(dataDir string, prefs proto.UserPreferences) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}

	data, err := json.MarshalIndent(prefs, "", "  ")
	if err != nil {
		return err
	}

	tmpPath := filepath.Join(dataDir, PrefsFileName+".tmp")
	finalPath := filepath.Join(dataDir, PrefsFileName)

	if err := os.WriteFile(tmpPath, data, 0o600); err != nil { //nolint:gosec // G304: ruta local controlada por configuración
		return err
	}

	// En Windows, os.Rename falla si el destino ya existe; lo eliminamos primero.
	if err := os.Remove(finalPath); err != nil && !os.IsNotExist(err) {
		_ = os.Remove(tmpPath) //nolint:gosec // G304: ruta local controlada por configuración
		return err
	}

	if err := os.Rename(tmpPath, finalPath); err != nil { //nolint:gosec // G304: ruta local controlada por configuración
		_ = os.Remove(tmpPath) //nolint:gosec // G304: ruta local controlada por configuración
		return err
	}

	return nil
}
