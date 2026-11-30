package proto

import (
	"encoding/json"
	"fmt"
)

// ContractError represents contract validation errors for C3, C6, and C9 invariants.
type ContractError struct {
	Message string
}

func (e *ContractError) Error() string {
	return e.Message
}

// Valores posibles (HumanTriggerRequired y siguientes).
var (
	HumanTriggerRequired  = &ContractError{Message: "C3 violation: FocusExistingTab requires triggered_by_human == true"}
	UnauthorizedExtension = func(extensionID string) *ContractError {
		return &ContractError{Message: fmt.Sprintf("C9 violation: unauthorized extension_id '%s'", extensionID)}
	}
	UnauthorizedProfile = func(chromeProfile string) *ContractError {
		return &ContractError{Message: fmt.Sprintf("C9 violation: unauthorized chrome_profile '%s'", chromeProfile)}
	}
	InvalidPayload = func(msg string) *ContractError {
		return &ContractError{Message: fmt.Sprintf("invalid contract payload: %s", msg)}
	}
)

// ExtensionCommand represents C3: Strictly read-only mechanical contract towards the Chrome extension.
type ExtensionCommand int

// Valores posibles (ExtensionCommandPing y siguientes).
const (
	ExtensionCommandPing ExtensionCommand = iota
	ExtensionCommandCollectDiag
	ExtensionCommandFocusExistingTab
)

// String devuelve el nombre de cable de ExtensionCommand.
func (ec ExtensionCommand) String() string {
	switch ec {
	case ExtensionCommandPing:
		return "ping"
	case ExtensionCommandCollectDiag:
		return "collect_diag"
	case ExtensionCommandFocusExistingTab:
		return "focus_existing_tab"
	default:
		return ""
	}
}

// FocusExistingTabPayload represents the payload for FocusExistingTab command.
type FocusExistingTabPayload struct {
	TabID            uint32 `json:"tab_id"`
	TriggeredByHuman bool   `json:"triggered_by_human"`
}

// ExtensionCommandPayload represents the payload for an extension command.
type ExtensionCommandPayload struct {
	Command ExtensionCommand
	Payload interface{}
}

// MarshalJSON implements custom JSON marshaling for ExtensionCommand.
func (ec ExtensionCommand) MarshalJSON() ([]byte, error) {
	switch ec {
	case ExtensionCommandPing:
		return json.Marshal("ping")
	case ExtensionCommandCollectDiag:
		return json.Marshal("collect_diag")
	case ExtensionCommandFocusExistingTab:
		return json.Marshal("focus_existing_tab")
	default:
		return nil, fmt.Errorf("unknown extension command: %d", ec)
	}
}

// UnmarshalJSON implements custom JSON unmarshaling for ExtensionCommand.
func (ec *ExtensionCommand) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	switch s {
	case "ping":
		*ec = ExtensionCommandPing
	case "collect_diag":
		*ec = ExtensionCommandCollectDiag
	case "focus_existing_tab":
		*ec = ExtensionCommandFocusExistingTab
	default:
		return fmt.Errorf("unknown extension command: %s", s)
	}

	return nil
}

// ExtensionCommandFromJSONValidated deserializes an ExtensionCommand from JSON and validates C3 invariants.
func ExtensionCommandFromJSONValidated(raw string) (ExtensionCommandPayload, error) {
	var cmd struct {
		Cmd     ExtensionCommand `json:"cmd"`
		Payload json.RawMessage  `json:"payload,omitempty"`
	}

	if err := json.Unmarshal([]byte(raw), &cmd); err != nil {
		return ExtensionCommandPayload{}, InvalidPayload(err.Error())
	}

	switch cmd.Cmd {
	case ExtensionCommandPing, ExtensionCommandCollectDiag:
		return ExtensionCommandPayload{Command: cmd.Cmd, Payload: nil}, nil
	case ExtensionCommandFocusExistingTab:
		var payload FocusExistingTabPayload
		if err := json.Unmarshal(cmd.Payload, &payload); err != nil {
			return ExtensionCommandPayload{}, InvalidPayload(err.Error())
		}
		if !payload.TriggeredByHuman {
			return ExtensionCommandPayload{}, HumanTriggerRequired
		}
		return ExtensionCommandPayload{Command: cmd.Cmd, Payload: payload}, nil
	default:
		return ExtensionCommandPayload{}, fmt.Errorf("unknown extension command: %d", cmd.Cmd)
	}
}

