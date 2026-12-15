// Package reporter implementa el único canal HTTP de salida de gato-core hacia
// el Cloudflare Worker (stack Cloudflare + Vultr + GitHub Issues) y el receptor
// opcional de ingesta local en loopback (127.0.0.1) para conectores/CRM locales.
package reporter

import (
	"context"
	"encoding/json"
	"time"

	"gato-cero-go/internal/proto"
)

// Límites C2 de red y timeouts por defecto.
const (
	// MaxHTTPResponseBytes limita toda respuesta HTTP del Worker a 1 MiB (C2).
	MaxHTTPResponseBytes = 1024 * 1024
	// MaxLocalIngestBytes limita toda petición entrante en loopback a 256 KiB (C2).
	MaxLocalIngestBytes = 256 * 1024
	// DefaultHTTPTimeout es el timeout por petición hacia el Worker (1800 ms).
	DefaultHTTPTimeout = 1800 * time.Millisecond
	// DefaultEndpointAppID es el app_id por defecto en /local/v1/endpoint-heartbeat.
	DefaultEndpointAppID = "endpoint-local"
)

// TelemetryAck representa la respuesta JSON de POST /api/v1/telemetry.
type TelemetryAck struct {
	Ok              bool    `json:"ok"`
	EventID         string  `json:"event_id,omitempty"`
	IssueID         *uint64 `json:"issue_id,omitempty"`
	PendingCommands *int    `json:"pending_commands,omitempty"`
}

// QueuedControlCommand envuelve un comando C6 encolado en el plano de control.
type QueuedControlCommand struct {
	CommandID string                      `json:"command_id"`
	Command   proto.ControlCommandPayload `json:"command"`
}

// PendingCommandsResponse es el sobre devuelto por GET /api/v1/nodes/{node_id}/commands.
type PendingCommandsResponse struct {
	Commands []QueuedControlCommand `json:"commands"`
}

// CommandResultReport se envía a POST /api/v1/nodes/{node_id}/command-result.
type CommandResultReport struct {
	CommandID string                  `json:"command_id"`
	Ok        bool                    `json:"ok"`
	Diag      *proto.NodeDiagSnapshot `json:"diag,omitempty"`
	Verified  *bool                   `json:"verified,omitempty"`
	Message   *string                 `json:"message,omitempty"`
}

// FeedbackReport se envía a POST /api/v1/nodes/{node_id}/feedback tras FeedbackFish.
type FeedbackReport struct {
	NoticeID string               `json:"notice_id"`
	IssueID  *uint64              `json:"issue_id,omitempty"`
	Helpful  bool                 `json:"helpful"`
	Comment  *string              `json:"comment,omitempty"`
	Snapshot proto.TelemetryEvent `json:"snapshot"`
}

// LocalEndpointHeartbeat representa el cuerpo de POST /local/v1/endpoint-heartbeat.
type LocalEndpointHeartbeat struct {
	AppID        string           `json:"app_id"`
	Ok           *bool            `json:"ok,omitempty"`
	URLPath      *string          `json:"url_path,omitempty"`
	Version      *string          `json:"version,omitempty"`
	CaptureShape *json.RawMessage `json:"capture_shape,omitempty"`
	Note         *string          `json:"note,omitempty"`
}

// LocalIngestHandler procesa mensajes autenticados recibidos por el servidor loopback.
type LocalIngestHandler interface {
	HandleEndpointHeartbeat(hb LocalEndpointHeartbeat) (proto.AgentState, error)
	HandleNmMessage(msg proto.NmMessage) proto.IpcResponsePayload
}

// CloudReporter define el contrato del cliente hacia el Cloudflare Worker.
type CloudReporter interface {
	SendTelemetry(ctx context.Context, bearerToken string, ev proto.TelemetryEvent) (TelemetryAck, int, error)
	FetchCommands(ctx context.Context, bearerToken string, nodeID string) ([]QueuedControlCommand, error)
	ReportCommandResult(ctx context.Context, bearerToken string, nodeID string, res CommandResultReport) error
	SendFeedback(ctx context.Context, bearerToken string, nodeID string, fb FeedbackReport) error
}

// ConnectorPauseNotice representa el aviso informativo de pausa/cierre hacia POST /api/endpoint/conector-pausa del CRM.
type ConnectorPauseNotice struct {
	Conector        string `json:"conector"`
	Pausado         bool   `json:"pausado"`
	HastaMs         *int64 `json:"hasta_ms,omitempty"`
	TiendaCerrada   bool   `json:"tienda_cerrada,omitempty"`
	TiendaReabierta bool   `json:"tienda_reabierta,omitempty"`
	Por             string `json:"por,omitempty"`
	Quien           string `json:"quien,omitempty"`
}

// ConnectorPauseReporter envía avisos informativos de pausa/cierre/reapertura al CRM.
type ConnectorPauseReporter interface {
	SendConnectorPause(ctx context.Context, bearerToken string, notice ConnectorPauseNotice) error
}
