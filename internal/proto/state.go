package proto

import (
	"encoding/json"
	"fmt"
)

// AgentState represents the deterministic operational states of an app or the station as a whole.
// Global priority: `Offline > NeedsYou > Hunting > Prowling > AllClear`
// (with the `QuietHours` exception for `Offline` vs real `NeedsYou`).
type AgentState int

// Valores posibles (Estados v2 + alias de transición v1).
const (
	AgentStateAllClear AgentState = iota
	AgentStateProwling
	AgentStateHunting
	AgentStateNeedsYou
	AgentStateOffline

	// Alias de transición v1 -> v2.
	AgentStateHealthy    = AgentStateAllClear
	AgentStateRecovering = AgentStateProwling
	AgentStateNeedsHuman = AgentStateNeedsYou
)

// HuntingOrigin distingue la dirección del canal bidireccional HUNTING.
const (
	HuntingOriginNone         = ""
	HuntingOriginLocalAlert   = "local_alert"
	HuntingOriginDevRequested = "dev_requested"
)

// DiagnosticRequest representa una solicitud remota opcional de diagnóstico
// enviada por el plano de control dentro de la respuesta del heartbeat.
type DiagnosticRequest struct {
	RequestID string   `json:"request_id"`
	AppID     string   `json:"app_id,omitempty"`
	Scope     []string `json:"scope,omitempty"`
	Reason    string   `json:"reason,omitempty"`
}

// String devuelve el nombre de cable de AgentState (Estados v2).
func (s AgentState) String() string {
	switch s {
	case AgentStateAllClear:
		return "ALL_CLEAR"
	case AgentStateProwling:
		return "PROWLING"
	case AgentStateHunting:
		return "HUNTING"
	case AgentStateNeedsYou:
		return "NEEDS_YOU"
	case AgentStateOffline:
		return "OFFLINE"
	default:
		return ""
	}
}

// Severity returns the numeric priority matching `Offline > NeedsYou > Hunting > Prowling > AllClear`.
func (s AgentState) Severity() uint8 {
	switch s {
	case AgentStateAllClear:
		return 0
	case AgentStateProwling:
		return 1
	case AgentStateHunting:
		return 2
	case AgentStateNeedsYou:
		return 3
	case AgentStateOffline:
		return 4
	default:
		return 0
	}
}

// VisualState represents the visual state rendered by `gato-cara`
// (adds `StoreClosed` and `Fish` over `AgentState`).
type VisualState int

// Valores posibles (VisualStateAllClear y siguientes).
const (
	VisualStateAllClear VisualState = iota
	VisualStateProwling
	VisualStateHunting
	VisualStateNeedsYou
	VisualStateStoreClosed
	VisualStateOffline
	VisualStateFish

	// Alias de transición v1 -> v2.
	VisualStateHealthy    = VisualStateAllClear
	VisualStateRecovering = VisualStateProwling
	VisualStateNeedsHuman = VisualStateNeedsYou
)

// String devuelve el nombre de cable de VisualState (Estados v2).
func (s VisualState) String() string {
	switch s {
	case VisualStateAllClear:
		return "ALL_CLEAR"
	case VisualStateProwling:
		return "PROWLING"
	case VisualStateHunting:
		return "HUNTING"
	case VisualStateNeedsYou:
		return "NEEDS_YOU"
	case VisualStateStoreClosed:
		return "STORE_CLOSED"
	case VisualStateOffline:
		return "OFFLINE"
	case VisualStateFish:
		return "FISH"
	default:
		return ""
	}
}

// FromAgentState converts AgentState to VisualState.
func (s VisualState) FromAgentState(agentState AgentState) VisualState {
	switch agentState {
	case AgentStateAllClear:
		return VisualStateAllClear
	case AgentStateProwling:
		return VisualStateProwling
	case AgentStateHunting:
		return VisualStateHunting
	case AgentStateNeedsYou:
		return VisualStateNeedsYou
	case AgentStateOffline:
		return VisualStateOffline
	default:
		return VisualStateAllClear
	}
}

// CaptureStatus represents the per-app capture health status reported in Telemetry v1.1.
type CaptureStatus int

