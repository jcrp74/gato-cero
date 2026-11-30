//go:build windows

package cara

import "syscall"

var (
	user32DLL      = syscall.NewLazyDLL("user32.dll")
	procKeybdEvent = user32DLL.NewProc("keybd_event")
)

const (
	vkLWin        = 0x5B
	vkH           = 0x48
	keyeventKeyUp = 0x0002
)

// TriggerNativeDictation abre el dictado nativo de Windows 11 (Win + H)
// sobre el campo de texto enfocado actualmente en WebView2.
func TriggerNativeDictation() bool {
	if err := procKeybdEvent.Find(); err != nil {
		return false
	}
	_, _, _ = procKeybdEvent.Call(vkLWin, 0, 0, 0)
	_, _, _ = procKeybdEvent.Call(vkH, 0, 0, 0)
	_, _, _ = procKeybdEvent.Call(vkH, 0, keyeventKeyUp, 0)
	_, _, _ = procKeybdEvent.Call(vkLWin, 0, keyeventKeyUp, 0)
	return true
}
