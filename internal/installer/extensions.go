package installer

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// DefaultExtensionIDs contiene los IDs de extensión base autorizados desde el primer arranque (Alexa).
var DefaultExtensionIDs = []string{
	"njnilegieoakpmdaeedcplhnniamphbo",
	"hgdmaogmelgegkfcnbjpoccndccebhje", // extensión de ventas de apps (Rappi/PedidosYa) del CRM, clave fija desde el 28/11
	"aobbnbnhaljcfeboiggibkaijkmoimcf", // Puente Alexa – Timers, clave fija desde el 28/11
}

// IsValidExtensionID valida que un ID de extensión Chromium tenga exactamente 32 letras en 'a'..'p'.
func IsValidExtensionID(id string) bool {
	if len(id) != 32 {
		return false
	}
	for i := 0; i < len(id); i++ {
		if id[i] < 'a' || id[i] > 'p' {
			return false
		}
	}
	return true
}

// MergeExtensionIDs combina y normaliza listas de IDs válidos preservando orden determinista sin duplicados.
func MergeExtensionIDs(groups ...[]string) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, g := range groups {
		for _, raw := range g {
			id := strings.ToLower(strings.TrimSpace(raw))
			if !IsValidExtensionID(id) {
				continue
			}
			if _, ok := seen[id]; ok {
				continue
			}
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out
}

// DiscoverBrowserExtensionIDs inspecciona perfiles locales de Chrome y Edge en busca de extensiones
// empaquetadas o descomprimidas que usen el puente Native Messaging de Gato Cero.
func DiscoverBrowserExtensionIDs(localAppData string) []string {
	if strings.TrimSpace(localAppData) == "" {
		return nil
	}
	userDataRoots := []string{
		filepath.Join(localAppData, "Google", "Chrome", "User Data"),
		filepath.Join(localAppData, "Microsoft", "Edge", "User Data"),
	}
	found := make(map[string]struct{})
	for _, root := range userDataRoots {
		entries, err := os.ReadDir(filepath.Clean(root))
		if err != nil {
			continue
		}
		for _, ent := range entries {
			if !ent.IsDir() {
				continue
			}
			name := ent.Name()
			if name != "Default" && !strings.HasPrefix(name, "Profile ") {
				continue
			}
			profileDir := filepath.Join(root, name)
			scanPackedExtensions(filepath.Join(profileDir, "Extensions"), found)
			scanProfilePreferences(filepath.Join(profileDir, "Preferences"), found)
			scanProfilePreferences(filepath.Join(profileDir, "Secure Preferences"), found)
		}
	}
	out := make([]string, 0, len(found))
	for id := range found {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

func scanPackedExtensions(extRoot string, out map[string]struct{}) {
	extDirs, err := os.ReadDir(filepath.Clean(extRoot))
	if err != nil {
		return
	}
	for _, extEnt := range extDirs {
		if !extEnt.IsDir() {
			continue
		}
		id := strings.ToLower(extEnt.Name())
		if !IsValidExtensionID(id) {
			continue
		}
		verDirs, err := os.ReadDir(filepath.Join(extRoot, extEnt.Name()))
		if err != nil {
			continue
		}
		for _, verEnt := range verDirs {
			if !verEnt.IsDir() {
				continue
			}
			verPath := filepath.Join(extRoot, extEnt.Name(), verEnt.Name())
			if dirLooksLikeGatoConnector(verPath) {
				out[id] = struct{}{}
				break
			}
		}
	}
}

type chromePrefs struct {
	Extensions struct {
		Settings map[string]struct {
			Path     string          `json:"path"`
			Manifest json.RawMessage `json:"manifest"`
		} `json:"settings"`
	} `json:"extensions"`
}

type extManifestSubset struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions"`
}

func scanProfilePreferences(prefsPath string, out map[string]struct{}) {
	clean := filepath.Clean(prefsPath)
	info, err := os.Stat(clean)
	if err != nil || info.IsDir() || info.Size() > 16*1024*1024 {
		return
	}
	raw, err := os.ReadFile(clean) //nolint:gosec // G304: lectura acotada de preferencias locales del navegador
	if err != nil {
		return
	}
	var prefs chromePrefs
	if err := json.Unmarshal(raw, &prefs); err != nil {
		return
	}
	for rawID, entry := range prefs.Extensions.Settings {
		id := strings.ToLower(strings.TrimSpace(rawID))
		if !IsValidExtensionID(id) {
			continue
		}
		if len(entry.Manifest) > 0 && manifestBytesMatchGato(entry.Manifest) {
			out[id] = struct{}{}
			continue
		}
		if entry.Path != "" && filepath.IsAbs(entry.Path) && dirLooksLikeGatoConnector(entry.Path) {
			out[id] = struct{}{}
		}
	}
}

func dirLooksLikeGatoConnector(dir string) bool {
	cleanDir := filepath.Clean(dir)
	if _, err := os.Stat(filepath.Join(cleanDir, "gato-bridge.js")); err == nil {
		return true
	}
	mPath := filepath.Join(cleanDir, "manifest.json")
	info, err := os.Stat(mPath)
	if err != nil || info.IsDir() || info.Size() > 256*1024 {
		return false
	}
	raw, err := os.ReadFile(mPath) //nolint:gosec // G304: lectura acotada de manifest.json de extensión
	if err != nil {
		return false
	}
	return manifestBytesMatchGato(raw)
}

func manifestBytesMatchGato(raw []byte) bool {
	var m extManifestSubset
	if err := json.Unmarshal(raw, &m); err != nil {
		return false
	}
	hasNM := false
	for _, p := range m.Permissions {
		if p == "nativeMessaging" {
			hasNM = true
			break
		}
	}
	if !hasNM {
		return false
	}
	combined := strings.ToLower(m.Name + " " + m.Description + " " + string(raw))
	for _, kw := range []string{"gato", "visorperu", "puente alexa", "pedidosya", "rappi", "indrive"} {
		if strings.Contains(combined, kw) {
			return true
		}
	}
	return false
}