// Valores posibles (CaptureStatusOk y siguientes).
const (
	CaptureStatusOk CaptureStatus = iota
	CaptureStatusRot
	CaptureStatusAuthWall
	CaptureStatusOrphaned
	CaptureStatusClosed
	CaptureStatusUnknown
)

// String devuelve el nombre de cable de CaptureStatus.
func (s CaptureStatus) String() string {
	switch s {
	case CaptureStatusOk:
		return "ok"
	case CaptureStatusRot:
		return "rot"
	case CaptureStatusAuthWall:
		return "auth_wall"
	case CaptureStatusOrphaned:
		return "orphaned"
	case CaptureStatusClosed:
		return "closed"
	case CaptureStatusUnknown:
		return "unknown"
	default:
		return ""
	}
}

// IncidentCode represents standardized incident codes matching Track 1 failure taxonomy.
type IncidentCode int

// Valores posibles (IncidentCodeWorkerStall y siguientes).
const (
	IncidentCodeWorkerStall IncidentCode = iota
	IncidentCodeCaptureRot
	IncidentCodeNetworkFlap
	IncidentCodeAuthWall
	IncidentCodeTabOrphaned
	IncidentCodeReadTimeout
	IncidentCodeUserReport
)

// String devuelve el nombre de cable de IncidentCode.
func (c IncidentCode) String() string {
	switch c {
	case IncidentCodeWorkerStall:
		return "WORKER_STALL"
	case IncidentCodeCaptureRot:
		return "CAPTURE_ROT"
	case IncidentCodeNetworkFlap:
		return "NETWORK_FLAP"
	case IncidentCodeAuthWall:
		return "AUTH_WALL"
	case IncidentCodeTabOrphaned:
		return "TAB_ORPHANED"
	case IncidentCodeReadTimeout:
		return "READ_TIMEOUT"
	case IncidentCodeUserReport:
		return "USER_REPORT"
	default:
		return ""
	}
}

// EventSource represents the origin of a telemetry event.
type EventSource int

// Valores posibles (EventSourceProactiveWatchdog y siguientes).
const (
	EventSourceProactiveWatchdog EventSource = iota
	EventSourceUserReport
	EventSourceControlPlane
	EventSourceStartupCheck
	EventSourceDeployVerification
)

// String devuelve el nombre de cable de EventSource.
func (s EventSource) String() string {
	switch s {
	case EventSourceProactiveWatchdog:
		return "proactive_watchdog"
	case EventSourceUserReport:
		return "user_report"
	case EventSourceControlPlane:
		return "control_plane"
	case EventSourceStartupCheck:
		return "startup_check"
	case EventSourceDeployVerification:
		return "deploy_verification"
	default:
		return ""
	}
}

// NegativeControlReason represents known "No-Bugs" (Negative Controls) evaluated before opening any incident.
type NegativeControlReason int

// Valores posibles (NegativeControlReasonWorkerAsleep y siguientes).
const (
	NegativeControlReasonWorkerAsleep NegativeControlReason = iota
	NegativeControlReasonBriefNetworkFlap
	NegativeControlReasonStoreClosedToday
	NegativeControlReasonPortalStoreClosed
	NegativeControlReasonAppDisabledToday
	NegativeControlReasonQuietHours
)

// String devuelve el nombre de cable de NegativeControlReason.
func (r NegativeControlReason) String() string {
	switch r {
	case NegativeControlReasonWorkerAsleep:
		return "worker_asleep"
	case NegativeControlReasonBriefNetworkFlap:
		return "brief_network_flap"
	case NegativeControlReasonStoreClosedToday:
		return "store_closed_today"
	case NegativeControlReasonPortalStoreClosed:
		return "portal_store_closed"
	case NegativeControlReasonAppDisabledToday:
		return "app_disabled_today"
	case NegativeControlReasonQuietHours:
		return "quiet_hours"
	default:
		return ""
	}
}

// SignalKind represents the kind of signal.
type SignalKind int

