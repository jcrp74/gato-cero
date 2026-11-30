//go:build !windows

package updater

import "errors"

// ProcessLauncher solo funciona en Windows; en otros SO devuelve error (pruebas usan un doble).
type ProcessLauncher struct{}

// Launch no está disponible fuera de Windows.
func (ProcessLauncher) Launch(string, ...string) error {
	return errors.New("updater: lanzar instalador solo en Windows")
}
