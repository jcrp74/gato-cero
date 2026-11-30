package cara

// Rect es un rectángulo de pantalla [Left, Right) x [Top, Bottom).
type Rect struct {
	Left, Top, Right, Bottom int
}

// Width devuelve el ancho del rectángulo.
func (r Rect) Width() int { return r.Right - r.Left }

// Height devuelve el alto del rectángulo.
func (r Rect) Height() int { return r.Bottom - r.Top }

// Contains indica si una ventana (x, y, w, h) cabe entera dentro del rectángulo.
func (r Rect) Contains(x, y, w, h int) bool {
	return x >= r.Left && y >= r.Top && x+w <= r.Right && y+h <= r.Bottom
}

// fallbackWorkArea se usa si Windows no responde (píxeles lógicos de una pantalla 1920x1080 al 100%).
var fallbackWorkArea = Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1040}

// ToLogical convierte un rectángulo expresado a `dpi` puntos por pulgada a píxeles lógicos (96 ppp),
// que es como Wails interpreta X/Y de las ventanas. dpi 0 o 96 = sin cambio.
func ToLogical(r Rect, dpi uint32) Rect {
	if dpi == 0 || dpi == 96 {
		return r
	}
	d := int(dpi)
	floor := func(v int) int {
		if v >= 0 {
			return v * 96 / d
		}
		return -((-v*96 + d - 1) / d)
	}
	// Bordes izquierdo/superior hacia adentro (redondeo hacia arriba), derecho/inferior hacia adentro (hacia abajo).
	ceil := func(v int) int { return -floor(-v) }
	return Rect{Left: ceil(r.Left), Top: ceil(r.Top), Right: floor(r.Right), Bottom: floor(r.Bottom)}
}

// BottomRightIn devuelve la posición de una ventana w x h en la esquina inferior derecha del área,
// separada `margin`, y siempre dentro del área (si no cabe, pegada arriba/izquierda).
func BottomRightIn(area Rect, w, h, margin int) (x, y int) {
	x = area.Right - w - margin
	y = area.Bottom - h - margin
	if x < area.Left {
		x = area.Left
	}
	if y < area.Top {
		y = area.Top
	}
	return x, y
}

// RestoreIn decide dónde abrir una ventana con posición guardada: la conserva si cabe entera en el
// escritorio virtual (todas las pantallas); si no (pantalla quitada, cambio de escala, coordenadas de
// una versión anterior), vuelve a la esquina inferior derecha del área útil.
func RestoreIn(work, virtual Rect, x, y, w, h, margin int) (int, int, bool) {
	if virtual.Width() <= 0 || virtual.Height() <= 0 {
		virtual = work
	}
	if virtual.Contains(x, y, w, h) {
		return x, y, true
	}
	nx, ny := BottomRightIn(work, w, h, margin)
	return nx, ny, false
}

// WorkAreaBottomRight calcula la esquina inferior derecha del área útil de la pantalla principal, en
// píxeles lógicos, sin usar la API Screen de Wails (mitigación del bug #6592).
func WorkAreaBottomRight(winW, winH, margin int) (x, y int) {
	work, _ := screenAreas()
	return BottomRightIn(work, winW, winH, margin)
}

// RestoreSavedPosition valida una posición guardada contra las pantallas actuales (ver RestoreIn).
func RestoreSavedPosition(x, y, winW, winH, margin int) (int, int, bool) {
	work, virtual := screenAreas()
	return RestoreIn(work, virtual, x, y, winW, winH, margin)
}
