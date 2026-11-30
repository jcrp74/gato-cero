package updater

import (
	"context"
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Dónde viven las versiones publicadas (repo público, sin login ni token en la PC).
const (
	// DefaultManifestURL es el latest.json de la última release del repo público.
	DefaultManifestURL = "https://github.com/jcrp74/gato-cero/releases/latest/download/latest.json"
	// AllowedDownloadPrefix es la lista blanca: solo se bajan instaladores de estas releases.
	AllowedDownloadPrefix = "https://github.com/jcrp74/gato-cero/releases/download/"
	// AllowedChangelogPrefix acota el enlace «Qué cambió» que se muestra a la persona.
	AllowedChangelogPrefix = "https://github.com/jcrp74/gato-cero/"
	// MaxInstallerBytes es el tope de descarga del instalador.
	MaxInstallerBytes = 64 << 20
	maxManifestBytes  = 16 << 10
)

// ReleasePublicKeyHex es la llave pública Ed25519 de las releases. La privada vive solo como
// secreto GATO_UPDATE_SIGNING_KEY del repo público (y copia cifrada fuera del repo).
const ReleasePublicKeyHex = "8ed8bc18d545ec831ea81c88cd3272f9539a60d2fa31517381255220b7ba2bea"

// Errores del actualizador automático.
var (
	ErrURLNotAllowed   = errors.New("updater: URL fuera de la lista blanca")
	ErrBadManifest     = errors.New("updater: latest.json inválido")
	ErrTooLarge        = errors.New("updater: descarga supera el tope")
	ErrHTTPStatus      = errors.New("updater: respuesta HTTP no exitosa")
	ErrInvalidVersion  = errors.New("updater: versión inválida")
	ErrNoUpdate        = errors.New("updater: ya está en la última versión")
	ErrReleaseKeyUnset = errors.New("updater: llave pública de releases no configurada")
)

// ReleasePublicKey decodifica ReleasePublicKeyHex.
func ReleasePublicKey() (ed25519.PublicKey, error) {
	b, err := hex.DecodeString(ReleasePublicKeyHex)
	if err != nil || len(b) != ed25519.PublicKeySize {
		return nil, ErrReleaseKeyUnset
	}
	return ed25519.PublicKey(b), nil
}

// Manifest es el contenido de latest.json.
type Manifest struct {
	Version          string `json:"version"`
	URL              string `json:"url"`
	Sha256           string `json:"sha256"`
	SignatureEd25519 string `json:"signature_ed25519"`
	ChangelogURL     string `json:"changelog_url"`
}

// HTTPGetter hace peticiones HTTP; *http.Client lo cumple. Se inyecta para probar sin red.
type HTTPGetter interface {
	Do(req *http.Request) (*http.Response, error)
}

// ParseVersion separa "0.8.12" en partes numéricas.
func ParseVersion(v string) ([]uint64, error) {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if v == "" {
		return nil, ErrInvalidVersion
	}
	parts := strings.Split(v, ".")
	out := make([]uint64, 0, len(parts))
	for _, p := range parts {
		n, err := strconv.ParseUint(p, 10, 32)
		if err != nil {
			return nil, fmt.Errorf("%w: %q", ErrInvalidVersion, v)
		}
		out = append(out, n)
	}
	return out, nil
}

// IsNewer dice si candidate > current comparando numéricamente por partes (faltantes = 0).
func IsNewer(candidate, current string) (bool, error) {
	a, err := ParseVersion(candidate)
	if err != nil {
		return false, err
	}
	b, err := ParseVersion(current)
	if err != nil {
		return false, err
	}
	for i := 0; i < len(a) || i < len(b); i++ {
		var x, y uint64
		if i < len(a) {
			x = a[i]
		}
		if i < len(b) {
			y = b[i]
		}
		if x != y {
			return x > y, nil
		}
	}
	return false, nil
}

// Validate comprueba forma y lista blanca del manifiesto.
func (m Manifest) Validate() error {
	if _, err := ParseVersion(m.Version); err != nil {
		return err
	}
	if !strings.HasPrefix(m.URL, AllowedDownloadPrefix) || strings.Contains(m.URL, "..") {
		return fmt.Errorf("%w: %s", ErrURLNotAllowed, m.URL)
	}
	if m.ChangelogURL != "" && !strings.HasPrefix(m.ChangelogURL, AllowedChangelogPrefix) {
		return fmt.Errorf("%w: changelog %s", ErrURLNotAllowed, m.ChangelogURL)
	}
	if len(m.Sha256) != 64 {
		return fmt.Errorf("%w: sha256", ErrBadManifest)
	}
	if _, err := hex.DecodeString(m.Sha256); err != nil {
		return fmt.Errorf("%w: sha256", ErrBadManifest)
	}
	if len(m.SignatureEd25519) != ed25519.SignatureSize*2 {
		return fmt.Errorf("%w: firma", ErrBadManifest)
	}
	return nil
}

// Staged es un instalador ya bajado y verificado, listo para ejecutarse.
type Staged struct {
	Version      string
	Path         string
	ChangelogURL string
}

// Checker revisa latest.json, baja y verifica el instalador nuevo.
type Checker struct {
	HTTP           HTTPGetter
	ManifestURL    string
	PublicKey      ed25519.PublicKey
	CurrentVersion string
	UpdatesDir     string
	MaxBytes       int64
}

func (c *Checker) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	if url != c.ManifestURL && !strings.HasPrefix(url, AllowedDownloadPrefix) {
		return nil, fmt.Errorf("%w: %s", ErrURLNotAllowed, url)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "gato-cero-updater")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("%w: %d", ErrHTTPStatus, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}

// FetchManifest lee y valida latest.json.
func (c *Checker) FetchManifest(ctx context.Context) (Manifest, error) {
	data, err := c.get(ctx, c.ManifestURL, maxManifestBytes)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, fmt.Errorf("%w: %v", ErrBadManifest, err)
	}
	m.Version = strings.TrimPrefix(strings.TrimSpace(m.Version), "v")
	m.Sha256 = strings.ToLower(strings.TrimSpace(m.Sha256))
	m.SignatureEd25519 = strings.TrimSpace(m.SignatureEd25519)
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// Check devuelve el instalador verificado de una versión más nueva, o ErrNoUpdate.
// Si el archivo ya estaba bajado y verificado, lo reutiliza sin volver a bajarlo.
func (c *Checker) Check(ctx context.Context) (*Staged, error) {
	if len(c.PublicKey) != ed25519.PublicKeySize {
		return nil, ErrReleaseKeyUnset
	}
	m, err := c.FetchManifest(ctx)
	if err != nil {
		return nil, err
	}
	newer, err := IsNewer(m.Version, c.CurrentVersion)
	if err != nil {
		return nil, err
	}
	if !newer {
		return nil, ErrNoUpdate
	}
	if err := os.MkdirAll(c.UpdatesDir, 0o700); err != nil {
		return nil, err
	}
	dst := filepath.Join(c.UpdatesDir, "GatoCero-Setup-"+m.Version+".exe")
	staged := &Staged{Version: m.Version, Path: dst, ChangelogURL: m.ChangelogURL}
	if existing, readErr := os.ReadFile(dst); readErr == nil { //nolint:gosec // G304: ruta propia en LOCALAPPDATA
		if VerifyArtifact(m.Version, existing, m.Sha256, m.SignatureEd25519, c.PublicKey) == nil {
			return staged, nil
		}
	}
	limit := c.MaxBytes
	if limit <= 0 {
		limit = MaxInstallerBytes
	}
	data, err := c.get(ctx, m.URL, limit)
	if err != nil {
		return nil, err
	}
	if err := VerifyArtifact(m.Version, data, m.Sha256, m.SignatureEd25519, c.PublicKey); err != nil {
		return nil, err
	}
	tmp := dst + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return nil, err
	}
	_ = os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return nil, err
	}
	return staged, nil
}
