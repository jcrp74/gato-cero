package proto

import (
	"encoding/json"
	"fmt"
)

// Sobres etiquetados (serde tag + content). Al decodificar, el payload se convierte al tipo
// concreto de la variante; nunca queda como map[string]interface{}.

// AckPayload es el contenido de IpcResponse::Ack.
type AckPayload struct {
	Message string `json:"message"`
}

// ErrorPayload es el contenido de IpcResponse::Error.
type ErrorPayload struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ExtCommandsPayload es el contenido de IpcResponse::Commands: órdenes gato-cmd-v1
// que gato-nm-host escribe a la extensión por el puerto persistente.
type ExtCommandsPayload struct {
	Commands []CommandV1 `json:"commands"`
}

// MarshalJSON implementa json.Marshaler: {"cmd": ..., "payload": ...}.
func (c ControlCommandPayload) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Cmd     ControlCommand `json:"cmd"`
		Payload any            `json:"payload,omitempty"`
	}{c.Command, c.Payload})
}

// UnmarshalJSON implementa json.Unmarshaler con payload tipado por variante.
func (c *ControlCommandPayload) UnmarshalJSON(data []byte) error {
	var w struct {
		Cmd     ControlCommand  `json:"cmd"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	var (
		p   any
		err error
	)
	switch w.Cmd {
	case ControlCommandCollectDiag:
	case ControlCommandVerifyDeploy:
		p, err = decodeAs[VerifyDeployPayload](w.Payload)
	case ControlCommandSyncPolicy:
		p, err = decodeAs[RemotePolicy](w.Payload)
	case ControlCommandPushNotice:
		p, err = decodeAs[PushNoticePayload](w.Payload)
	case ControlCommandStageUpdate:
		p, err = decodeAs[StageUpdatePayload](w.Payload)
	default:
		return fmt.Errorf("unknown control command: %d", w.Cmd)
	}
	if err != nil {
		return InvalidPayload(err.Error())
	}
	*c = ControlCommandPayload{Command: w.Cmd, Payload: p}
	return nil
}

// MarshalJSON implementa json.Marshaler: {"action": ..., "payload": ...}.
func (c CaraCommandPayload) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Action  CaraCommand `json:"action"`
		Payload any         `json:"payload,omitempty"`
	}{c.Action, c.Payload})
}

// UnmarshalJSON implementa json.Unmarshaler con payload tipado por variante de CaraCommand.
func (c *CaraCommandPayload) UnmarshalJSON(data []byte) error {
	var w struct {
		Action  CaraCommand     `json:"action"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	var (
		p   any
		err error
	)
	switch w.Action {
	case CaraCommandGetSnapshot, CaraCommandInstallPendingUpdate:
	case CaraCommandFocusExistingTab:
		p, err = decodeAs[CaraFocusExistingTabPayload](w.Payload)
	case CaraCommandSnoozeNeedsHuman:
		p, err = decodeAs[SnoozeNeedsHumanPayload](w.Payload)
	case CaraCommandSubmitUserReport:
		p, err = decodeAs[SubmitUserReportPayload](w.Payload)
	case CaraCommandSetPresenceMode:
		p, err = decodeAs[PresenceMode](w.Payload)
	case CaraCommandUpdatePreferences:
		p, err = decodeAs[UserPreferences](w.Payload)
	case CaraCommandToggleStoreClosedToday:
		p, err = decodeAs[bool](w.Payload)
	case CaraCommandToggleAppDisabledToday:
		p, err = decodeAs[ToggleAppDisabledTodayPayload](w.Payload)
	case CaraCommandFeedbackFish:
		p, err = decodeAs[FeedbackFishPayload](w.Payload)
	case CaraCommandDismissNotice:
		p, err = decodeAs[DismissNoticePayload](w.Payload)
	case CaraCommandTriggerDemoScene:
		p, err = decodeAs[DemoScene](w.Payload)
	case CaraCommandSetPortalStoreState:
		p, err = decodeAs[SetPortalStoreStatePayload](w.Payload)
	default:
		return fmt.Errorf("unknown cara command: %d", w.Action)
	}
	if err != nil {
		return InvalidPayload(err.Error())
	}
	*c = CaraCommandPayload{Action: w.Action, Payload: p}
	return nil
}

// MarshalJSON implementa json.Marshaler: {"sim": ..., "payload": ...}.
func (s SimCommandPayload) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Sim     SimCommand `json:"sim"`
		Payload any        `json:"payload,omitempty"`
	}{s.Command, s.Payload})
}

