//go:build !windows

package cara

func playWAVMemoryOS(wav []byte) bool {
	return len(wav) >= 44
}

func stopWAVPlaybackOS() {}
