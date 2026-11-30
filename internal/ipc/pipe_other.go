//go:build !windows

package ipc

// defaultMemoryBus es el bus IPC en memoria de respaldo para plataformas
// distintas de Windows (pruebas deterministas con -race en Colab/CI).
var defaultMemoryBus = NewMemoryBus()

// StartServer registra un servidor IPC en memoria bajo pipeName usando el
// bus de respaldo. Solo disponible en plataformas no-Windows.
func StartServer(pipeName string, handler Handler) (Server, error) {
	return defaultMemoryBus.StartServer(pipeName, handler)
}

// NewClient crea un cliente IPC en memoria conectado al servidor registrado
// bajo pipeName en el bus de respaldo. Solo disponible en plataformas no-Windows.
func NewClient(pipeName string) Client {
	return defaultMemoryBus.NewClient(pipeName)
}

// CurrentUserSDDL devuelve una cadena SDDL de prueba fija para plataformas
// no-Windows. En producción (Windows) se usa la implementación real.
func CurrentUserSDDL() (string, error) {
	return FormatSDDLForSID("S-1-5-21-test"), nil
}
