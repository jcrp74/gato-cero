//go:build windows

package cara

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	modUser32                    = syscall.NewLazyDLL("user32.dll")
	modShcore                    = syscall.NewLazyDLL("shcore.dll")
	procSystemParametersInf      = modUser32.NewProc("SystemParametersInfoW")
	procGetSystemMetrics         = modUser32.NewProc("GetSystemMetrics")
	procMonitorFromPoint         = modUser32.NewProc("MonitorFromPoint")
	procGetThreadDpiAwarenessCtx = modUser32.NewProc("GetThreadDpiAwarenessContext")
	procGetAwarenessFromDpiAwCtx = modUser32.NewProc("GetAwarenessFromDpiAwarenessContext")
	procGetDpiForSystem          = modUser32.NewProc("GetDpiForSystem")
	procGetDpiForMonitor         = modShcore.NewProc("GetDpiForMonitor")
)

const (
	spiGetWorkArea          uintptr = 0x0030
	smXVirtualScreen        uintptr = 76
	smYVirtualScreen        uintptr = 77
	smCXVirtualScreen       uintptr = 78
	smCYVirtualScreen       uintptr = 79
	monitorDefaultToPrimary uintptr = 1
	mdtEffectiveDPI         uintptr = 0
	dpiAwarenessUnaware             = 0
	dpiAwarenessSystemAware         = 1
)

type winRect struct {
	Left   int32
	Top    int32
	Right  int32
	Bottom int32
}

// screenAreas devuelve, en píxeles lógicos (los que usa Wails para X/Y), el área útil de la pantalla
// principal y el escritorio virtual. Windows entrega ambos en el espacio de coordenadas del hilo:
// lógicos si el proceso no es DPI-aware y físicos si lo es (gato-cara lo es). Por eso se convierte con
// el DPI que corresponde a ese contexto. Antes se usaban los físicos tal cual y, con escala 125 %, las
// ventanas quedaban fuera de la pantalla (30/11/2026).
func screenAreas() (work, virtual Rect) {
	var rc winRect
	r1, _, _ := procSystemParametersInf.Call(spiGetWorkArea, 0, uintptr(unsafe.Pointer(&rc)), 0) //nolint:gosec // G103: puntero local a RECT de user32
	runtime.KeepAlive(&rc)
	dpi := coordinateDPI()
	if r1 == 0 || rc.Right <= rc.Left || rc.Bottom <= rc.Top {
		return fallbackWorkArea, fallbackWorkArea
	}
	work = ToLogical(Rect{Left: int(rc.Left), Top: int(rc.Top), Right: int(rc.Right), Bottom: int(rc.Bottom)}, dpi)
	vx, vy := systemMetric(smXVirtualScreen), systemMetric(smYVirtualScreen)
	vw, vh := systemMetric(smCXVirtualScreen), systemMetric(smCYVirtualScreen)
	if vw <= 0 || vh <= 0 {
		return work, work
	}
	virtual = ToLogical(Rect{Left: vx, Top: vy, Right: vx + vw, Bottom: vy + vh}, dpi)
	return work, virtual
}

func systemMetric(index uintptr) int {
	v, _, _ := procGetSystemMetrics.Call(index)
	return int(int32(v)) //nolint:gosec // G115: GetSystemMetrics devuelve un int de 32 bits
}

// coordinateDPI devuelve el DPI en el que Windows expresa las coordenadas para este hilo.
func coordinateDPI() uint32 {
	if procGetThreadDpiAwarenessCtx.Find() != nil || procGetAwarenessFromDpiAwCtx.Find() != nil {
		return systemDPI()
	}
	ctx, _, _ := procGetThreadDpiAwarenessCtx.Call()
	aw, _, _ := procGetAwarenessFromDpiAwCtx.Call(ctx)
	switch int32(aw) { //nolint:gosec // G115: DPI_AWARENESS es un enum de 32 bits
	case dpiAwarenessUnaware:
		return 96
	case dpiAwarenessSystemAware:
		return systemDPI()
	default: // per-monitor (v1/v2): DPI efectivo actual de la pantalla principal
		if d := primaryMonitorDPI(); d != 0 {
			return d
		}
		return systemDPI()
	}
}

func systemDPI() uint32 {
	if procGetDpiForSystem.Find() != nil {
		return 96
	}
	d, _, _ := procGetDpiForSystem.Call()
	if d == 0 {
		return 96
	}
	return uint32(d) //nolint:gosec // G115: DPI cabe en 32 bits
}

func primaryMonitorDPI() uint32 {
	if procMonitorFromPoint.Find() != nil || procGetDpiForMonitor.Find() != nil {
		return 0
	}
	// POINT{0,0} por valor (en amd64 viaja en un solo registro).
	mon, _, _ := procMonitorFromPoint.Call(0, monitorDefaultToPrimary)
	if mon == 0 {
		return 0
	}
	var dx, dy uint32
	hr, _, _ := procGetDpiForMonitor.Call(mon, mdtEffectiveDPI, uintptr(unsafe.Pointer(&dx)), uintptr(unsafe.Pointer(&dy))) //nolint:gosec // G103: punteros locales para shcore
	runtime.KeepAlive(&dx)
	runtime.KeepAlive(&dy)
	if hr != 0 {
		return 0
	}
	return dx
}