// UnmarshalJSON implementa json.Unmarshaler con payload tipado por variante de SimCommand.
func (s *SimCommandPayload) UnmarshalJSON(data []byte) error {
	var w struct {
		Sim     SimCommand      `json:"sim"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	var (
		p   any
		err error
	)
	switch w.Sim {
	case SimCommandReset:
	case SimCommandRunScene:
		p, err = decodeAs[DemoScene](w.Payload)
	case SimCommandInjectSignal:
		p, err = decodeAs[InjectSignalPayload](w.Payload)
	case SimCommandAdvanceClock:
		p, err = decodeAs[AdvanceClockPayload](w.Payload)
	case SimCommandSimulateDeploy:
		p, err = decodeAs[SimulateDeployPayload](w.Payload)
	case SimCommandForceOfflineQueueTest:
		p, err = decodeAs[ForceOfflineQueueTestPayload](w.Payload)
	default:
		return fmt.Errorf("unknown sim command: %d", w.Sim)
	}
	if err != nil {
		return InvalidPayload(err.Error())
	}
	*s = SimCommandPayload{Command: w.Sim, Payload: p}
	return nil
}

// MarshalJSON implementa json.Marshaler: {"event": ..., "payload": ...}.
func (n NmPayloadEnvelope) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Event   NmPayload `json:"event"`
		Payload any       `json:"payload,omitempty"`
	}{n.Event, n.Payload})
}

// UnmarshalJSON implementa json.Unmarshaler con payload tipado por variante de NmPayload.
func (n *NmPayloadEnvelope) UnmarshalJSON(data []byte) error {
	var w struct {
		Event   NmPayload       `json:"event"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	var (
		p   any
		err error
	)
	switch w.Event {
	case NmPayloadHeartbeat:
		p, err = decodeAs[HeartbeatPayload](w.Payload)
	case NmPayloadAppRead:
		p, err = decodeAs[AppReadPayload](w.Payload)
	case NmPayloadCaptureRot:
		p, err = decodeAs[CaptureRotPayload](w.Payload)
	case NmPayloadAuthWall:
		p, err = decodeAs[AuthWallPayload](w.Payload)
	case NmPayloadTabOrphaned:
		p, err = decodeAs[TabOrphanedPayload](w.Payload)
	case NmPayloadPortalStoreClosed:
		p, err = decodeAs[PortalStoreClosedPayload](w.Payload)
	case NmPayloadCommandResult:
		p, err = decodeAs[CommandResultPayload](w.Payload)
	case NmPayloadTakeCommands:
		// Sin payload.
	default:
		return fmt.Errorf("unknown nm payload: %d", w.Event)
	}
	if err != nil {
		return InvalidPayload(err.Error())
	}
	*n = NmPayloadEnvelope{Event: w.Event, Payload: p}
	return nil
}

// MarshalJSON implementa json.Marshaler con formato de cable Rust:
// {"extension_id": ..., "chrome_profile": ..., "payload": {"event": ..., "payload": ...}}.
func (nm NmMessage) MarshalJSON() ([]byte, error) {
	var inner any
	switch nm.Payload {
	case NmPayloadHeartbeat:
		if nm.Heartbeat != nil {
			inner = *nm.Heartbeat
		}
	case NmPayloadAppRead:
		if nm.AppRead != nil {
			inner = *nm.AppRead
		}
	case NmPayloadCaptureRot:
		if nm.CaptureRot != nil {
			inner = *nm.CaptureRot
		}
	case NmPayloadAuthWall:
		if nm.AuthWall != nil {
			inner = *nm.AuthWall
		}
	case NmPayloadTabOrphaned:
		if nm.TabOrphaned != nil {
			inner = *nm.TabOrphaned
		}
	case NmPayloadPortalStoreClosed:
		if nm.PortalStoreClosed != nil {
			inner = *nm.PortalStoreClosed
		}
	case NmPayloadCommandResult:
		if nm.CommandResult != nil {
			inner = *nm.CommandResult
		}
	case NmPayloadTakeCommands:
		// Sin payload.
	default:
		return nil, fmt.Errorf("unknown nm payload: %d", nm.Payload)
	}
	return json.Marshal(struct {
		ExtensionID    string            `json:"extension_id"`
		ChromeProfile  string            `json:"chrome_profile"`
		PortInstanceID string            `json:"port_instance_id,omitempty"`
		Payload        NmPayloadEnvelope `json:"payload"`
	}{
		ExtensionID:    nm.ExtensionID,
		ChromeProfile:  nm.ChromeProfile,
		PortInstanceID: nm.PortInstanceID,
		Payload:        NmPayloadEnvelope{Event: nm.Payload, Payload: inner},
	})
}

// UnmarshalJSON implementa json.Unmarshaler para NmMessage según el contrato Rust.
func (nm *NmMessage) UnmarshalJSON(data []byte) error {
	var w struct {
		ExtensionID    string            `json:"extension_id"`
		ChromeProfile  string            `json:"chrome_profile"`
		PortInstanceID string            `json:"port_instance_id,omitempty"`
		Payload        NmPayloadEnvelope `json:"payload"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	out := NmMessage{
		ExtensionID:    w.ExtensionID,
		ChromeProfile:  w.ChromeProfile,
		PortInstanceID: w.PortInstanceID,
		Payload:        w.Payload.Event,
	}
	switch v := w.Payload.Payload.(type) {
	case HeartbeatPayload:
		out.Heartbeat = &v
	case AppReadPayload:
		out.AppRead = &v
	case CaptureRotPayload:
		out.CaptureRot = &v
	case AuthWallPayload:
		out.AuthWall = &v
	case TabOrphanedPayload:
		out.TabOrphaned = &v
	case PortalStoreClosedPayload:
		out.PortalStoreClosed = &v
	case CommandResultPayload:
		out.CommandResult = &v
	}
	*nm = out
	return nil
}

// MarshalJSON implementa json.Marshaler: {"type": ..., "payload": ...}.
func (r IpcRequestPayload) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type    IpcRequest `json:"type"`
		Payload any        `json:"payload,omitempty"`
	}{r.RequestType, r.Payload})
}

// UnmarshalJSON implementa json.Unmarshaler con payload tipado por variante.
func (r *IpcRequestPayload) UnmarshalJSON(data []byte) error {
	var w struct {
		Type    IpcRequest      `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	var (
		p   any
		err error
	)
	switch w.Type {
	case IpcRequestCara:
		p, err = decodeAs[CaraCommandPayload](w.Payload)
	case IpcRequestNm:
		p, err = decodeAs[NmMessage](w.Payload)
	case IpcRequestSim:
		p, err = decodeAs[SimCommandPayload](w.Payload)
	case IpcRequestAdmin:
		p, err = decodeAs[ControlCommandPayload](w.Payload)
	default:
		return fmt.Errorf("proto: tipo de IpcRequest desconocido %d", w.Type)
	}
	if err != nil {
		return err
	}
	*r = IpcRequestPayload{RequestType: w.Type, Payload: p}
	return nil
}

// MarshalJSON implementa json.Marshaler: {"type": ..., "payload": ...}.
func (r IpcResponsePayload) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Type    IpcResponse `json:"type"`
		Payload any         `json:"payload,omitempty"`
	}{r.Response, r.Payload})
}

