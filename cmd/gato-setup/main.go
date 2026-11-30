//go:build windows

// Package main compila GatoCero-Setup.exe, instalador nativo de un solo clic en espacio de usuario (HKCU).
package main

import (
	"embed"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"gato-cero-go/internal/installer"
)

//go:embed payload/*
var embeddedPayload embed.FS

func main() {
	silent := flag.Bool("silent", false, "Instalar sin mostrar cuadros de diálogo")
	noLaunch := flag.Bool("no-launch", false, "No iniciar Gato Cero al finalizar la instalación")
	skipAutoStart := flag.Bool("skip-autostart", false, "No registrar inicio automático con sesión de Windows")
	desktopShortcut := flag.Bool("desktop-shortcut", false, "Crear también un acceso directo en el Escritorio")
	extIDsCSV := flag.String("ext-ids", "", "IDs adicionales de extensión de Chrome separados por coma")
	provisionPath := flag.String("provision", "", "Ruta opcional a estacion.json para sellar token con DPAPI")
	installDir := flag.String("install-dir", "", "Directorio de instalación (por defecto %LOCALAPPDATA%\\Programs\\GatoCero)")
	dataDir := flag.String("data-dir", "", "Directorio de datos (por defecto %LOCALAPPDATA%\\GatoCero)")
	doUninstall := flag.Bool("uninstall", false, "Desinstalar Gato Cero del usuario actual")
	emitICO := flag.String("emit-ico", "", "Generar gato-cero.ico en la ruta indicada y salir (uso de empaquetado)")
	flag.Parse()

	if *emitICO != "" {
		ico, err := installer.BuildMultiSizeICO()
		if err != nil {
			fmt.Fprintf(os.Stderr, "gato-setup: %v\n", err)
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Clean(*emitICO), ico, 0o600); err != nil {
			fmt.Fprintf(os.Stderr, "gato-setup: %v\n", err)
			os.Exit(1)
		}
		return
	}

	ops, err := installer.NewOSOps()
	if err != nil {
		os.Exit(1)
	}

	if *doUninstall {
		if err := installer.Uninstall(installer.UninstallConfig{
			InstallDir: *installDir,
			DataDir:    *dataDir,
		}, ops); err != nil {
			if !*silent {
				ops.ShowErrorDialog("Gato Cero — Error al desinstalar", err.Error())
			}
			os.Exit(1)
		}
		if !*silent {
			ops.ShowInfoDialog("Gato Cero", "Gato Cero fue desinstalado correctamente de este equipo.")
		}
		return
	}

	provFile := strings.TrimSpace(*provisionPath)
	if provFile == "" {
		if exePath, err := os.Executable(); err == nil {
			candidate := filepath.Join(filepath.Dir(exePath), "estacion.json")
			if _, statErr := os.Stat(candidate); statErr == nil {
				provFile = candidate
			}
		}
	}

	var extraIDs []string
	if strings.TrimSpace(*extIDsCSV) != "" {
		extraIDs = strings.Split(*extIDsCSV, ",")
	}

	res, err := installer.Install(embeddedPayload, installer.InstallConfig{
		InstallDir:        *installDir,
		DataDir:           *dataDir,
		ProvisionPath:     provFile,
		ExtraExtensionIDs: extraIDs,
		SkipAutoStart:     *skipAutoStart,
		DesktopShortcut:   *desktopShortcut,
		NoLaunch:          *noLaunch,
	}, ops)
	if err != nil {
		if !*silent {
			ops.ShowErrorDialog("Gato Cero — No se pudo completar la instalación", err.Error())
		} else {
			fmt.Fprintf(os.Stderr, "gato-setup: %v\n", err)
		}
		os.Exit(1)
	}

	if !*silent {
		msg := fmt.Sprintf(
			"Gato Cero quedó instalado y activo junto al reloj de Windows.\n\n"+
				"• Ubicación: %s\n"+
				"• Conectores Chrome/Edge autorizados: %d\n"+
				"• Acceso directo creado en el Menú Inicio (\"Gato Cero\").",
			res.InstallDir,
			len(res.ExtensionIDs),
		)
		if res.StationSealed {
			msg += "\n• Credencial de estación protegida con Windows DPAPI."
		}
		ops.ShowInfoDialog("Gato Cero instalado", msg)
	}
}
