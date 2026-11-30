// Package ipc implementa el canal IPC local seguro (C9) entre gato-core,
// gato-cara, gato-nm-host, gato-sim y gatoctl sobre Windows Named Pipes
// (\\.\pipe\gato-cero-core) con DACL protegido por SID de usuario y framing JSONL,
// más un transporte en memoria multiplataforma para pruebas deterministas con -race.
package ipc

import (
	"context"

	"gato-cero-go/internal/proto"
)

// Límites y constantes de seguridad C2/C9 (puerto 1:1 de pipe.rs).
const (
	// MaxIPCLineBytes es el tamaño máximo permitido por línea JSON de IPC (256 KiB).
	MaxIPCLineBytes = 256 * 1024
	// LocalSystemSID es el SID de SYSTEM en Windows.
	LocalSystemSID = "S-1-5-18"
)

// Handler procesa una solicitud IPC entrante y devuelve la respuesta tipada.
type Handler func(req proto.IpcRequestPayload) proto.IpcResponsePayload

// Server representa un servidor IPC activo escuchando peticiones locales.
type Server interface {
	PipeName() string
	Close() error
}

// Client envía peticiones IPC tipadas hacia gato-core.
type Client interface {
	Send(ctx context.Context, req proto.IpcRequestPayload) (proto.IpcResponsePayload, error)
}

// FormatSDDLForSID construye la cadena SDDL de DACL protegido C9 para el SID dueño del proceso.
func FormatSDDLForSID(sid string) string {
	if sid == LocalSystemSID || sid == "" {
		return "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;IU)"
	}
	return "D:P(A;;GA;;;SY)(A;;GA;;;BA)(A;;GA;;;IU)(A;;GA;;;" + sid + ")"
}
