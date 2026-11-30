//go:build !windows

package probes

import "os/exec"

// isNetworkOnlineOS devuelve true en plataformas no-Windows para pruebas.
func isNetworkOnlineOS() bool { return true }

// isChromeRunningOS devuelve false en plataformas no-Windows para pruebas.
func isChromeRunningOS() bool { return false }

// configureHiddenProcess es un no-op en plataformas no-Windows.
func configureHiddenProcess(_ *exec.Cmd) {}