// Valores posibles (SignalKindTick y siguientes).
const (
	SignalKindTick SignalKind = iota
	SignalKindNetworkStatus
	SignalKindChromeStatus
	SignalKindExtensionPingResult
	SignalKindAppReadOk
	SignalKindCaptureRotObserved
	SignalKindAuthWallDetected
	SignalKindTabOrphaned
	SignalKindPortalStoreClosed
	SignalKindStoreClosedToday
	SignalKindAppDisabledToday
	SignalKindQuietHoursStatus
	SignalKindUserReport
	SignalKindReset
)

// Signal represents a pure signal input fed into `StateEngine::process(now_ms, signal)`.
type Signal struct {
	Kind SignalKind

	// Fields for different signal kinds
	NetworkStatus       *SignalNetworkStatus       `json:"network_status,omitempty"`
	ChromeStatus        *SignalChromeStatus        `json:"chrome_status,omitempty"`
	ExtensionPingResult *SignalExtensionPingResult `json:"extension_ping_result,omitempty"`
	AppReadOk           *SignalAppReadOk           `json:"app_read_ok,omitempty"`
	CaptureRotObserved  *SignalCaptureRotObserved  `json:"capture_rot_observed,omitempty"`
	AuthWallDetected    *SignalAuthWallDetected    `json:"auth_wall_detected,omitempty"`
	TabOrphaned         *SignalTabOrphaned         `json:"tab_orphaned,omitempty"`
	PortalStoreClosed   *SignalPortalStoreClosed   `json:"portal_store_closed,omitempty"`
	StoreClosedToday    *SignalStoreClosedToday    `json:"store_closed_today,omitempty"`
	AppDisabledToday    *SignalAppDisabledToday    `json:"app_disabled_today,omitempty"`
	QuietHoursStatus    *SignalQuietHoursStatus    `json:"quiet_hours_status,omitempty"`
	UserReport          *SignalUserReport          `json:"user_report,omitempty"`
}

// SignalNetworkStatus es el contenido de la señal NetworkStatus.
type SignalNetworkStatus struct {
	Online bool `json:"online"`
}

// SignalChromeStatus es el contenido de la señal ChromeStatus.
type SignalChromeStatus struct {
	Running bool `json:"running"`
}

// SignalExtensionPingResult es el contenido de la señal ExtensionPingResult.
type SignalExtensionPingResult struct {
	Ok           bool    `json:"ok"`
	LatencyMs    *uint32 `json:"latency_ms,omitempty"`
	WorkerAsleep bool    `json:"worker_asleep"`
}

// SignalAppReadOk es el contenido de la señal AppReadOk.
type SignalAppReadOk struct {
	AppID            string           `json:"app_id"`
	URLPath          *string          `json:"url_path,omitempty"`
	CaptureShape     *json.RawMessage `json:"capture_shape,omitempty"`
	ExtensionVersion *string          `json:"extension_version,omitempty"`
}

// SignalCaptureRotObserved es el contenido de la señal CaptureRotObserved.
type SignalCaptureRotObserved struct {
	AppID            string          `json:"app_id"`
	URLPath          string          `json:"url_path"`
	CaptureShape     json.RawMessage `json:"capture_shape"`
	ExtensionVersion *string         `json:"extension_version,omitempty"`
}

// SignalAuthWallDetected es el contenido de la señal AuthWallDetected.
type SignalAuthWallDetected struct {
	AppID            string  `json:"app_id"`
	StatusCode       *uint16 `json:"http_status,omitempty"`
	URLPath          string  `json:"url_path"`
	ExtensionVersion *string `json:"extension_version,omitempty"`
}

// SignalTabOrphaned es el contenido de la señal TabOrphaned.
type SignalTabOrphaned struct {
	AppID            string  `json:"app_id"`
	ExtensionVersion *string `json:"extension_version,omitempty"`
}

// SignalPortalStoreClosed es el contenido de la señal PortalStoreClosed.
type SignalPortalStoreClosed struct {
	AppID  string `json:"app_id"`
	Closed bool   `json:"closed"`
}

// SignalStoreClosedToday es el contenido de la señal StoreClosedToday.
type SignalStoreClosedToday struct {
	Closed bool `json:"closed"`
}

