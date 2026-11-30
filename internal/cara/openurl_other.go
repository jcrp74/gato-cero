//go:build !windows

package cara

import "errors"

// openURL solo funciona en Windows.
func openURL(string) error { return errors.New("cara: abrir enlaces solo en Windows") }
