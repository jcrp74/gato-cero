package proto

// Contratos nuevos del Dossier Maestro (sección 3.2); compatibles con timestamps ISO-8601 y epoch ms.

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// HeartbeatSchemaV1 es el identificador de esquema de HeartbeatV1.
const HeartbeatSchemaV1 = "gato-heartbeat-v1"

// CommandSchemaV1 es el identificador de esquema de CommandV1.
const CommandSchemaV1 = "gato-cmd-v1"

// FlexTimestamp representa un instante en milisegundos Unix que acepta en JSON
// tanto cadenas RFC3339/ISO-8601 (p. ej. "2026-11-26T23:30:00Z" o "") como enteros epoch ms.
type FlexTimestamp int64

// MarshalJSON serializa FlexTimestamp como entero de milisegundos Unix (idempotente para fuzzing).
func (ft FlexTimestamp) MarshalJSON() ([]byte, error) {
	return strconv.AppendInt(nil, int64(ft), 10), nil
}

// UnmarshalJSON acepta un entero epoch ms, null o una cadena ISO-8601 / vacía "".
func (ft *FlexTimestamp) UnmarshalJSON(data []byte) error {
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "" || trimmed == "null" {
		*ft = 0
		return nil
	}
	if trimmed[0] == '"' {
		var s string
		if err := json.Unmarshal(data, &s); err != nil {
			return err
		}
		s = strings.TrimSpace(s)
		if s == "" {
			*ft = 0
			return nil
		}
		parsed, err := time.Parse(time.RFC3339Nano, s)
		if err != nil {
			return fmt.Errorf("timestamp ISO-8601 inválido %q: %w", s, err)
		}
		*ft = FlexTimestamp(parsed.UnixMilli())
		return nil
	}
	var ms int64
	if err := json.Unmarshal(data, &ms); err != nil {
		return err
	}
	*ft = FlexTimestamp(ms)
	return nil
}

// Uint64Ms devuelve el timestamp acotado a uint64 (>= 0) para el motor determinista.
func (ft FlexTimestamp) Uint64Ms() uint64 {
	if ft <= 0 {
		return 0
	}
	return uint64(ft)
}

// HeartbeatApp es el estado de un conector dentro de HeartbeatV1.
type HeartbeatApp struct {
	AppID             string        `json:"app_id"`
	Enabled           bool          `json:"enabled"`
	Status            string        `json:"status"`
	LastOkTs          FlexTimestamp `json:"last_ok_ts"`
	TabOpen           bool          `json:"tab_open"`
	NeedsLogin        bool          `json:"needs_login"`
	ErrorCode         string        `json:"error_code"`
	SelectorVersion   string        `json:"selector_version"`
	Detail            string        `json:"detail"`
	StoreControlReady bool          `json:"store_control_ready,omitempty"`
	PortalStoreState  string        `json:"portal_store_state,omitempty"`
}

// HeartbeatV1 es el latido que la extensión unificada de Chrome envía al núcleo.
type HeartbeatV1 struct {
	Schema           string         `json:"schema"`
	Ts               FlexTimestamp  `json:"ts"`
	ExtensionID      string         `json:"extension_id"`
	ExtensionVersion string         `json:"extension_version"`
	ProfileHint      string         `json:"profile_hint"`
	PortInstanceID   string         `json:"port_instance_id,omitempty"`
	Apps             []HeartbeatApp `json:"apps"`
}

// ParseHeartbeat decodifica un HeartbeatV1 y rechaza cualquier esquema distinto de gato-heartbeat-v1.
func ParseHeartbeat(data []byte) (HeartbeatV1, error) {
	var hb HeartbeatV1
	if err := json.Unmarshal(data, &hb); err != nil {
		return HeartbeatV1{}, InvalidPayload(err.Error())
	}
	if hb.Schema != HeartbeatSchemaV1 {
		return HeartbeatV1{}, InvalidPayload(fmt.Sprintf("schema inesperado %q", hb.Schema))
	}
	return hb, nil
}

// CommandParams contiene parámetros opcionales para órdenes de control de tienda.
type CommandParams struct {
	Duration string `json:"duration,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// CommandV1 es una orden cerrada (C3) del núcleo hacia la extensión.
type CommandV1 struct {
	Schema            string         `json:"schema"`
	CmdID             string         `json:"cmd_id"`
	Action            string         `json:"action"`
	AppID             string         `json:"app_id"`
	TriggeredByHuman  *bool          `json:"triggered_by_human,omitempty"`
	ConfirmationNonce string         `json:"confirmation_nonce,omitempty"`
	SentAtMs          uint64         `json:"sent_at_ms,omitempty"`
	ExpiresAtMs       uint64         `json:"expires_at_ms,omitempty"`
	TTLMs             uint64         `json:"ttl_ms,omitempty"`
	Params            *CommandParams `json:"params,omitempty"`
}

var commandV1Actions = map[string]bool{
	"focus_tab": true, "reload_extension": true, "pause_app": true, "resume_app": true, "ping": true,
	"read_store_status": true, "close_store": true, "open_store": true,
}

// Acciones cerradas de CommandV1.
const (
	CommandActionFocusTab        = "focus_tab"
	CommandActionReadStoreStatus = "read_store_status"
	CommandActionCloseStore      = "close_store"
	CommandActionOpenStore       = "open_store"
	MaxStoreControlTTLMs         = 30_000
)

// ParseCommand decodifica un CommandV1 y valida esquema y acción (lista cerrada).
func ParseCommand(data []byte) (CommandV1, error) {
	var c CommandV1
	if err := json.Unmarshal(data, &c); err != nil {
		return CommandV1{}, InvalidPayload(err.Error())
	}
	if err := c.Validate(); err != nil {
		return CommandV1{}, err
	}
	return c, nil
}

// Validate comprueba esquema y acción dentro de la lista cerrada.
func (c CommandV1) Validate() error {
	if c.Schema != CommandSchemaV1 {
		return InvalidPayload(fmt.Sprintf("schema inesperado %q", c.Schema))
	}
	if !commandV1Actions[c.Action] {
		return InvalidPayload(fmt.Sprintf("acción no permitida %q", c.Action))
	}
	if c.Action == CommandActionReadStoreStatus {
		if c.AppID != "rappi" && c.AppID != "pedidosya" {
			return InvalidPayload(fmt.Sprintf("app_id no soportado para control de tienda %q", c.AppID))
		}
	}
	if c.Action == CommandActionCloseStore || c.Action == CommandActionOpenStore {
		if c.AppID != "rappi" && c.AppID != "pedidosya" {
			return InvalidPayload(fmt.Sprintf("app_id no soportado para control de tienda %q", c.AppID))
		}
		if c.TriggeredByHuman == nil || !*c.TriggeredByHuman {
			return InvalidPayload("control de tienda requiere triggered_by_human=true")
		}
		if strings.TrimSpace(c.ConfirmationNonce) == "" {
			return InvalidPayload("control de tienda requiere confirmation_nonce")
		}
		if c.TTLMs == 0 || c.TTLMs > MaxStoreControlTTLMs {
			return InvalidPayload("control de tienda requiere ttl_ms en (0, 30000]")
		}
		if c.SentAtMs > 0 && c.ExpiresAtMs > 0 && (c.ExpiresAtMs <= c.SentAtMs || c.ExpiresAtMs-c.SentAtMs > MaxStoreControlTTLMs) {
			return InvalidPayload("control de tienda requiere expires_at_ms dentro de (sent_at_ms, sent_at_ms+30000]")
		}
	}
	return nil
}
