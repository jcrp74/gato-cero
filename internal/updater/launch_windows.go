//go:build windows

package updater

import (
	"os/exec"
	"syscall"
)

const (
	createNewProcessGroup  = 0x00000200
	detachedProcess        = 0x00000008
	createBreakawayFromJob = 0x01000000
)

// ProcessLauncher ejecuta el instalador como proceso separado: sigue vivo cuando el
// instalador cierra a gato-core para reemplazarlo.
type ProcessLauncher struct{}

// Launch inicia path con args y no espera a que termine.
func (ProcessLauncher) Launch(path string, args ...string) error {
	start := func(flags uint32) error {
		cmd := exec.Command(path, args...) //nolint:gosec // G204: instalador verificado (SHA-256 + Ed25519) en carpeta propia
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags, HideWindow: true}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	base := uint32(createNewProcessGroup | detachedProcess)
	if err := start(base | createBreakawayFromJob); err == nil {
		return nil
	}
	return start(base)
}