// SignalAppDisabledToday es el contenido de la señal AppDisabledToday.
type SignalAppDisabledToday struct {
	AppID    string `json:"app_id"`
	Disabled bool   `json:"disabled"`
}

// SignalQuietHoursStatus es el contenido de la señal QuietHoursStatus.
type SignalQuietHoursStatus struct {
	Active bool `json:"active"`
}

// SignalUserReport es el contenido de la señal UserReport.
type SignalUserReport struct {
	AppID            string  `json:"app_id"`
	Note             *string `json:"note,omitempty"`
	ExtensionVersion *string `json:"extension_version,omitempty"`
}

// MarshalJSON implements custom JSON marshaling for Signal.
func (s Signal) MarshalJSON() ([]byte, error) {
	type Alias Signal
	alias := Alias(s)

	switch s.Kind {
	case SignalKindTick:
		return json.Marshal(struct {
			Kind string `json:"kind"`
		}{
			Kind: "tick",
		})
	case SignalKindNetworkStatus:
		return json.Marshal(struct {
			Kind    string               `json:"kind"`
			Payload *SignalNetworkStatus `json:"payload,omitempty"`
		}{
			Kind:    "network_status",
			Payload: alias.NetworkStatus,
		})
	case SignalKindChromeStatus:
		return json.Marshal(struct {
			Kind    string              `json:"kind"`
			Payload *SignalChromeStatus `json:"payload,omitempty"`
		}{
			Kind:    "chrome_status",
			Payload: alias.ChromeStatus,
		})
	case SignalKindExtensionPingResult:
		return json.Marshal(struct {
			Kind    string                     `json:"kind"`
			Payload *SignalExtensionPingResult `json:"payload,omitempty"`
		}{
			Kind:    "extension_ping_result",
			Payload: alias.ExtensionPingResult,
		})
	case SignalKindAppReadOk:
		return json.Marshal(struct {
			Kind    string           `json:"kind"`
			Payload *SignalAppReadOk `json:"payload,omitempty"`
		}{
			Kind:    "app_read_ok",
			Payload: alias.AppReadOk,
		})
	case SignalKindCaptureRotObserved:
		return json.Marshal(struct {
			Kind    string                    `json:"kind"`
			Payload *SignalCaptureRotObserved `json:"payload,omitempty"`
		}{
			Kind:    "capture_rot_observed",
			Payload: alias.CaptureRotObserved,
		})
	case SignalKindAuthWallDetected:
		return json.Marshal(struct {
			Kind    string                  `json:"kind"`
			Payload *SignalAuthWallDetected `json:"payload,omitempty"`
		}{
			Kind:    "auth_wall_detected",
			Payload: alias.AuthWallDetected,
		})
	case SignalKindTabOrphaned:
		return json.Marshal(struct {
			Kind    string             `json:"kind"`
			Payload *SignalTabOrphaned `json:"payload,omitempty"`
		}{
			Kind:    "tab_orphaned",
			Payload: alias.TabOrphaned,
		})
	case SignalKindPortalStoreClosed:
		return json.Marshal(struct {
			Kind    string                   `json:"kind"`
			Payload *SignalPortalStoreClosed `json:"payload,omitempty"`
		}{
			Kind:    "portal_store_closed",
			Payload: alias.PortalStoreClosed,
		})
	case SignalKindStoreClosedToday:
		return json.Marshal(struct {
			Kind    string                  `json:"kind"`
			Payload *SignalStoreClosedToday `json:"payload,omitempty"`
		}{
			Kind:    "store_closed_today",
			Payload: alias.StoreClosedToday,
		})
	case SignalKindAppDisabledToday:
		return json.Marshal(struct {
			Kind    string                  `json:"kind"`
			Payload *SignalAppDisabledToday `json:"payload,omitempty"`
		}{
			Kind:    "app_disabled_today",
			Payload: alias.AppDisabledToday,
		})
	case SignalKindQuietHoursStatus:
		return json.Marshal(struct {
			Kind    string                  `json:"kind"`
			Payload *SignalQuietHoursStatus `json:"payload,omitempty"`
		}{
			Kind:    "quiet_hours_status",
			Payload: alias.QuietHoursStatus,
		})
	case SignalKindUserReport:
		return json.Marshal(struct {
			Kind    string            `json:"kind"`
			Payload *SignalUserReport `json:"payload,omitempty"`
		}{
			Kind:    "user_report",
			Payload: alias.UserReport,
		})
	case SignalKindReset:
		return json.Marshal(struct {
			Kind string `json:"kind"`
		}{
			Kind: "reset",
		})
	default:
		return nil, fmt.Errorf("unknown signal kind: %d", s.Kind)
	}
}

