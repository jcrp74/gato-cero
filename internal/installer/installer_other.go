//go:build !windows

package installer

import "errors"

// NewOSOps devuelve error fuera de Windows; en pruebas multiplataforma se inyecta un doble OSOps.
func NewOSOps() (OSOps, error) {
	return nil, errors.New("installer: NewOSOps solo está disponible en Windows 11")
}