// NoticeKind represents the kind of human-facing notice pushed from the Control Plane.
type NoticeKind int

// Valores posibles (NoticeKindFishDelivered y siguientes).
const (
	NoticeKindFishDelivered NoticeKind = iota
	NoticeKindWorkflowGuide
	NoticeKindInfo
	NoticeKindMaintenance
)

// String devuelve el nombre de cable de NoticeKind.
func (nk NoticeKind) String() string {
	switch nk {
	case NoticeKindFishDelivered:
		return "fish_delivered"
	case NoticeKindWorkflowGuide:
		return "workflow_guide"
	case NoticeKindInfo:
		return "info"
	case NoticeKindMaintenance:
		return "maintenance"
	default:
		return ""
	}
}

// ControlCommand represents C6: Closed, authenticated Control Plane command enum from Cloudflare / `gatoctl`.
type ControlCommand int

// Valores posibles (ControlCommandCollectDiag y siguientes).
const (
	ControlCommandCollectDiag ControlCommand = iota
	ControlCommandVerifyDeploy
	ControlCommandSyncPolicy
	ControlCommandPushNotice
	ControlCommandStageUpdate
)

// String devuelve el nombre de cable de ControlCommand.
func (cc ControlCommand) String() string {
	switch cc {
	case ControlCommandCollectDiag:
		return "collect_diag"
	case ControlCommandVerifyDeploy:
		return "verify_deploy"
	case ControlCommandSyncPolicy:
		return "sync_policy"
	case ControlCommandPushNotice:
		return "push_notice"
	case ControlCommandStageUpdate:
		return "stage_update"
	default:
		return ""
	}
}

// VerifyDeployPayload represents the payload for VerifyDeploy command.
type VerifyDeployPayload struct {
	IssueID    uint64   `json:"issue_id"`
	SummaryEs  string   `json:"summary_es"`
	GuideSteps []string `json:"guide_steps"`
}

// PushNoticePayload represents the payload for PushNotice command.
type PushNoticePayload struct {
	NoticeID   string     `json:"notice_id"`
	IssueID    *uint64    `json:"issue_id,omitempty"`
	Title      string     `json:"title"`
	BodyEs     string     `json:"body_es"`
	Kind       NoticeKind `json:"kind"`
	GuideSteps []string   `json:"guide_steps"`
}

// StageUpdatePayload represents the payload for StageUpdate command.
type StageUpdatePayload struct {
	Version          string `json:"version"`
	URL              string `json:"url"`
	Sha256           string `json:"sha256"`
	SignatureEd25519 string `json:"signature_ed25519"`
}

// ControlCommandPayload represents the payload for a control command.
type ControlCommandPayload struct {
	Command ControlCommand
	Payload interface{}
}

// MarshalJSON implements custom JSON marshaling for ControlCommand.
func (cc ControlCommand) MarshalJSON() ([]byte, error) {
	switch cc {
	case ControlCommandCollectDiag:
		return json.Marshal("collect_diag")
	case ControlCommandVerifyDeploy:
		return json.Marshal("verify_deploy")
	case ControlCommandSyncPolicy:
		return json.Marshal("sync_policy")
	case ControlCommandPushNotice:
		return json.Marshal("push_notice")
	case ControlCommandStageUpdate:
		return json.Marshal("stage_update")
	default:
		return nil, fmt.Errorf("unknown control command: %d", cc)
	}
}

// UnmarshalJSON implements custom JSON unmarshaling for ControlCommand.
func (cc *ControlCommand) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	switch s {
	case "collect_diag":
		*cc = ControlCommandCollectDiag
	case "verify_deploy":
		*cc = ControlCommandVerifyDeploy
	case "sync_policy":
		*cc = ControlCommandSyncPolicy
	case "push_notice":
		*cc = ControlCommandPushNotice
	case "stage_update":
		*cc = ControlCommandStageUpdate
	default:
		return fmt.Errorf("unknown control command: %s", s)
	}

	return nil
}
