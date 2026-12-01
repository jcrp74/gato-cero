package installer

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Constantes públicas de identidad e instalación HKCU.
const (
	AppDisplayName = "Gato Cero"
	AppPublisher   = "Visor Peru"
	AppVersion     = "0.7.0"
	NativeHostName = "pe.visorperu.gato_cero"
)

// RequiredBinaries enumera los ejecutables embebidos en GatoCero-Setup.exe.
var RequiredBinaries = []string{
	"gato-core.exe",
	"gato-cara.exe",
	"gato-nm-host.exe",
	"gato-uninstall.exe",
}

// PayloadManifest contiene los hashes SHA-256 esperados de los binarios embebidos.
type PayloadManifest struct {
	Version string            `json:"version"`
	Files   map[string]string `json:"files"`
}

// StationProvision modela el archivo opcional estacion.json colocado junto al instalador.
type StationProvision struct {
	WorkerURL    string   `json:"worker_url,omitempty"`
	NodeID       string   `json:"node_id,omitempty"`
	StationToken string   `json:"station_token,omitempty"`
	ExtensionIDs []string `json:"extension_ids,omitempty"`
}

// UninstallEntry agrupa los metadatos que se registran en Aplicaciones instaladas de Windows (HKCU).
type UninstallEntry struct {
	DisplayName          string
	DisplayVersion       string
	Publisher            string
	DisplayIcon          string
	InstallLocation      string
	UninstallString      string
	QuietUninstallString string
	EstimatedSizeKB      uint32
}

// OSOps abstrae las operaciones específicas de Windows para permitir pruebas unitarias deterministas.
type OSOps interface {
	CheckWebView2() error
	StopRunningProcesses(names []string) error
	RegisterNativeMessaging(manifestPath string) error
	RegisterAutoStart(runCommand string) error
	RegisterUninstaller(entry UninstallEntry) error
	CreateShortcut(shortcutPath, targetExe, args, workDir, iconPath, description string) error
	SealStationConfig(coreExe, dataDir string, prov StationProvision) error
	LaunchCore(coreExe, caraExe string) error
	UnregisterAll() error
	RemoveShortcut(shortcutPath string) error
	ShowInfoDialog(title, message string)
	ShowErrorDialog(title, message string)
	AskConfirmDialog(title, message string) bool
}

// InstallConfig configura la ejecución de Install.
type InstallConfig struct {
	InstallDir        string
	DataDir           string
	LocalAppData      string
	AppData           string
	DesktopDir        string
	ProvisionPath     string
	ExtraExtensionIDs []string
	SkipAutoStart     bool
	DesktopShortcut   bool
	NoLaunch          bool
	SkipWebView2Check bool
	// RetryWait espera entre reintentos de escritura (time.Sleep si es nil; las pruebas lo inyectan).
	RetryWait func(time.Duration)
}

// gatoProcesses se cierran en este orden: primero gato-core, que es quien vigila y relanza a gato-cara;
// si se cerrara gato-cara primero, gato-core lo volvería a abrir y su .exe quedaría en uso.
var gatoProcesses = []string{"gato-core", "gato-cara", "gato-nm-host"}

// Reintentos al reemplazar un binario: taskkill vuelve antes de que Windows suelte el .exe.
const (
	binaryWriteAttempts   = 10
	binaryWriteRetryDelay = 500 * time.Millisecond
)

// writeBinaryWithRetry reemplaza un binario; si está en uso, vuelve a cerrar los procesos y reintenta.
func writeBinaryWithRetry(dst string, data []byte, ops OSOps, wait func(time.Duration)) error {
	var err error
	for attempt := 0; attempt < binaryWriteAttempts; attempt++ {
		if err = writeFileAtomic(dst, data, 0o600); err == nil {
			return nil
		}
		_ = ops.StopRunningProcesses(gatoProcesses)
		wait(binaryWriteRetryDelay)
	}
	return err
}

// InstallResult resume el resultado de una instalación exitosa.
type InstallResult struct {
	InstallDir       string
	ManifestPath     string
	ExtensionIDs     []string
	StationSealed    bool
	StartMenuLnkPath string
}

// UninstallConfig configura la desinstalación en espacio de usuario.
type UninstallConfig struct {
	InstallDir string
	DataDir    string
	AppData    string
	DesktopDir string
	PurgeData  bool
}

