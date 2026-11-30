package cara

import "testing"

// Pantalla de la laptop de pruebas del 30/11/2026: 1920x1080 físicos, escala 125 % (120 ppp),
// barra de tareas de 60 px físicos (48 lógicos) abajo.
var (
	workFisico125    = Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1020}
	virtualFisico125 = Rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}
)

func TestToLogicalConvierteFisicosALogicos(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   Rect
		dpi  uint32
		want Rect
	}{
		{"125 %", workFisico125, 120, Rect{0, 0, 1536, 816}},
		{"150 %", Rect{0, 0, 1920, 1032}, 144, Rect{0, 0, 1280, 688}},
		{"100 %", Rect{0, 0, 1920, 1040}, 96, Rect{0, 0, 1920, 1040}},
		{"sin dato", Rect{0, 0, 1920, 1040}, 0, Rect{0, 0, 1920, 1040}},
		{"pantalla a la izquierda", Rect{-1921, -11, 0, 1080}, 120, Rect{-1536, -8, 0, 864}},
	}
	for _, c := range cases {
		if got := ToLogical(c.in, c.dpi); got != c.want {
			t.Errorf("%s: ToLogical(%+v, %d) = %+v, want %+v", c.name, c.in, c.dpi, got, c.want)
		}
	}
}

func TestVentanasDentroDelAreaUtilAl125(t *testing.T) {
	t.Parallel()
	work := ToLogical(workFisico125, 120)
	for _, w := range []struct {
		name         string
		ancho, alto  int
		margen       int
		wantX, wantY int
	}{
		{"esquina", CornerWidth, CornerHeight, 16, 1408, 692},
		{"tarjeta", CardWidth, CardHeight, 24, 1104, 148},
	} {
		x, y := BottomRightIn(work, w.ancho, w.alto, w.margen)
		if x != w.wantX || y != w.wantY {
			t.Errorf("%s: (%d,%d), want (%d,%d)", w.name, x, y, w.wantX, w.wantY)
		}
		if !work.Contains(x, y, w.ancho, w.alto) {
			t.Errorf("%s: (%d,%d) %dx%d queda fuera del área útil %+v", w.name, x, y, w.ancho, w.alto, work)
		}
	}
	// El error del 30/11: usar los físicos como lógicos dejaba la tarjeta en x=1488 (1860 físico).
	if bad, _ := BottomRightIn(workFisico125, CardWidth, CardHeight, 24); work.Contains(bad, 352, CardWidth, CardHeight) {
		t.Fatalf("la posición calculada con píxeles físicos (%d) no debería caber en el área lógica", bad)
	}
}

func TestBottomRightInNoSaleDelAreaSiLaVentanaEsMasGrande(t *testing.T) {
	t.Parallel()
	area := Rect{Left: 100, Top: 50, Right: 400, Bottom: 300}
	if x, y := BottomRightIn(area, 1000, 1000, 24); x != 100 || y != 50 {
		t.Fatalf("(%d,%d), want pegada arriba a la izquierda (100,50)", x, y)
	}
}

func TestRestoreInPosicionGuardada(t *testing.T) {
	t.Parallel()
	work := ToLogical(workFisico125, 120)
	virtual := ToLogical(virtualFisico125, 120)
	// Guardada por una versión con el error (lógicos 1792,896): fuera de la pantalla -> vuelve a la esquina.
	if x, y, kept := RestoreIn(work, virtual, 1792, 896, CornerWidth, CornerHeight, 16); kept || x != 1408 || y != 692 {
		t.Errorf("posición fuera de pantalla: (%d,%d,%v), want (1408,692,false)", x, y, kept)
	}
	// Dentro de la pantalla: se respeta.
	if x, y, kept := RestoreIn(work, virtual, 20, 30, CornerWidth, CornerHeight, 16); !kept || x != 20 || y != 30 {
		t.Errorf("posición válida: (%d,%d,%v), want (20,30,true)", x, y, kept)
	}
	// Segunda pantalla a la izquierda: el escritorio virtual la incluye y se respeta.
	dos := Rect{Left: -1536, Top: 0, Right: 1536, Bottom: 864}
	if x, y, kept := RestoreIn(work, dos, -900, 400, CornerWidth, CornerHeight, 16); !kept || x != -900 || y != 400 {
		t.Errorf("segunda pantalla: (%d,%d,%v), want (-900,400,true)", x, y, kept)
	}
	// Sin dato del escritorio virtual: se valida contra el área útil.
	if _, _, kept := RestoreIn(work, Rect{}, 1500, 700, CornerWidth, CornerHeight, 16); kept {
		t.Errorf("sin escritorio virtual, una ventana que no cabe en el área útil no debe conservarse")
	}
}
