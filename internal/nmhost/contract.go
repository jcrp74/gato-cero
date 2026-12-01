// Package nmhost implementa el protocolo Chrome Native Messaging (framing u32-LE
// sobre stdio con tope de 1 MiB), la extracción de origen C9 (chrome-extension://<id>/)
// y la traducción unificada tanto de sobres NmPayload/NmMessage como de latidos
// gato-heartbeat-v1 multi-conector (PedidosYa, Rappi, inDrive, Alexa, CRM).
package nmhost

import (
	"strings"
	"time"

	"gato-cero-go/internal/proto"
)

// Constantes del puente Chrome Native Messaging.
const (
	// MaxNMMessageBytes es el límite duro de Chrome Native Messaging (1 MiB por mensaje).
	MaxNMMessageBytes = 1024 * 1024
	// DefaultChromeProfile es el perfil por defecto cuando no se especifica GATO_CHROME_PROFILE ni --profile.
	DefaultChromeProfile = "Default"
	// DefaultCommandPollInterval: consulta de órdenes gato-cmd-v1 mientras el puerto siga abierto.
	DefaultCommandPollInterval = time.Second
)

// ForwardFunc envía una solicitud IPC tipada hacia gato-core y devuelve su respuesta.
type ForwardFunc func(req proto.IpcRequestPayload) proto.IpcResponsePayload

// NormalizeAppID unifica alias de conectores (p. ej. "indriver" -> "indrive") en minúsculas.
func NormalizeAppID(raw string) string {
	norm := strings.ToLower(strings.TrimSpace(raw))
	if norm == "indriver" {
		return "indrive"
	}
	return norm
}
