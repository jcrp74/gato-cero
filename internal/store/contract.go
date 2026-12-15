// Package store implementa la persistencia local acotada en disco de gato-core:
// DiskRingBuffer (C2 <= 10 MiB, C4 sanitizado en origen, C8 FIFO durable),
// TokenStore cifrado con Windows DPAPI (con fallback en otros SO para tests)
// y carga/guardado atómico de UserPreferences (prefs.json).
package store

import "gato-cero-go/internal/proto"

// Valores por defecto de almacenamiento local (invariantes C2 y C4).
const (
	// DefaultRingMaxBytes es el tope duro en disco por defecto (10 MiB, C2).
	DefaultRingMaxBytes = 10 * 1024 * 1024
	// MinRingMaxBytes es el piso mínimo aceptado al abrir un DiskRingBuffer.
	MinRingMaxBytes = 1024
	// DefaultDemoToken es el identificador local por defecto cuando no hay GATO_TOKEN ni blob DPAPI.
	DefaultDemoToken = "demo-local-token" //nolint:gosec // G101: valor público de demo local, no es credencial real
	// TokenFileName es el nombre del archivo cifrado con DPAPI en dataDir.
	TokenFileName = "station.token.dpapi"
	// CRMTokenFileName es el archivo cifrado con DPAPI para el token de endpoint del CRM.
	CRMTokenFileName = "crm.token.dpapi" //nolint:gosec // nombre de archivo, no una credencial
	// PrefsFileName es el nombre del archivo de preferencias locales en dataDir.
	PrefsFileName = "prefs.json"
)

// Protector abstrae el cifrado atado a la cuenta de usuario de Windows (DPAPI).
// En Windows usa CryptProtectData/CryptUnprotectData (crypt32.dll, CGO_ENABLED=0);
// en pruebas o fuera de Windows permite inyectar un doble determinista.
type Protector interface {
	Protect(plain []byte) ([]byte, error)
	Unprotect(cipher []byte) ([]byte, error)
}

// RingStore define el contrato público del ring buffer persistente (C2, C4, C8).
type RingStore interface {
	Path() string
	MaxBytes() int
	LastSeq() uint64
	NextSeq() uint64
	DiskBytes() int
	Len() int
	PendingCount() int
	Push(ev proto.TelemetryEvent, summaryEs string) (proto.TelemetryEvent, error)
	PendingFIFO() []proto.TelemetryEvent
	MarkDelivered(eventID string) (bool, error)
	RecentSent(limit int) []proto.SentHistoryItem
}
