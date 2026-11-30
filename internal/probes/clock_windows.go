//go:build windows

package probes

import (
	"runtime"
	"syscall"
	"unsafe"
)

// systemTimeWin refleja la estructura SYSTEMTIME de Win32 (8 campos uint16).
type systemTimeWin struct {
	year         uint16
	month        uint16
	dayOfWeek    uint16
	day          uint16
	hour         uint16
	minute       uint16
	second       uint16
	milliseconds uint16
}

var (
	kernel32DLL   = syscall.NewLazyDLL("kernel32.dll")
	getLocalTimeP = kernel32DLL.NewProc("GetLocalTime")
)

// localHourMinuteOS devuelve la hora y minuto local (formato 24 h)
// consultando GetLocalTime de kernel32.dll.
func localHourMinuteOS() (uint8, uint8) {
	var st systemTimeWin
	_, _, _ = getLocalTimeP.Call(uintptr(unsafe.Pointer(&st))) //nolint:gosec // FFI Win32 con buffers acotados
	runtime.KeepAlive(&st)
	return uint8(st.hour % 24), uint8(st.minute % 60)
}
