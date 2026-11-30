//go:build windows

package probes

import (
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

const (
	th32csSnapProcess = 0x2
	createNoWindow    = 0x08000000
)

// isNetworkOnlineOS consulta wininet.dll para determinar si hay conexión a internet.
func isNetworkOnlineOS() bool {
	wininet := syscall.NewLazyDLL("wininet.dll")
	proc := wininet.NewProc("InternetGetConnectedState")
	var flags uint32
	r1, _, _ := proc.Call(uintptr(unsafe.Pointer(&flags)), 0) //nolint:gosec // FFI Win32 con buffers acotados
	runtime.KeepAlive(&flags)
	return r1 != 0
}

// isChromeRunningOS enumera procesos del sistema buscando chrome.exe sin lanzar subprocesos.
func isChromeRunningOS() bool {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	createSnap := kernel32.NewProc("CreateToolhelp32Snapshot")
	procFirst := kernel32.NewProc("Process32FirstW")
	procNext := kernel32.NewProc("Process32NextW")
	closeHandle := kernel32.NewProc("CloseHandle")

	hSnap, _, _ := createSnap.Call(uintptr(th32csSnapProcess), 0) //nolint:gosec // FFI Win32 con buffers acotados
	if hSnap == 0 || syscall.Handle(hSnap) == syscall.InvalidHandle {
		return false
	}
	defer func() { _, _, _ = closeHandle.Call(hSnap) }() //nolint:gosec // FFI Win32 con buffers acotados

	var entry processEntry32W
	entry.dwSize = uint32(unsafe.Sizeof(entry)) //nolint:gosec // G115: rango verificado

	r, _, _ := procFirst.Call(hSnap, uintptr(unsafe.Pointer(&entry))) //nolint:gosec // FFI Win32 con buffers acotados
	runtime.KeepAlive(&entry)
	if r == 0 {
		return false
	}

	for {
		if strings.EqualFold(syscall.UTF16ToString(entry.szExeFile[:]), "chrome.exe") {
			return true
		}
		r, _, _ = procNext.Call(hSnap, uintptr(unsafe.Pointer(&entry))) //nolint:gosec // FFI Win32 con buffers acotados
		runtime.KeepAlive(&entry)
		if r == 0 {
			break
		}
	}
	return false
}

// configureHiddenProcess asigna CREATE_NO_WINDOW para evitar ventana de consola.
func configureHiddenProcess(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: createNoWindow,
	}
}

// processEntry32W representa la estructura PROCESSENTRY32W de Windows.
type processEntry32W struct {
	dwSize              uint32
	cntUsage            uint32
	th32ProcessID       uint32
	th32DefaultHeapID   uintptr
	th32ModuleID        uint32
	cntThreads          uint32
	th32ParentProcessID uint32
	pcPriClassBase      int32
	dwFlags             uint32
	szExeFile           [260]uint16
}
