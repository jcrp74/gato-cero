//go:build windows

package installer

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

const (
	hkeyCurrentUser  = syscall.Handle(0x80000001)
	hkeyLocalMachine = syscall.Handle(0x80000002)

	keyWrite      = 0x20006
	keyRead       = 0x20019
	keyWow6432Key = 0x0200

	regSz    = 1
	regDword = 4

	mbOK              = 0x00000000
	mbYesNo           = 0x00000004
	mbIconError       = 0x00000010
	mbIconQuestion    = 0x00000020
	mbIconInformation = 0x00000040
	mbSetForeground   = 0x00010000
	idYes             = 6

	webView2ClientGUID = `{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	chromeNMRegKey     = `Software\Google\Chrome\NativeMessagingHosts\` + NativeHostName
	edgeNMRegKey       = `Software\Microsoft\Edge\NativeMessagingHosts\` + NativeHostName
	windowsRunRegKey   = `Software\Microsoft\Windows\CurrentVersion\Run`
	uninstallRegKey    = `Software\Microsoft\Windows\CurrentVersion\Uninstall\GatoCero`
)

var (
	advapi32            = syscall.NewLazyDLL("advapi32.dll")
	procRegCreateKeyExW = advapi32.NewProc("RegCreateKeyExW")
	procRegOpenKeyExW   = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW  = advapi32.NewProc("RegSetValueExW")
	procRegQueryValueW  = advapi32.NewProc("RegQueryValueExW")
	procRegDeleteValueW = advapi32.NewProc("RegDeleteValueW")
	procRegDeleteTreeW  = advapi32.NewProc("RegDeleteTreeW")
	procRegCloseKey     = advapi32.NewProc("RegCloseKey")

	user32          = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW = user32.NewProc("MessageBoxW")

	shell32           = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

type winOSOps struct{}

// NewOSOps devuelve la implementación nativa Win32 de OSOps para Windows 11.
func NewOSOps() (OSOps, error) {
	return &winOSOps{}, nil
}

func (w *winOSOps) CheckWebView2() error {
	subKey := `SOFTWARE\Microsoft\EdgeUpdate\Clients\` + webView2ClientGUID
	if regValueExists(hkeyLocalMachine, subKey, "pv", keyRead|keyWow6432Key) ||
		regValueExists(hkeyLocalMachine, subKey, "pv", keyRead) ||
		regValueExists(hkeyCurrentUser, `Software\Microsoft\EdgeUpdate\Clients\`+webView2ClientGUID, "pv", keyRead) {
		return nil
	}
	for _, envName := range []string{"ProgramFiles(x86)", "ProgramFiles"} {
		base := os.Getenv(envName)
		if base == "" {
			continue
		}
		wvDir := filepath.Join(base, "Microsoft", "EdgeWebView", "Application")
		if info, err := os.Stat(wvDir); err == nil && info.IsDir() { //nolint:gosec // G703: ruta estándar de sistema WebView2
			return nil
		}
	}
	return errors.New("el runtime Microsoft Edge WebView2 no está instalado en este equipo Windows")
}

func (w *winOSOps) StopRunningProcesses(names []string) error {
	for _, name := range names {
		exeName := name
		if !strings.HasSuffix(strings.ToLower(exeName), ".exe") {
			exeName += ".exe"
		}
		cmd := exec.Command("taskkill.exe", "/F", "/IM", exeName) //nolint:gosec // G204: lista fija de procesos de Gato Cero
		cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
		_ = cmd.Run()
	}
	return nil
}

func (w *winOSOps) RegisterNativeMessaging(manifestPath string) error {
	for _, keyPath := range []string{chromeNMRegKey, edgeNMRegKey} {
		if err := regSetString(hkeyCurrentUser, keyPath, "", manifestPath); err != nil {
			return err
		}
	}
	return nil
}

func (w *winOSOps) RegisterAutoStart(runCommand string) error {
	return regSetString(hkeyCurrentUser, windowsRunRegKey, "GatoCero", runCommand)
}

func (w *winOSOps) RegisterUninstaller(entry UninstallEntry) error {
	pairs := [][2]string{
		{"DisplayName", entry.DisplayName},
		{"DisplayVersion", entry.DisplayVersion},
		{"Publisher", entry.Publisher},
		{"DisplayIcon", entry.DisplayIcon},
		{"InstallLocation", entry.InstallLocation},
		{"UninstallString", entry.UninstallString},
		{"QuietUninstallString", entry.QuietUninstallString},
	}
	for _, kv := range pairs {
		if err := regSetString(hkeyCurrentUser, uninstallRegKey, kv[0], kv[1]); err != nil {
			return err
		}
	}
	for _, kv := range []struct {
		name string
		val  uint32
	}{
		{"NoModify", 1},
		{"NoRepair", 1},
		{"EstimatedSize", entry.EstimatedSizeKB},
	} {
		if err := regSetDWORD(hkeyCurrentUser, uninstallRegKey, kv.name, kv.val); err != nil {
			return err
		}
	}
	return nil
}

func (w *winOSOps) CreateShortcut(shortcutPath, targetExe, args, workDir, iconPath, description string) error {
	script := `$ws = New-Object -ComObject WScript.Shell; ` +
		`$s = $ws.CreateShortcut($env:GATO_LNK_PATH); ` +
		`$s.TargetPath = $env:GATO_LNK_TARGET; ` +
		`$s.Arguments = $env:GATO_LNK_ARGS; ` +
		`$s.WorkingDirectory = $env:GATO_LNK_WORKDIR; ` +
		`$s.IconLocation = $env:GATO_LNK_ICON; ` +
		`$s.Description = $env:GATO_LNK_DESC; ` +
		`$s.Save()`
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", script)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Env = append(os.Environ(),
		"GATO_LNK_PATH="+shortcutPath,
		"GATO_LNK_TARGET="+targetExe,
		"GATO_LNK_ARGS="+args,
		"GATO_LNK_WORKDIR="+workDir,
		"GATO_LNK_ICON="+iconPath,
		"GATO_LNK_DESC="+description,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("crear acceso directo: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (w *winOSOps) SealStationConfig(coreExe, dataDir string, prov StationProvision) error {
	args := []string{"--data-dir", dataDir}
	if prov.WorkerURL != "" {
		args = append(args, "--worker-url", prov.WorkerURL)
	}
	if prov.NodeID != "" {
		args = append(args, "--node-id", prov.NodeID)
	}
	if prov.StationToken != "" {
		args = append(args, "--seal-token", prov.StationToken)
	} else {
		args = append(args, "--save-station")
	}
	cmd := exec.Command(filepath.Clean(coreExe), args...) //nolint:gosec // G204: binario gato-core.exe recién verificado por SHA-256
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("sellar estación: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

//nolint:gosec // G103/G204: binarios verificados en InstallDir lanzados vía ShellExecuteW
func (w *winOSOps) LaunchCore(coreExe, caraExe string) error {
	cleanCore := filepath.Clean(coreExe)
	cleanCara := filepath.Clean(caraExe)
	verbPtr, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	filePtr, err := syscall.UTF16PtrFromString(cleanCore)
	if err != nil {
		return err
	}
	params := fmt.Sprintf(`--watch-cara "%s"`, cleanCara)
	paramPtr, err := syscall.UTF16PtrFromString(params)
	if err != nil {
		return err
	}
	dirPtr, err := syscall.UTF16PtrFromString(filepath.Dir(cleanCore))
	if err != nil {
		return err
	}
	ret, _, _ := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(verbPtr)),
		uintptr(unsafe.Pointer(filePtr)),
		uintptr(unsafe.Pointer(paramPtr)),
		uintptr(unsafe.Pointer(dirPtr)),
		0, // SW_HIDE
	)
	if ret > 32 {
		return nil
	}
	cmd := exec.Command(cleanCore, "--watch-cara", cleanCara)
	cmd.Dir = filepath.Dir(cleanCore)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}

func (w *winOSOps) UnregisterAll() error {
	_ = regDeleteTree(hkeyCurrentUser, chromeNMRegKey)
	_ = regDeleteTree(hkeyCurrentUser, edgeNMRegKey)
	_ = regDeleteTree(hkeyCurrentUser, uninstallRegKey)
	_ = regDeleteValue(hkeyCurrentUser, windowsRunRegKey, "GatoCero")
	return nil
}

func (w *winOSOps) RemoveShortcut(shortcutPath string) error {
	err := os.Remove(filepath.Clean(shortcutPath))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (w *winOSOps) ShowInfoDialog(title, message string) {
	messageBox(title, message, mbOK|mbIconInformation|mbSetForeground)
}

func (w *winOSOps) ShowErrorDialog(title, message string) {
	messageBox(title, message, mbOK|mbIconError|mbSetForeground)
}

func (w *winOSOps) AskConfirmDialog(title, message string) bool {
	return messageBox(title, message, mbYesNo|mbIconQuestion|mbSetForeground) == idYes
}

//nolint:gosec // G103: punteros UTF-16 requeridos por MessageBoxW
func messageBox(title, message string, flags uintptr) uintptr {
	tPtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0
	}
	mPtr, err := syscall.UTF16PtrFromString(message)
	if err != nil {
		return 0
	}
	ret, _, _ := procMessageBoxW.Call(0, uintptr(unsafe.Pointer(mPtr)), uintptr(unsafe.Pointer(tPtr)), flags)
	return ret
}

//nolint:gosec // G103: punteros nativos requeridos por RegCreateKeyExW
func regCreateKey(root syscall.Handle, subKey string) (syscall.Handle, error) {
	subPtr, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return 0, err
	}
	var hKey syscall.Handle
	var disp uint32
	r0, _, _ := procRegCreateKeyExW.Call(
		uintptr(root),
		uintptr(unsafe.Pointer(subPtr)),
		0,
		0,
		0,
		keyWrite,
		0,
		uintptr(unsafe.Pointer(&hKey)),
		uintptr(unsafe.Pointer(&disp)),
	)
	if r0 != 0 {
		return 0, syscall.Errno(r0)
	}
	return hKey, nil
}

//nolint:gosec // G103/G115: punteros UTF-16 acotados requeridos por RegSetValueExW
func regSetString(root syscall.Handle, subKey, valueName, value string) error {
	hKey, err := regCreateKey(root, subKey)
	if err != nil {
		return err
	}
	defer func() { _, _, _ = procRegCloseKey.Call(uintptr(hKey)) }()

	var namePtr *uint16
	if valueName != "" {
		namePtr, err = syscall.UTF16PtrFromString(valueName)
		if err != nil {
			return err
		}
	}
	utf16Val, err := syscall.UTF16FromString(value)
	if err != nil {
		return err
	}
	byteLen := uint32(len(utf16Val) * 2)
	r0, _, _ := procRegSetValueExW.Call(
		uintptr(hKey),
		uintptr(unsafe.Pointer(namePtr)),
		0,
		regSz,
		uintptr(unsafe.Pointer(&utf16Val[0])),
		uintptr(byteLen),
	)
	if r0 != 0 {
		return syscall.Errno(r0)
	}
	return nil
}

//nolint:gosec // G103: punteros nativos requeridos por RegSetValueExW
func regSetDWORD(root syscall.Handle, subKey, valueName string, val uint32) error {
	hKey, err := regCreateKey(root, subKey)
	if err != nil {
		return err
	}
	defer func() { _, _, _ = procRegCloseKey.Call(uintptr(hKey)) }()

	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return err
	}
	r0, _, _ := procRegSetValueExW.Call(
		uintptr(hKey),
		uintptr(unsafe.Pointer(namePtr)),
		0,
		regDword,
		uintptr(unsafe.Pointer(&val)),
		4,
	)
	if r0 != 0 {
		return syscall.Errno(r0)
	}
	return nil
}

//nolint:gosec // G103: punteros nativos requeridos por RegOpenKeyExW / RegQueryValueExW
func regValueExists(root syscall.Handle, subKey, valueName string, access uintptr) bool {
	subPtr, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return false
	}
	var hKey syscall.Handle
	r0, _, _ := procRegOpenKeyExW.Call(uintptr(root), uintptr(unsafe.Pointer(subPtr)), 0, access, uintptr(unsafe.Pointer(&hKey)))
	if r0 != 0 {
		return false
	}
	defer func() { _, _, _ = procRegCloseKey.Call(uintptr(hKey)) }()

	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return false
	}
	var dataLen uint32
	r1, _, _ := procRegQueryValueW.Call(uintptr(hKey), uintptr(unsafe.Pointer(namePtr)), 0, 0, 0, uintptr(unsafe.Pointer(&dataLen)))
	return r1 == 0 && dataLen > 2
}

//nolint:gosec // G103: puntero UTF-16 requerido por RegDeleteTreeW
func regDeleteTree(root syscall.Handle, subKey string) error {
	subPtr, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return err
	}
	r0, _, _ := procRegDeleteTreeW.Call(uintptr(root), uintptr(unsafe.Pointer(subPtr)))
	if r0 != 0 && r0 != 2 {
		return syscall.Errno(r0)
	}
	return nil
}

//nolint:gosec // G103: punteros UTF-16 requeridos por RegOpenKeyExW / RegDeleteValueW
func regDeleteValue(root syscall.Handle, subKey, valueName string) error {
	subPtr, err := syscall.UTF16PtrFromString(subKey)
	if err != nil {
		return err
	}
	var hKey syscall.Handle
	r0, _, _ := procRegOpenKeyExW.Call(uintptr(root), uintptr(unsafe.Pointer(subPtr)), 0, keyWrite, uintptr(unsafe.Pointer(&hKey)))
	if r0 != 0 {
		return nil
	}
	defer func() { _, _, _ = procRegCloseKey.Call(uintptr(hKey)) }()

	namePtr, err := syscall.UTF16PtrFromString(valueName)
	if err != nil {
		return err
	}
	r1, _, _ := procRegDeleteValueW.Call(uintptr(hKey), uintptr(unsafe.Pointer(namePtr)))
	if r1 != 0 && r1 != 2 {
		return syscall.Errno(r1)
	}
	return nil
}
