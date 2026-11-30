package proto

import (
	"encoding/json"
	"math"
	"time"
)

// TelemetrySchemaVersion is the fixed schema version for Telemetry v1.1.
const TelemetrySchemaVersion = "1.1"

// TelemetryLayers represents system health layers observed on the local station.
type TelemetryLayers struct {
	OsOnline        bool    `json:"os_online"`
	ChromeRunning   bool    `json:"chrome_running"`
	ExtensionPingMs *uint32 `json:"extension_ping_ms,omitempty"`
}

// DefaultTelemetryLayers returns the default telemetry layers.
func DefaultTelemetryLayers() TelemetryLayers {
	return TelemetryLayers{
		OsOnline:        true,
		ChromeRunning:   true,
		ExtensionPingMs: uint32Ptr(12),
	}
}

// AppTelemetry represents a per-app telemetry snapshot included in TelemetryEvent.apps.
type AppTelemetry struct {
	State          AgentState    `json:"state"`
	LastReadAgeSec uint64        `json:"last_read_age_sec"`
	Capture        CaptureStatus `json:"capture"`
}

// IncidentPayload represents sanitized incident details attached to a TelemetryEvent.
type IncidentPayload struct {
	Code             IncidentCode     `json:"code"`
	App              string           `json:"app"`
	ExtensionVersion *string          `json:"extension_version,omitempty"`
	UserNote         *string          `json:"user_note,omitempty"`
	URLPath          *string          `json:"url_path,omitempty"`
	CaptureShape     *json.RawMessage `json:"capture_shape,omitempty"`
}

// TelemetryEvent represents a canonical Telemetry Event v1.1 persisted in the local ring buffer and shipped to Cloudflare Worker.
type TelemetryEvent struct {
	SchemaVersion      string                  `json:"schema_version"`
	EventID            string                  `json:"event_id"`
	Seq                uint64                  `json:"seq"`
	NodeID             string                  `json:"node_id"`
	AgentVersion       string                  `json:"agent_version"`
	Timestamp          string                  `json:"timestamp"`
	State              AgentState              `json:"state"`
	Source             EventSource             `json:"source"`
	Layers             TelemetryLayers         `json:"layers"`
	Apps               map[string]AppTelemetry `json:"apps"`
	Incident           *IncidentPayload        `json:"incident,omitempty"`
	TelemetryWindowSec uint64                  `json:"telemetry_window_sec"`
}

// NewTelemetryEvent creates a new TelemetryEvent with default values.
func NewTelemetryEvent(
	eventID string,
	seq uint64,
	nodeID string,
	agentVersion string,
	timestampMs uint64,
	state AgentState,
	source EventSource,
	apps map[string]AppTelemetry,
	incident *IncidentPayload,
	telemetryWindowSec uint64,
) TelemetryEvent {
	return TelemetryEvent{
		SchemaVersion:      TelemetrySchemaVersion,
		EventID:            eventID,
		Seq:                seq,
		NodeID:             nodeID,
		AgentVersion:       agentVersion,
		Timestamp:          FormatUTCISO8601(timestampMs),
		State:              state,
		Source:             source,
		Layers:             DefaultTelemetryLayers(),
		Apps:               apps,
		Incident:           incident,
		TelemetryWindowSec: telemetryWindowSec,
	}
}

// uint32Ptr returns a pointer to the given uint32 value.
func uint32Ptr(v uint32) *uint32 {
	return &v
}

// FormatUTCISO8601 convierte milisegundos Unix a "YYYY-MM-DDTHH:MM:SSZ" (UTC), como format_utc_iso8601 en Rust.
func FormatUTCISO8601(timestampMs uint64) string {
	const maxMs = uint64(math.MaxInt64)
	if timestampMs > maxMs {
		timestampMs = maxMs
	}
	ms := int64(timestampMs) //nolint:gosec // acotado a MaxInt64 justo arriba
	return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05Z")
}