// UnmarshalJSON implementa json.Unmarshaler con payload tipado por variante.
func (r *IpcResponsePayload) UnmarshalJSON(data []byte) error {
	var w struct {
		Type    IpcResponse     `json:"type"`
		Payload json.RawMessage `json:"payload"`
	}
	if err := json.Unmarshal(data, &w); err != nil {
		return err
	}
	var (
		p   any
		err error
	)
	hasPayload := len(w.Payload) > 0 && string(w.Payload) != "null"
	switch w.Type {
	case IpcResponseOk:
	case IpcResponseSnapshot:
		p, err = decodeAs[CoreSnapshot](w.Payload)
	case IpcResponseDiag:
		p, err = decodeAs[NodeDiagSnapshot](w.Payload)
	case IpcResponseAck:
		if hasPayload {
			p, err = decodeAs[AckPayload](w.Payload)
		}
	case IpcResponseError:
		if hasPayload {
			p, err = decodeAs[ErrorPayload](w.Payload)
		}
	case IpcResponseCommands:
		p, err = decodeAs[ExtCommandsPayload](w.Payload)
	default:
		return fmt.Errorf("proto: tipo de IpcResponse desconocido %d", w.Type)
	}
	if err != nil {
		return err
	}
	*r = IpcResponsePayload{Response: w.Type, Payload: p}
	return nil
}
