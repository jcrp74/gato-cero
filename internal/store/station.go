package store

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"gato-cero-go/internal/proto"
)

// StationFileName es el archivo local donde persiste la identidad de estación.
const StationFileName = "station.json"

// StationConfig persiste URL del Worker e ID de estación sellados durante la instalación.
type StationConfig struct {
	NodeID      string `json:"node_id,omitempty"`
	WorkerURL   string `json:"worker_url,omitempty"`
	ClientHours string `json:"client_hours,omitempty"`
	CRMURL      string `json:"crm_url,omitempty"`
}

// LoadStationConfig lee station.json desde dataDir; si no existe devuelve valores vacíos.
func LoadStationConfig(dataDir string) StationConfig {
	if strings.TrimSpace(dataDir) == "" {
		return StationConfig{}
	}
	data, err := os.ReadFile(filepath.Join(dataDir, StationFileName)) //nolint:gosec // G304: ruta local controlada
	if err != nil {
		return StationConfig{}
	}
	var cfg StationConfig
	if err := json.Unmarshal(data, &cfg); err != nil {
		return StationConfig{}
	}
	return cfg
}

// SaveStationConfig escribe station.json de forma atómica en dataDir.
func SaveStationConfig(dataDir string, cfg StationConfig) error {
	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmpPath := filepath.Join(dataDir, StationFileName+".tmp")
	finalPath := filepath.Join(dataDir, StationFileName)
	if err := os.WriteFile(tmpPath, data, 0o600); err != nil { //nolint:gosec // G304: ruta local controlada
		return err
	}
	if err := os.Remove(finalPath); err != nil && !os.IsNotExist(err) {
		_ = os.Remove(tmpPath) //nolint:gosec // G304: ruta local controlada
		return err
	}
	if err := os.Rename(tmpPath, finalPath); err != nil { //nolint:gosec // G304: ruta local controlada
		_ = os.Remove(tmpPath) //nolint:gosec // G304: ruta local controlada
		return err
	}
	return nil
}

// SanitizeSlug normaliza un identificador ASCII seguro en minúsculas.
func SanitizeSlug(raw string, maxLen int) string {
	var b strings.Builder
	lastDash := false
	for _, r := range strings.ToLower(strings.TrimSpace(raw)) {
		switch {
		case (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9'):
			b.WriteRune(r)
			lastDash = false
		case r == '-' || r == '_' || r == ' ':
			if !lastDash && b.Len() > 0 {
				b.WriteByte('-')
				lastDash = true
			}
		}
		if maxLen > 0 && b.Len() >= maxLen {
			break
		}
	}
	return strings.Trim(b.String(), "-")
}

// DefaultNodeIDFromEnv deriva un ID de estación limpio desde COMPUTERNAME / hostname.
func DefaultNodeIDFromEnv() string {
	host := os.Getenv("COMPUTERNAME")
	if strings.TrimSpace(host) == "" {
		host, _ = os.Hostname()
	}
	slug := SanitizeSlug(host, 28)
	if slug == "" {
		return proto.DefaultNodeID
	}
	return "estacion-" + slug
}

// DefaultCatNameFromEnv sugiere el nombre inicial del gato a partir del nombre del equipo (sin PII).
func DefaultCatNameFromEnv() string {
	host := strings.TrimSpace(os.Getenv("COMPUTERNAME"))
	if host == "" {
		host, _ = os.Hostname()
	}
	slug := SanitizeSlug(host, 12)
	if slug == "" || strings.HasPrefix(slug, "desktop-") || strings.HasPrefix(slug, "win-") || slug == "localhost" {
		return "Mishi"
	}
	return "Mishi (" + slug + ")"
}

// GenerateEphemeralToken genera un token aleatorio de 32 caracteres hex exclusivo para loopback local.
func GenerateEphemeralToken() string {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err == nil {
		return hex.EncodeToString(buf[:])
	}
	return "local-ephemeral-fallback-token-01"
}
