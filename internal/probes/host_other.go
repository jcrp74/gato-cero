//go:build !windows

package probes

import (
	"runtime"

	"gato-cero-go/internal/proto"
)

// collectHostOS fuera de Windows solo deja el sistema (para pruebas en Linux o macOS).
func collectHostOS(h *proto.HostInfo) { h.OS = runtime.GOOS }
