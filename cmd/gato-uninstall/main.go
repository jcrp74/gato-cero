//go:build windows

// Package main compila gato-uninstall.exe, desinstalador nativo registrado en Aplicaciones instaladas (HKCU).
package main

import (
	"flag"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"gato-cero-go/internal/installer"
)

const detachedUninstallProcess = 0x00000008

func main() {
	silent := flag.Bool("silent", false, "Desinstalar sin pedir confirmación")
	purgeData := flag.Bool("purge-data", false, "Borrar también las preferencias y cola local en %LOCALAPPDATA%\\GatoCero")
	fromTemp := flag.String("from-temp", "", "Uso interno: ruta original de instalación a eliminar desde copia temporal")
	flag.Parse()

	ops, err := installer.NewOSOps()
	if err != nil {
		os.Exit(1)
	}

	if *fromTemp == "" {
		if !*silent {
			ok := ops.AskConfirmDialog(
				"Desinstalar Gato Cero",
				"¿Deseas desinstalar Gato Cero de este equipo?\n\nSe cerrará el asistente y se quitará del inicio automático.",
			)
			if !ok {
				return
			}
		}
		if exePath, err := os.Executable(); err == nil {
			origDir := filepath.Dir(exePath)
			if relocErr := relaunchFromTemp(exePath, origDir, *silent, *purgeData); relocErr == nil {
				return
			}
		}
	}

	targetInstallDir := *fromTemp
	if err := installer.Uninstall(installer.UninstallConfig{
		InstallDir: targetInstallDir,
		PurgeData:  *purgeData,
	}, ops); err != nil {
		if !*silent {
			ops.ShowErrorDialog("Gato Cero — Error al desinstalar", err.Error())
		}
		os.Exit(1)
	}

	if !*silent {
		ops.ShowInfoDialog("Gato Cero", "Gato Cero se desinstaló correctamente.")
	}
}

func relaunchFromTemp(exePath, origDir string, silent, purgeData bool) error {
	tmpFile, err := os.CreateTemp("", "gato-cero-uninstall-*.exe")
	if err != nil {
		return err
	}
	tmpPath := tmpFile.Name()
	src, err := os.Open(filepath.Clean(exePath)) //nolint:gosec // G304: copia del propio binario desinstalador
	if err != nil {
		_ = tmpFile.Close()
		return err
	}
	_, copyErr := io.Copy(tmpFile, src)
	_ = src.Close()
	closeErr := tmpFile.Close()
	if copyErr != nil || closeErr != nil {
		return copyErr
	}

	args := []string{"--from-temp", origDir}
	if silent {
		args = append(args, "--silent")
	}
	if purgeData {
		args = append(args, "--purge-data")
	}
	cmd := exec.Command(filepath.Clean(tmpPath), args...) //nolint:gosec // G204: relanzamiento en %TEMP% para liberar bloqueo PE
	cmd.Dir = os.TempDir()
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: detachedUninstallProcess,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	_ = cmd.Process.Release()
	return nil
}
