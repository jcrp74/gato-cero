//go:build !windows

package cara

// screenAreas devuelve áreas por defecto fuera de Windows (#6592): sin API de pantalla.
func screenAreas() (work, virtual Rect) {
	return fallbackWorkArea, fallbackWorkArea
}
