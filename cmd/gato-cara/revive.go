//go:build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"

	"gato-cero-go/internal/cara"
)

// launchCore relanza gato-core con el comando del inicio automático, separado de esta cara (7/12, T-gato-autoreparacion).
func launchCore() error {
	self, err := os.Executable()
	if err != nil {
		return err
	}
	program, args := cara.CoreRunCommand(self)
	if _, err := os.Stat(program); err != nil {
		return fmt.Errorf("no encontré gato-core junto a la cara: %w", err)
	}
	start := func(flags uint32) error {
		cmd := exec.Command(program, args...) //nolint:gosec // G204: gato-core.exe instalado junto a gato-cara.exe
		cmd.Env = cara.CleanCoreEnv(os.Environ())
		cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags, HideWindow: true}
		if err := cmd.Start(); err != nil {
			return err
		}
		return cmd.Process.Release()
	}
	const createNewProcessGroup, detachedProcess, createBreakawayFromJob = 0x00000200, 0x00000008, 0x01000000
	base := uint32(createNewProcessGroup | detachedProcess)
	if err := start(base | createBreakawayFromJob); err == nil {
		return nil
	}
	return start(base)
}