type nativeMessagingManifest struct {
	Name           string   `json:"name"`
	Description    string   `json:"description"`
	Path           string   `json:"path"`
	Type           string   `json:"type"`
	AllowedOrigins []string `json:"allowed_origins"`
}

// ResolveDefaultPaths rellena las rutas HKCU por defecto usando variables de entorno de Windows.
func ResolveDefaultPaths(cfg *InstallConfig) error {
	if cfg.LocalAppData == "" {
		cfg.LocalAppData = os.Getenv("LOCALAPPDATA")
	}
	if cfg.AppData == "" {
		cfg.AppData = os.Getenv("APPDATA")
	}
	if cfg.LocalAppData == "" {
		return errors.New("installer: LOCALAPPDATA no está definido")
	}
	if cfg.InstallDir == "" {
		cfg.InstallDir = filepath.Join(cfg.LocalAppData, "Programs", "GatoCero")
	}
	if cfg.DataDir == "" {
		cfg.DataDir = filepath.Join(cfg.LocalAppData, "GatoCero")
	}
	if cfg.DesktopDir == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			cfg.DesktopDir = filepath.Join(home, "Desktop")
		}
	}
	return nil
}

// Install ejecuta la instalación o actualización atómica en HKCU verificando SHA-256 de cada binario.
func Install(payload fs.FS, cfg InstallConfig, ops OSOps) (*InstallResult, error) {
	if err := ResolveDefaultPaths(&cfg); err != nil {
		return nil, err
	}
	if !cfg.SkipWebView2Check {
		if err := ops.CheckWebView2(); err != nil {
			return nil, err
		}
	}
	if err := ops.StopRunningProcesses(gatoProcesses); err != nil {
		return nil, fmt.Errorf("installer: detener procesos previos: %w", err)
	}

	manifestRaw, err := fs.ReadFile(payload, "payload/manifest.json")
	if err != nil {
		return nil, fmt.Errorf("installer: paquete incompleto (falta payload/manifest.json): %w", err)
	}
	var pm PayloadManifest
	if err := json.Unmarshal(manifestRaw, &pm); err != nil {
		return nil, fmt.Errorf("installer: manifest inválido: %w", err)
	}

	if err := os.MkdirAll(cfg.InstallDir, 0o750); err != nil {
		return nil, fmt.Errorf("installer: crear directorio %s: %w", cfg.InstallDir, err)
	}
	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return nil, fmt.Errorf("installer: crear directorio de datos %s: %w", cfg.DataDir, err)
	}

	retryWait := cfg.RetryWait
	if retryWait == nil {
		retryWait = time.Sleep
	}

	existingIDs := readExistingManifestIDs(filepath.Join(cfg.InstallDir, NativeHostName+".json"))

	var totalBytes uint64
	for _, binName := range RequiredBinaries {
		expectedHash, ok := pm.Files[binName]
		if !ok || len(expectedHash) != 64 {
			return nil, fmt.Errorf("installer: falta hash SHA-256 válido para %s", binName)
		}
		data, err := readPayloadBinary(payload, binName)
		if err != nil {
			return nil, fmt.Errorf("installer: leer %s embebido: %w", binName, err)
		}
		sum := sha256.Sum256(data)
		actualHash := hex.EncodeToString(sum[:])
		if !strings.EqualFold(actualHash, expectedHash) {
			return nil, fmt.Errorf("installer: verificación SHA-256 falló en %s (esperado %s, obtenido %s)", binName, expectedHash, actualHash)
		}
		if err := writeBinaryWithRetry(filepath.Join(cfg.InstallDir, binName), data, ops, retryWait); err != nil {
			return nil, fmt.Errorf("installer: escribir %s: %w", binName, err)
		}
		totalBytes += uint64(len(data))
	}

	icoBytes, err := BuildMultiSizeICO()
	if err != nil {
		return nil, err
	}
	icoPath := filepath.Join(cfg.InstallDir, "gato-cero.ico")
	if err := writeFileAtomic(icoPath, icoBytes, 0o600); err != nil {
		return nil, fmt.Errorf("installer: escribir icono: %w", err)
	}

	prov, hasProv, err := loadStationProvision(cfg.ProvisionPath)
	if err != nil {
		return nil, err
	}

	discoveredIDs := DiscoverBrowserExtensionIDs(cfg.LocalAppData)
	finalIDs := MergeExtensionIDs(DefaultExtensionIDs, cfg.ExtraExtensionIDs, prov.ExtensionIDs, discoveredIDs, existingIDs)

	origins := make([]string, 0, len(finalIDs))
	for _, id := range finalIDs {
		origins = append(origins, "chrome-extension://"+id+"/")
	}
	nmManifest := nativeMessagingManifest{
		Name:           NativeHostName,
		Description:    "Gato Cero - Puente Chrome Native Messaging",
		Path:           filepath.Join(cfg.InstallDir, "gato-nm-host.exe"),
		Type:           "stdio",
		AllowedOrigins: origins,
	}
	nmBytes, err := json.MarshalIndent(nmManifest, "", "  ")
	if err != nil {
		return nil, err
	}
	nmManifestPath := filepath.Join(cfg.InstallDir, NativeHostName+".json")
	if err := writeFileAtomic(nmManifestPath, append(nmBytes, '\n'), 0o600); err != nil {
		return nil, fmt.Errorf("installer: escribir manifiesto NM: %w", err)
	}
	if err := ops.RegisterNativeMessaging(nmManifestPath); err != nil {
		return nil, fmt.Errorf("installer: registrar Native Messaging: %w", err)
	}

	coreExe := filepath.Join(cfg.InstallDir, "gato-core.exe")
	caraExe := filepath.Join(cfg.InstallDir, "gato-cara.exe")
	uninstallExe := filepath.Join(cfg.InstallDir, "gato-uninstall.exe")

	stationSealed := false
	if hasProv && (prov.StationToken != "" || prov.WorkerURL != "" || prov.NodeID != "") {
		if err := ops.SealStationConfig(coreExe, cfg.DataDir, prov); err != nil {
			return nil, fmt.Errorf("installer: sellar estación DPAPI: %w", err)
		}
		stationSealed = true
		if prov.StationToken != "" && cfg.ProvisionPath != "" {
			_ = scrubProvisionToken(cfg.ProvisionPath, prov)
		}
	}

	if !cfg.SkipAutoStart {
		runCmd := fmt.Sprintf(`"%s" --watch-cara "%s"`, coreExe, caraExe)
		if err := ops.RegisterAutoStart(runCmd); err != nil {
			return nil, fmt.Errorf("installer: registrar inicio automático: %w", err)
		}
	}

	var startMenuLnk string
	if cfg.AppData != "" {
		programsDir := filepath.Join(cfg.AppData, "Microsoft", "Windows", "Start Menu", "Programs")
		if err := os.MkdirAll(programsDir, 0o750); err == nil {
			startMenuLnk = filepath.Join(programsDir, AppDisplayName+".lnk")
			_ = ops.CreateShortcut(startMenuLnk, caraExe, "--open-card", cfg.InstallDir, icoPath, "Abrir panel de Gato Cero")
		}
	}
	if cfg.DesktopShortcut && cfg.DesktopDir != "" {
		deskLnk := filepath.Join(cfg.DesktopDir, AppDisplayName+".lnk")
		_ = ops.CreateShortcut(deskLnk, caraExe, "--open-card", cfg.InstallDir, icoPath, "Abrir panel de Gato Cero")
	}

	ver := pm.Version
	if ver == "" {
		ver = AppVersion
	}
	estKB := uint32(totalBytes / 1024) //nolint:gosec // G115: tamaño de binarios < 100 MB
	if estKB == 0 {
		estKB = 1
	}
	if err := ops.RegisterUninstaller(UninstallEntry{
		DisplayName:          AppDisplayName,
		DisplayVersion:       ver,
		Publisher:            AppPublisher,
		DisplayIcon:          icoPath,
		InstallLocation:      cfg.InstallDir,
		UninstallString:      fmt.Sprintf(`"%s"`, uninstallExe),
		QuietUninstallString: fmt.Sprintf(`"%s" --silent`, uninstallExe),
		EstimatedSizeKB:      estKB,
	}); err != nil {
		return nil, fmt.Errorf("installer: registrar desinstalador: %w", err)
	}

	if !cfg.NoLaunch {
		if err := ops.LaunchCore(coreExe, caraExe); err != nil {
			return nil, fmt.Errorf("installer: iniciar gato-core: %w", err)
		}
	}

	return &InstallResult{
		InstallDir:       cfg.InstallDir,
		ManifestPath:     nmManifestPath,
		ExtensionIDs:     finalIDs,
		StationSealed:    stationSealed,
		StartMenuLnkPath: startMenuLnk,
	}, nil
}

