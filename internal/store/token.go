package store

import (
	"os"
	"path/filepath"
	"strings"
)

// TokenStore persistencia local del bearer token de estación, cifrado con DPAPI
// (o Protector inyectado) con fallback a la variable de entorno GATO_TOKEN
// y al token de demo por defecto.
type TokenStore struct {
	tokenFile string
	protector Protector
}

// NewTokenStore crea un TokenStore en dataDir usando el Protector por defecto
// (DPAPI en Windows, simulación XOR en otros SO).
func NewTokenStore(dataDir string) *TokenStore {
	return NewTokenStoreWithProtector(dataDir, newDefaultProtector())
}

// NewTokenStoreWithProtector crea un TokenStore en dataDir con un Protector
// inyectado (útil para pruebas).
func NewTokenStoreWithProtector(dataDir string, p Protector) *TokenStore {
	return &TokenStore{
		tokenFile: filepath.Join(dataDir, TokenFileName),
		protector: p,
	}
}

// NewCRMTokenStore crea un TokenStore para el token de servicio del CRM en dataDir.
func NewCRMTokenStore(dataDir string) *TokenStore {
	return &TokenStore{
		tokenFile: filepath.Join(dataDir, CRMTokenFileName),
		protector: newDefaultProtector(),
	}
}

// LoadOptional devuelve el token desde envVar (si no está vacía) o desde el archivo DPAPI en disco.
// Si no existe ninguno, devuelve cadena vacía sin crear archivo demo.
func (ts *TokenStore) LoadOptional(envVar string) string {
	if envVar != "" {
		if envTok := strings.TrimSpace(os.Getenv(envVar)); envTok != "" {
			return envTok
		}
	}
	if blob, err := os.ReadFile(ts.tokenFile); err == nil { //nolint:gosec // G304: ruta local controlada por configuración
		if plain, err := ts.protector.Unprotect(blob); err == nil {
			if s := strings.TrimSpace(string(plain)); s != "" {
				return s
			}
		}
	}
	return ""
}

// TokenFile devuelve la ruta del archivo cifrado en disco.
func (ts *TokenStore) TokenFile() string {
	return ts.tokenFile
}

// SaveToken cifra el token con DPAPI y lo escribe de forma atómica
// (escritura a .dpapi.tmp seguida de rename) con permisos 0o600.
func (ts *TokenStore) SaveToken(token string) error {
	if parent := filepath.Dir(ts.tokenFile); parent != "" {
		if err := os.MkdirAll(parent, 0o700); err != nil {
			return err
		}
	}

	protected, err := ts.protector.Protect([]byte(token))
	if err != nil {
		return err
	}

	tmp := ts.tokenFile + ".tmp"
	if err := os.WriteFile(tmp, protected, 0o600); err != nil { //nolint:gosec // G302: ruta local controlada por configuración
		return err
	}

	_ = os.Remove(ts.tokenFile) //nolint:gosec // G304: ruta local controlada por configuración
	if err := os.Rename(tmp, ts.tokenFile); err != nil {
		_ = os.Remove(tmp) //nolint:gosec // G304: ruta local controlada por configuración
		return err
	}
	return nil
}

// LoadOrDefault resuelve el token de estación con la siguiente prioridad:
//  1. Variable de entorno GATO_TOKEN (si no está vacía tras trim).
//  2. Archivo DPAPI descifrado en disco (si es válido y no vacío).
//  3. DefaultDemoToken (se guarda best-effort cifrado).
func (ts *TokenStore) LoadOrDefault() string {
	if envTok := os.Getenv("GATO_TOKEN"); envTok != "" {
		trimmed := strings.TrimSpace(envTok)
		if trimmed != "" {
			return trimmed
		}
	}

	if blob, err := os.ReadFile(ts.tokenFile); err == nil { //nolint:gosec // G304: ruta local controlada por configuración
		if plain, err := ts.protector.Unprotect(blob); err == nil {
			s := strings.TrimSpace(string(plain))
			if s != "" {
				return s
			}
		}
	}

	_ = ts.SaveToken(DefaultDemoToken)
	return DefaultDemoToken
}
