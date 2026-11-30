//go:build windows

package cara

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	modWinmm      = syscall.NewLazyDLL("winmm.dll")
	procPlaySound = modWinmm.NewProc("PlaySoundW")
)

const (
	sndAsync     uintptr = 0x0001
	sndNoDefault uintptr = 0x0002
	sndMemory    uintptr = 0x0004
)

func playWAVMemoryOS(wav []byte) bool {
	if len(wav) < 44 {
		return false
	}
	flags := sndMemory | sndAsync | sndNoDefault
	r1, _, _ := procPlaySound.Call(
		uintptr(unsafe.Pointer(&wav[0])), //nolint:gosec // G103: buffer WAV estático embebido en el binario
		0,
		flags,
	)
	runtime.KeepAlive(wav)
	return r1 != 0
}

func stopWAVPlaybackOS() {
	_, _, _ = procPlaySound.Call(0, 0, 0)
}