// Uninstall limpia procesos, llaves de registro HKCU, accesos directos y binarios instalados.
func Uninstall(cfg UninstallConfig, ops OSOps) error {
	localAppData := os.Getenv("LOCALAPPDATA")
	if cfg.InstallDir == "" && localAppData != "" {
		cfg.InstallDir = filepath.Join(localAppData, "Programs", "GatoCero")
	}
	if cfg.DataDir == "" && localAppData != "" {
		cfg.DataDir = filepath.Join(localAppData, "GatoCero")
	}
	if cfg.AppData == "" {
		cfg.AppData = os.Getenv("APPDATA")
	}
	if cfg.DesktopDir == "" {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			cfg.DesktopDir = filepath.Join(home, "Desktop")
		}
	}

	_ = ops.StopRunningProcesses(gatoProcesses)
	if err := ops.UnregisterAll(); err != nil {
		return err
	}
	if cfg.AppData != "" {
		_ = ops.RemoveShortcut(filepath.Join(cfg.AppData, "Microsoft", "Windows", "Start Menu", "Programs", AppDisplayName+".lnk"))
	}
	if cfg.DesktopDir != "" {
		_ = ops.RemoveShortcut(filepath.Join(cfg.DesktopDir, AppDisplayName+".lnk"))
	}
	if cfg.InstallDir != "" {
		if err := os.RemoveAll(filepath.Clean(cfg.InstallDir)); err != nil { //nolint:gosec // G703: ruta controlada de instalación HKCU
			return fmt.Errorf("installer: eliminar %s: %w", cfg.InstallDir, err)
		}
	}
	if cfg.PurgeData && cfg.DataDir != "" {
		_ = os.RemoveAll(filepath.Clean(cfg.DataDir)) //nolint:gosec // G703: ruta controlada de datos HKCU
	}
	return nil
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	cleanDst := filepath.Clean(dst)
	tmp := cleanDst + ".tmp"
	if err := os.WriteFile(tmp, data, perm); err != nil {
		return err
	}
	if err := os.Rename(tmp, cleanDst); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return nil
}

