package probes

import (
	"runtime"

	"gato-cero-go/internal/proto"
)

// CollectHost junta los datos de la PC donde vive Gato Cero para el diagnóstico (28/11, pedido de JC: «en algunos casos
// eso va a ser obligatorio para entregar soluciones ágiles y correctas»). Solo datos técnicos: nunca el nombre del equipo,
// del usuario de Windows ni rutas personales. Cada dato que no se pueda leer queda en cero o vacío; nunca falla.
func CollectHost() proto.HostInfo {
	h := proto.HostInfo{
		Arch:          runtime.GOARCH,
		CPUs:          runtime.NumCPU(),
		NetworkOnline: isNetworkOnlineOS(),
		ChromeRunning: isChromeRunningOS(),
	}
	collectHostOS(&h)
	return h
}
