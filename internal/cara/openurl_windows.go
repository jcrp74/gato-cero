//go:build windows

package cara

import (
	"errors"
	"syscall"
	"unsafe"
)

var procShellExecuteW = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")

// openURL abre url con el navegador predeterminado de Windows.
func openURL(url string) error {
	verb, err := syscall.UTF16PtrFromString("open")
	if err != nil {
		return err
	}
	target, err := syscall.UTF16PtrFromString(url)
	if err != nil {
		return err
	}
	const swShowNormal = 1
	r, _, _ := procShellExecuteW.Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, swShowNormal) //nolint:gosec // G103: cadenas UTF-16 locales para shell32
	if r <= 32 {
		return errors.New("cara: ShellExecute falló")
	}
	return nil
}