func readExistingManifestIDs(manifestPath string) []string {
	raw, err := os.ReadFile(filepath.Clean(manifestPath)) //nolint:gosec // G304: lectura de manifiesto previo en InstallDir
	if err != nil {
		return nil
	}
	var m nativeMessagingManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil
	}
	var ids []string
	for _, orig := range m.AllowedOrigins {
		trimmed := strings.TrimPrefix(orig, "chrome-extension://")
		trimmed = strings.TrimSuffix(trimmed, "/")
		if IsValidExtensionID(trimmed) {
			ids = append(ids, trimmed)
		}
	}
	return ids
}

func loadStationProvision(path string) (StationProvision, bool, error) {
	if strings.TrimSpace(path) == "" {
		return StationProvision{}, false, nil
	}
	clean := filepath.Clean(path)
	raw, err := os.ReadFile(clean) //nolint:gosec // G304: lectura explícita de estacion.json provisto al instalador
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return StationProvision{}, false, nil
		}
		return StationProvision{}, false, fmt.Errorf("installer: leer %s: %w", clean, err)
	}
	var p StationProvision
	if err := json.Unmarshal(raw, &p); err != nil {
		return StationProvision{}, false, fmt.Errorf("installer: JSON inválido en %s: %w", clean, err)
	}
	p.WorkerURL = strings.TrimSpace(p.WorkerURL)
	p.NodeID = strings.TrimSpace(p.NodeID)
	p.StationToken = strings.TrimSpace(p.StationToken)
	return p, true, nil
}

func scrubProvisionToken(path string, prov StationProvision) error {
	prov.StationToken = ""
	out, err := json.MarshalIndent(prov, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(path, append(out, '\n'), 0o600)
}

func readPayloadBinary(payload fs.FS, binName string) ([]byte, error) {
	if gzBytes, err := fs.ReadFile(payload, "payload/"+binName+".gz"); err == nil {
		zr, zErr := gzip.NewReader(bytes.NewReader(gzBytes))
		if zErr != nil {
			return nil, zErr
		}
		defer func() { _ = zr.Close() }()
		const maxPayloadBytes = 128 * 1024 * 1024
		out, rErr := io.ReadAll(io.LimitReader(zr, maxPayloadBytes))
		if rErr != nil {
			return nil, rErr
		}
		return out, nil
	}
	return fs.ReadFile(payload, "payload/"+binName)
}