// UnmarshalJSON implements custom JSON unmarshaling for Signal.
func (s *Signal) UnmarshalJSON(data []byte) error {
	var raw struct {
		Kind    string          `json:"kind"`
		Payload json.RawMessage `json:"payload,omitempty"`
	}

	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	switch raw.Kind {
	case "tick":
		s.Kind = SignalKindTick
	case "network_status":
		s.Kind = SignalKindNetworkStatus
		var payload SignalNetworkStatus
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.NetworkStatus = &payload
	case "chrome_status":
		s.Kind = SignalKindChromeStatus
		var payload SignalChromeStatus
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.ChromeStatus = &payload
	case "extension_ping_result":
		s.Kind = SignalKindExtensionPingResult
		var payload SignalExtensionPingResult
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.ExtensionPingResult = &payload
	case "app_read_ok":
		s.Kind = SignalKindAppReadOk
		var payload SignalAppReadOk
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.AppReadOk = &payload
	case "capture_rot_observed":
		s.Kind = SignalKindCaptureRotObserved
		var payload SignalCaptureRotObserved
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.CaptureRotObserved = &payload
	case "auth_wall_detected":
		s.Kind = SignalKindAuthWallDetected
		var payload SignalAuthWallDetected
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.AuthWallDetected = &payload
	case "tab_orphaned":
		s.Kind = SignalKindTabOrphaned
		var payload SignalTabOrphaned
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.TabOrphaned = &payload
	case "portal_store_closed":
		s.Kind = SignalKindPortalStoreClosed
		var payload SignalPortalStoreClosed
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.PortalStoreClosed = &payload
	case "store_closed_today":
		s.Kind = SignalKindStoreClosedToday
		var payload SignalStoreClosedToday
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.StoreClosedToday = &payload
	case "app_disabled_today":
		s.Kind = SignalKindAppDisabledToday
		var payload SignalAppDisabledToday
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.AppDisabledToday = &payload
	case "quiet_hours_status":
		s.Kind = SignalKindQuietHoursStatus
		var payload SignalQuietHoursStatus
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.QuietHoursStatus = &payload
	case "user_report":
		s.Kind = SignalKindUserReport
		var payload SignalUserReport
		if err := json.Unmarshal(raw.Payload, &payload); err != nil {
			return err
		}
		s.UserReport = &payload
	case "reset":
		s.Kind = SignalKindReset
	default:
		return fmt.Errorf("unknown signal kind: %s", raw.Kind)
	}

	return nil
}

// IncidentCandidate represents an unsanitized or pre-sanitized incident emitted by the engine on anomaly detection.
type IncidentCandidate struct {
	Code             IncidentCode     `json:"code"`
	AppID            string           `json:"app_id"`
	Source           EventSource      `json:"source"`
	ExtensionVersion *string          `json:"extension_version,omitempty"`
	UserNote         *string          `json:"user_note,omitempty"`
	URLPath          *string          `json:"url_path,omitempty"`
	CaptureShape     *json.RawMessage `json:"capture_shape,omitempty"`
}

// EngineOutput represents the deterministic result returned by `StateEngine::process(now_ms, signal)`.
type EngineOutput struct {
	PrevGlobalState AgentState             `json:"prev_global_state"`
	GlobalState     AgentState             `json:"global_state"`
	StateChanged    bool                   `json:"state_changed"`
	SuppressedBy    *NegativeControlReason `json:"suppressed_by,omitempty"`
	EmittedIncident *IncidentCandidate     `json:"emitted_incident,omitempty"`
	RecoveredApps   []string               `json:"recovered_apps"`
}
