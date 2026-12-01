package installer

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"
)

type fakeOSOps struct {
	stopped        []string
	nmManifestPath string
	autoStartCmd   string
	uninstaller    UninstallEntry
	shortcuts      []string
	removedLnks    []string
	sealedProv     *StationProvision
	launchedCore   string
	launchedCara   string
	unregistered   bool
}

func (f *fakeOSOps) CheckWebView2() error { return nil }
func (f *fakeOSOps) StopRunningProcesses(names []string) error {
	f.stopped = append(f.stopped, names...)
	return nil
}
func (f *fakeOSOps) RegisterNativeMessaging(manifestPath string) error {
	f.nmManifestPath = manifestPath
	return nil
}
func (f *fakeOSOps) RegisterAutoStart(runCommand string) error {
	f.autoStartCmd = runCommand
	return nil
}
func (f *fakeOSOps) RegisterUninstaller(entry UninstallEntry) error {
	f.uninstaller = entry
	return nil
}
func (f *fakeOSOps) CreateShortcut(shortcutPath, _, _, _, _, _ string) error {
	f.shortcuts = append(f.shortcuts, shortcutPath)
	return os.WriteFile(shortcutPath, []byte("lnk"), 0o600)
}
func (f *fakeOSOps) SealStationConfig(_, _ string, prov StationProvision) error {
	cp := prov
	f.sealedProv = &cp
	return nil
}
func (f *fakeOSOps) LaunchCore(coreExe, caraExe string) error {
	f.launchedCore = coreExe
	f.launchedCara = caraExe
	return nil
}
func (f *fakeOSOps) UnregisterAll() error {
	f.unregistered = true
	return nil
}
func (f *fakeOSOps) RemoveShortcut(shortcutPath string) error {
	f.removedLnks = append(f.removedLnks, shortcutPath)
	_ = os.Remove(shortcutPath)
	return nil
}
func (f *fakeOSOps) ShowInfoDialog(_, _ string)        {}
func (f *fakeOSOps) ShowErrorDialog(_, _ string)       {}
func (f *fakeOSOps) AskConfirmDialog(_, _ string) bool { return true }

func buildTestPayloadFS(t *testing.T, tamper bool) fstest.MapFS {
	t.Helper()
	files := make(fstest.MapFS)
	hashes := make(map[string]string)
	for _, binName := range RequiredBinaries {
		content := []byte("MZ-fake-pe-" + binName)
		sum := sha256.Sum256(content)
		hashes[binName] = hex.EncodeToString(sum[:])
		if tamper && binName == "gato-core.exe" {
			content = []byte("MZ-corrupted")
		}
		files["payload/"+binName] = &fstest.MapFile{Data: content}
	}
	pm := PayloadManifest{Version: "0.7.0-test", Files: hashes}
	raw, err := json.Marshal(pm)
	if err != nil {
		t.Fatal(err)
	}
	files["payload/manifest.json"] = &fstest.MapFile{Data: raw}
	return files
}

func TestBuildMultiSizeICO(t *testing.T) {
	t.Parallel()
	ico, err := BuildMultiSizeICO()
	if err != nil {
		t.Fatalf("BuildMultiSizeICO error: %v", err)
	}
	if len(ico) < 6+3*16 {
		t.Fatalf("ICO demasiado corto: %d bytes", len(ico))
	}
	if typ := binary.LittleEndian.Uint16(ico[2:4]); typ != 1 {
		t.Fatalf("idType esperado 1, obtenido %d", typ)
	}
	if count := binary.LittleEndian.Uint16(ico[4:6]); count != 3 {
		t.Fatalf("idCount esperado 3, obtenido %d", count)
	}
	firstOffset := binary.LittleEndian.Uint32(ico[6+12 : 6+16])
	if !bytes.HasPrefix(ico[firstOffset:], []byte{0x89, 'P', 'N', 'G'}) {
		t.Fatalf("primer frame en offset %d no comienza con firma PNG", firstOffset)
	}
}

