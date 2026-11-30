//go:build windows

package store

import (
	"fmt"
	"runtime"
	"syscall"
	"unsafe"
)

// cryptProtectUIForbidden impide que DPAPI muestre un diálogo al usuario.
const cryptProtectUIForbidden = 0x01

// dataBlob refleja la estructura Win32 DATA_BLOB.
// pbData se declara como *byte (nunca uintptr) para cumplir go vet (unsafeptr).
type dataBlob struct {
	cbData uint32
	pbData *byte
}

// dpapiProtector implementa Protector usando Windows DPAPI (crypt32.dll).
type dpapiProtector struct {
	procProtect   *syscall.LazyProc
	procUnprotect *syscall.LazyProc
	procLocalFree *syscall.LazyProc
}

// newDefaultProtector devuelve un Protector respaldado por Windows DPAPI.
func newDefaultProtector() Protector {
	dllCrypt32 := syscall.NewLazyDLL("crypt32.dll")
	dllKernel32 := syscall.NewLazyDLL("kernel32.dll")
	return &dpapiProtector{
		procProtect:   dllCrypt32.NewProc("CryptProtectData"),
		procUnprotect: dllCrypt32.NewProc("CryptUnprotectData"),
		procLocalFree: dllKernel32.NewProc("LocalFree"),
	}
}

// Protect cifra los bytes plain usando DPAPI atado a la cuenta de usuario actual.
func (p *dpapiProtector) Protect(plain []byte) ([]byte, error) {
	if len(plain) == 0 {
		return []byte{}, nil
	}
	if len(plain) > 0xFFFFFFFF {
		return nil, fmt.Errorf("store: plain exceeds uint32 range")
	}

	in := dataBlob{
		cbData: uint32(len(plain)), //nolint:gosec // G115: rango verificado
		pbData: &plain[0],
	}

	// Descripción UTF-16: "GatoCeroToken\0"
	descr, err := syscall.UTF16FromString("GatoCeroToken")
	if err != nil {
		return nil, err
	}

	var out dataBlob

	r1, _, err := p.procProtect.Call( //nolint:gosec // FFI Win32 con buffers acotados
		uintptr(unsafe.Pointer(&in)),       //nolint:gosec // G103: FFI Win32 con buffers acotados
		uintptr(unsafe.Pointer(&descr[0])), //nolint:gosec // G103: FFI Win32 con buffers acotados
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)), //nolint:gosec // G103: FFI Win32 con buffers acotados
	)
	runtime.KeepAlive(&in)
	runtime.KeepAlive(&descr)
	if r1 == 0 {
		return nil, err
	}

	if out.pbData == nil || out.cbData == 0 {
		return []byte{}, nil
	}

	result := make([]byte, out.cbData)
	copy(result, unsafe.Slice(out.pbData, int(out.cbData))) //nolint:gosec // FFI Win32 con buffers acotados

	_, _, _ = p.procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData))) //nolint:gosec // FFI Win32 con buffers acotados

	return result, nil
}

// Unprotect descifra un blob DPAPI creado para la cuenta de usuario actual.
func (p *dpapiProtector) Unprotect(cipher []byte) ([]byte, error) {
	if len(cipher) == 0 {
		return []byte{}, nil
	}
	if len(cipher) > 0xFFFFFFFF {
		return nil, fmt.Errorf("store: cipher exceeds uint32 range")
	}

	in := dataBlob{
		cbData: uint32(len(cipher)), //nolint:gosec // G115: rango verificado
		pbData: &cipher[0],
	}

	var out dataBlob

	r1, _, err := p.procUnprotect.Call( //nolint:gosec // FFI Win32 con buffers acotados
		uintptr(unsafe.Pointer(&in)), //nolint:gosec // G103: FFI Win32 con buffers acotados
		0,
		0,
		0,
		0,
		cryptProtectUIForbidden,
		uintptr(unsafe.Pointer(&out)), //nolint:gosec // G103: FFI Win32 con buffers acotados
	)
	runtime.KeepAlive(&in)
	if r1 == 0 {
		return nil, err
	}

	if out.pbData == nil || out.cbData == 0 {
		return []byte{}, nil
	}

	result := make([]byte, out.cbData)
	copy(result, unsafe.Slice(out.pbData, int(out.cbData))) //nolint:gosec // FFI Win32 con buffers acotados

	_, _, _ = p.procLocalFree.Call(uintptr(unsafe.Pointer(out.pbData))) //nolint:gosec // FFI Win32 con buffers acotados

	return result, nil
}
