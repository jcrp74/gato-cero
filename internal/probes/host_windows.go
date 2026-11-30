//go:build windows

package probes

import (
	"fmt"
	"os"
	"runtime"
	"syscall"
	"unsafe"

	"gato-cero-go/internal/proto"
)

// rtlOSVersionInfoW refleja RTL_OSVERSIONINFOW (RtlGetVersion no miente como GetVersionEx con el manifiesto).
type rtlOSVersionInfoW struct {
	size, major, minor, build, platformID uint32
	csd                                   [128]uint16
}

// memoryStatusEx refleja MEMORYSTATUSEX.
type memoryStatusEx struct {
	length, memoryLoad                                 uint32
	totalPhys, availPhys, totalPageFile, availPageFile uint64
	totalVirtual, availVirtual, availExtendedVirtual   uint64
}

const (
	hkeyCurrentUser  = 0x80000001
	hkeyLocalMachine = 0x80000002
	rrfRtRegSz       = 0x00000002
	mb               = 1024 * 1024
)

func collectHostOS(h *proto.HostInfo) {
	ntdll := syscall.NewLazyDLL("ntdll.dll")
	kernel32 := syscall.NewLazyDLL("kernel32.dll")

	var v rtlOSVersionInfoW
	v.size = uint32(unsafe.Sizeof(v))
	if r, _, _ := ntdll.NewProc("RtlGetVersion").Call(uintptr(unsafe.Pointer(&v))); r == 0 { //nolint:gosec // FFI Win32
		h.OS = fmt.Sprintf("windows %d.%d.%d", v.major, v.minor, v.build)
	} else {
		h.OS = "windows"
	}
	runtime.KeepAlive(&v)

	var m memoryStatusEx
	m.length = uint32(unsafe.Sizeof(m))
	if r, _, _ := kernel32.NewProc("GlobalMemoryStatusEx").Call(uintptr(unsafe.Pointer(&m))); r != 0 { //nolint:gosec // FFI Win32
		h.MemTotalMB, h.MemFreeMB, h.MemLoadPct = m.totalPhys/mb, m.availPhys/mb, m.memoryLoad
	}
	runtime.KeepAlive(&m)

	drive := os.Getenv("SystemDrive")
	if drive == "" {
		drive = "C:"
	}
	if p, err := syscall.UTF16PtrFromString(drive + `\`); err == nil {
		var freeAvail, total, totalFree uint64
		r, _, _ := kernel32.NewProc("GetDiskFreeSpaceExW").Call(uintptr(unsafe.Pointer(p)), //nolint:gosec // FFI Win32
			uintptr(unsafe.Pointer(&freeAvail)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&totalFree))) //nolint:gosec // G103: FFI Win32, punteros a variables locales
		if r != 0 {
			h.DiskFreeMB, h.DiskTotalMB = freeAvail/mb, total/mb
		}
		runtime.KeepAlive(p)
	}

	if r, _, _ := kernel32.NewProc("GetTickCount64").Call(); r != 0 {
		h.OSUptimeSec = uint64(r) / 1000
	}

	// Versión de Chrome: la que deja el propio Chrome en el registro del usuario (BLBeacon) o la de la instalación.
	h.ChromeVersion = regString(hkeyCurrentUser, `Software\Google\Chrome\BLBeacon`, "version")
	if h.ChromeVersion == "" {
		h.ChromeVersion = regString(hkeyLocalMachine, `SOFTWARE\Google\Chrome\BLBeacon`, "version")
	}

	// Impresora predeterminada (la de la tiquetera suele serlo): solo el nombre del modelo o del driver.
	var n uint32 = 256
	buf := make([]uint16, n)
	if r, _, _ := syscall.NewLazyDLL("winspool.drv").NewProc("GetDefaultPrinterW").Call(uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n))); r != 0 { //nolint:gosec // FFI Win32
		h.DefaultPrinter = proto.SanitizeText(syscall.UTF16ToString(buf))
	}
	runtime.KeepAlive(buf)
}

// regString lee un valor REG_SZ con RegGetValueW; vacío si no existe.
func regString(root uintptr, subkey, value string) string {
	sk, err1 := syscall.UTF16PtrFromString(subkey)
	vn, err2 := syscall.UTF16PtrFromString(value)
	if err1 != nil || err2 != nil {
		return ""
	}
	var size uint32 = 512
	buf := make([]uint16, size/2)
	proc := syscall.NewLazyDLL("advapi32.dll").NewProc("RegGetValueW")
	r, _, _ := proc.Call(root, uintptr(unsafe.Pointer(sk)), uintptr(unsafe.Pointer(vn)), rrfRtRegSz, 0, //nolint:gosec // FFI Win32
		uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size))) //nolint:gosec // G103: FFI Win32, punteros a variables locales
	runtime.KeepAlive(sk)
	runtime.KeepAlive(vn)
	if r != 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}