func TestDiscoverBrowserExtensionIDs_UnpackedAndPacked(t *testing.T) {
	t.Parallel()
	localAppData := t.TempDir()

	// 1. Extensión descomprimida (como Rappi/PedidosYa durante integración) referenciada desde Preferences.
	unpackedDir := filepath.Join(t.TempDir(), "rappi-ext")
	if err := os.MkdirAll(unpackedDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(unpackedDir, "gato-bridge.js"), []byte("// bridge"), 0o600); err != nil {
		t.Fatal(err)
	}
	rappiID := "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	chromeDefault := filepath.Join(localAppData, "Google", "Chrome", "User Data", "Default")
	if err := os.MkdirAll(chromeDefault, 0o750); err != nil {
		t.Fatal(err)
	}
	prefsJSON, err := json.Marshal(map[string]any{
		"extensions": map[string]any{
			"settings": map[string]any{
				rappiID: map[string]any{"path": unpackedDir},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(chromeDefault, "Preferences"), prefsJSON, 0o600); err != nil {
		t.Fatal(err)
	}

	// 2. Extensión empaquetada en Edge con nativeMessaging + mención de PedidosYa.
	pedidosID := "cccccccccccccccccccccccccccccccc"
	edgeVerDir := filepath.Join(localAppData, "Microsoft", "Edge", "User Data", "Profile 1", "Extensions", pedidosID, "1.0.0")
	if err := os.MkdirAll(edgeVerDir, 0o750); err != nil {
		t.Fatal(err)
	}
	extManifest := `{"name":"Conector PedidosYa","permissions":["alarms","nativeMessaging"]}`
	if err := os.WriteFile(filepath.Join(edgeVerDir, "manifest.json"), []byte(extManifest), 0o600); err != nil {
		t.Fatal(err)
	}

	got := DiscoverBrowserExtensionIDs(localAppData)
	if len(got) != 2 || got[0] != rappiID || got[1] != pedidosID {
		t.Fatalf("IDs descubiertos inesperados: %v", got)
	}
}

func TestInstallAndUninstall_EndToEnd(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	installDir := filepath.Join(root, "Local", "Programs", "GatoCero")
	dataDir := filepath.Join(root, "Local", "GatoCero")
	appData := filepath.Join(root, "Roaming")
	localAppData := filepath.Join(root, "Local")

	// Preexistir un manifiesto con un ID previo para verificar que una actualización nunca lo borra.
	if err := os.MkdirAll(installDir, 0o750); err != nil {
		t.Fatal(err)
	}
	legacyID := "dddddddddddddddddddddddddddddddd"
	prevManifest := `{"name":"pe.visorperu.gato_cero","allowed_origins":["chrome-extension://` + legacyID + `/"]}`
	if err := os.WriteFile(filepath.Join(installDir, NativeHostName+".json"), []byte(prevManifest), 0o600); err != nil {
		t.Fatal(err)
	}

	// Archivo estacion.json con token sensible que debe sellarse y limpiarse en disco.
	provPath := filepath.Join(root, "estacion.json")
	provRaw := `{"worker_url":"https://worker.example.com","node_id":"caja-principal","station_token":"tok-super-secreto","extension_ids":["eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"]}` //nolint:gosec // G101: dato sintético de prueba
	if err := os.WriteFile(provPath, []byte(provRaw), 0o600); err != nil {
		t.Fatal(err)
	}

	ops := &fakeOSOps{}
	res, err := Install(buildTestPayloadFS(t, false), InstallConfig{
		InstallDir:    installDir,
		DataDir:       dataDir,
		LocalAppData:  localAppData,
		AppData:       appData,
		ProvisionPath: provPath,
	}, ops)
	if err != nil {
		t.Fatalf("Install falló: %v", err)
	}
	if !res.StationSealed || ops.sealedProv == nil || ops.sealedProv.StationToken != "tok-super-secreto" {
		t.Fatalf("se esperaba sellado DPAPI con el token de estación")
	}
	// Verificar que el token en claro fue purgado de estacion.json.
	afterProv, err := os.ReadFile(provPath) //nolint:gosec // G304: ruta temporal de test
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(afterProv, []byte("tok-super-secreto")) {
		t.Fatalf("station_token siguió en texto plano en estacion.json: %s", string(afterProv))
	}
	// Verificar IDs combinados: Alexa por defecto + estacion.json + previo conservado.
	if want := len(DefaultExtensionIDs) + 2; len(res.ExtensionIDs) != want { // 28/11: los por defecto son varios (Alexa y ventas de apps del CRM)
		t.Fatalf("se esperaban %d IDs de extensión combinados, obtenidos: %v", want, res.ExtensionIDs)
	}
	if ops.launchedCore == "" || ops.uninstaller.DisplayName != AppDisplayName || res.StartMenuLnkPath == "" {
		t.Fatalf("faltó lanzar core, registrar desinstalador o crear acceso directo en Menú Inicio")
	}

	// Verificar rechazo inmediato si un binario fue alterado (SHA-256 mismatch).
	if _, err := Install(buildTestPayloadFS(t, true), InstallConfig{
		InstallDir:   filepath.Join(root, "Tampered"),
		DataDir:      dataDir,
		LocalAppData: localAppData,
	}, &fakeOSOps{}); err == nil {
		t.Fatalf("Install debía rechazar payload con SHA-256 corrupto")
	}

	// Desinstalar y comprobar limpieza de binarios y accesos directos conservando DataDir.
	if err := os.WriteFile(filepath.Join(dataDir, "prefs.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(UninstallConfig{
		InstallDir: installDir,
		DataDir:    dataDir,
		AppData:    appData,
	}, ops); err != nil {
		t.Fatalf("Uninstall falló: %v", err)
	}
	if _, err := os.Stat(installDir); !os.IsNotExist(err) {
		t.Fatalf("InstallDir debía haberse eliminado")
	}
	if _, err := os.Stat(filepath.Join(dataDir, "prefs.json")); err != nil {
		t.Fatalf("DataDir debía preservarse cuando PurgeData=false")
	}
}

// busyOSOps simula que gato-cara.exe sigue en uso (un directorio con ese nombre impide el rename)
// hasta el segundo cierre de procesos, como cuando taskkill vuelve antes de que Windows suelte el .exe.
type busyOSOps struct {
	fakeOSOps
	busyPath string
	stops    int
}

func (b *busyOSOps) StopRunningProcesses(names []string) error {
	b.stops++
	if b.stops >= 2 {
		_ = os.RemoveAll(b.busyPath)
	}
	return b.fakeOSOps.StopRunningProcesses(names)
}

func TestInstallStopsCoreFirstAndRetriesBusyBinary(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	installDir := filepath.Join(root, "Local", "Programs", "GatoCero")
	busy := filepath.Join(installDir, "gato-cara.exe", "en-uso")
	if err := os.MkdirAll(busy, 0o750); err != nil {
		t.Fatal(err)
	}
	ops := &busyOSOps{busyPath: filepath.Join(installDir, "gato-cara.exe")}
	waits := 0
	_, err := Install(buildTestPayloadFS(t, false), InstallConfig{
		InstallDir:   installDir,
		DataDir:      filepath.Join(root, "Local", "GatoCero"),
		LocalAppData: filepath.Join(root, "Local"),
		AppData:      filepath.Join(root, "Roaming"),
		RetryWait:    func(time.Duration) { waits++ },
	}, ops)
	if err != nil {
		t.Fatalf("Install debía reintentar y terminar: %v", err)
	}
	if len(ops.stopped) == 0 || ops.stopped[0] != "gato-core" {
		t.Fatalf("gato-core debe cerrarse primero (vigila y relanza a gato-cara): %v", ops.stopped)
	}
	if waits == 0 || ops.launchedCore == "" {
		t.Fatalf("esperaba reintento y relanzar gato-core: waits=%d core=%q", waits, ops.launchedCore)
	}
	if info, err := os.Stat(filepath.Join(installDir, "gato-cara.exe")); err != nil || info.IsDir() {
		t.Fatalf("gato-cara.exe no quedó reemplazado: %v", err)
	}
}

func TestInstallGivesUpWhenBinaryStaysBusy(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	installDir := filepath.Join(root, "Local", "Programs", "GatoCero")
	if err := os.MkdirAll(filepath.Join(installDir, "gato-cara.exe", "en-uso"), 0o750); err != nil {
		t.Fatal(err)
	}
	ops := &fakeOSOps{}
	waits := 0
	_, err := Install(buildTestPayloadFS(t, false), InstallConfig{
		InstallDir:   installDir,
		DataDir:      filepath.Join(root, "Local", "GatoCero"),
		LocalAppData: filepath.Join(root, "Local"),
		AppData:      filepath.Join(root, "Roaming"),
		RetryWait:    func(time.Duration) { waits++ },
	}, ops)
	if err == nil || waits != binaryWriteAttempts || ops.launchedCore != "" {
		t.Fatalf("esperaba error tras %d reintentos: err=%v waits=%d", binaryWriteAttempts, err, waits)
	}
}
