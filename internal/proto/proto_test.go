package proto

import (
	"encoding/json"
	"reflect"
	"testing"
	// No external imports allowed per pilot1 rules
)

func TestC9NmMessageOriginValidation(t *testing.T) {
	t.Parallel()

	policy := RemotePolicy{
		AllowedExtensionIDs:   []string{"abcdefghijklmnopabcdefghijklmnop"},
		AllowedChromeProfiles: []string{"Ejemplo-Caja-1"},
	}

	okMsg := NmMessage{
		ExtensionID:   "abcdefghijklmnopabcdefghijklmnop",
		ChromeProfile: "Ejemplo-Caja-1",
		Payload:       NmPayloadHeartbeat,
		Heartbeat: &HeartbeatPayload{
			ChromeRunning:    true,
			ExtensionVersion: "1.4.5",
			PingMs:           new(uint32),
			WorkerAsleep:     false,
		},
	}

	if err := okMsg.ValidateOrigin(&policy); err != nil {
		t.Errorf("Expected valid origin, got error: %v", err)
	}

	badExt := NmMessage{
		ExtensionID:   "rogue-ext",
		ChromeProfile: okMsg.ChromeProfile,
		Payload:       NmPayloadHeartbeat,
		Heartbeat:     okMsg.Heartbeat,
	}

	if err := badExt.ValidateOrigin(&policy); err == nil {
		t.Error("Expected error for unauthorized extension, got none")
	} else if err.Error() != "C9 violation: unauthorized extension_id 'rogue-ext'" {
		t.Errorf("Expected UnauthorizedExtension error, got: %v", err)
	}

	badProf := NmMessage{
		ExtensionID:   okMsg.ExtensionID,
		ChromeProfile: "OtraEmpresa",
		Payload:       NmPayloadHeartbeat,
		Heartbeat:     okMsg.Heartbeat,
	}

	if err := badProf.ValidateOrigin(&policy); err == nil {
		t.Error("Expected error for unauthorized profile, got none")
	} else if err.Error() != "C9 violation: unauthorized chrome_profile 'OtraEmpresa'" {
		t.Errorf("Expected UnauthorizedProfile error, got: %v", err)
	}
}

func TestIpcRequestAndResponseRoundTrip(t *testing.T) {
	t.Parallel()

	note := "No suenan pedidos"
	comment := "Ya volvió a sonar"
	issueID := uint64(42)

	requests := []IpcRequestPayload{
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{Action: CaraCommandGetSnapshot}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action:  CaraCommandFocusExistingTab,
			Payload: CaraFocusExistingTabPayload{AppID: "pedidosya"},
		}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action:  CaraCommandSnoozeNeedsHuman,
			Payload: SnoozeNeedsHumanPayload{DurationSec: 900},
		}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action:  CaraCommandToggleStoreClosedToday,
			Payload: true,
		}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action:  CaraCommandSetPresenceMode,
			Payload: PresenceModeDesktopMascot,
		}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action:  CaraCommandUpdatePreferences,
			Payload: DefaultUserPreferences(),
		}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action:  CaraCommandToggleAppDisabledToday,
			Payload: ToggleAppDisabledTodayPayload{AppID: "rappi", Disabled: true},
		}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action: CaraCommandSubmitUserReport,
			Payload: SubmitUserReportPayload{
				Chip:            UserReportChipNoOrders,
				AppID:           "pedidosya",
				Note:            &note,
				SimulateOffline: false,
			},
		}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action: CaraCommandFeedbackFish,
			Payload: FeedbackFishPayload{
				NoticeID: "notice-01",
				IssueID:  &issueID,
				Helpful:  true,
				Comment:  &comment,
			},
		}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action:  CaraCommandDismissNotice,
			Payload: DismissNoticePayload{NoticeID: "notice-01"},
		}},
		{RequestType: IpcRequestCara, Payload: CaraCommandPayload{
			Action:  CaraCommandTriggerDemoScene,
			Payload: DemoSceneCaptureRot,
		}},
		{RequestType: IpcRequestNm, Payload: NmMessage{
			ExtensionID:   "ext-1",
			ChromeProfile: "Default",
			Payload:       NmPayloadCaptureRot,
			CaptureRot: &CaptureRotPayload{
				AppID:            "pedidosya",
				URLPath:          "/orders",
				CaptureShape:     json.RawMessage(`{"orders":[]}`),
				ExtensionVersion: "1.4.5",
			},
		}},
		{RequestType: IpcRequestSim, Payload: SimCommandPayload{
			Command: SimCommandRunScene,
			Payload: DemoSceneAuthWall,
		}},
		{RequestType: IpcRequestAdmin, Payload: ControlCommandPayload{
			Command: ControlCommandCollectDiag,
		}},
	}

	// Verificar compatibilidad exacta de cable con serde Rust para SubmitUserReport.
	rustWire := `{"type":"cara","payload":{"action":"submit_user_report","payload":{"chip":"no_orders","app_id":"pedidosya","note":"No suenan pedidos"}}}`
	var fromRust IpcRequestPayload
	if err := json.Unmarshal([]byte(rustWire), &fromRust); err != nil {
		t.Fatalf("Failed to decode Rust wire JSON: %v", err)
	}
	caraCmd, ok := fromRust.Payload.(CaraCommandPayload)
	if !ok || caraCmd.Action != CaraCommandSubmitUserReport {
		t.Fatalf("Unexpected decoded CaraCommandPayload: %+v", fromRust.Payload)
	}
	reportPayload, ok := caraCmd.Payload.(SubmitUserReportPayload)
	if !ok || reportPayload.AppID != "pedidosya" || reportPayload.Chip != UserReportChipNoOrders || reportPayload.Note == nil || *reportPayload.Note != note {
		t.Fatalf("SubmitUserReportPayload lost fidelity: %+v", caraCmd.Payload)
	}

	for _, req := range requests {
		s, err := json.Marshal(req)
		if err != nil {
			t.Fatalf("Failed to serialize IpcRequest: %v", err)
		}
		var d IpcRequestPayload
		err = json.Unmarshal(s, &d)
		if err != nil {
			t.Fatalf("Failed to deserialize IpcRequest: %v", err)
		}
		if !reflect.DeepEqual(d, req) {
			t.Errorf("Round-trip failed for request: got %+v, want %+v", d, req)
		}
	}

	snap := CoreSnapshot{
		NodeID:       DefaultNodeID,
		AgentVersion: DefaultAgentVersion,
		GlobalState:  AgentStateHealthy,
		VisualState:  VisualStateHealthy,
		HeadlineEs:   "Todo al día",
		DetailEs:     "PedidosYa y Rappi leyendo normal.",
		Apps: []AppView{{
			AppID:             "pedidosya",
			DisplayName:       "PedidosYa",
			State:             AgentStateHealthy,
			LastReadAgeSec:    18,
			Capture:           CaptureStatusOk,
			DisabledToday:     false,
			PortalStoreClosed: false,
			TabID:             new(uint32),
			StatusEs:          "Leyendo normal (hace 18 s)",
		}},
		Layers:                 TelemetryLayers{OsOnline: true, ChromeRunning: true, ExtensionPingMs: new(uint32)},
		QueuedEvents:           0,
		LastSyncAgeSec:         new(uint64),
		PortalNavigationsCount: 0,
		ActiveNotice:           nil,
		ActiveIssue:            nil,
		RecentSent:             []SentHistoryItem{},
		Prefs:                  DefaultUserPreferences(),
		PeakHoursActive:        false,
		CorePid:                4242,
		UptimeSec:              120,
		SimTabs: []SimTab{{
			TabID:    101,
			AppID:    "pedidosya",
			Title:    "PedidosYa Partner",
			URLPath:  "/orders",
			Focused:  false,
			AuthWall: false,
		}},
		LastFocusToast: nil,
	}

	responses := []IpcResponsePayload{
		{Response: IpcResponseOk, Payload: nil},
		{Response: IpcResponseSnapshot, Payload: snap},
		{Response: IpcResponseAck, Payload: nil},
		{Response: IpcResponseError, Payload: nil},
	}

	for _, resp := range responses {
		s, err := json.Marshal(resp)
		if err != nil {
			t.Fatalf("Failed to serialize IpcResponse: %v", err)
		}
		var d IpcResponsePayload
		err = json.Unmarshal(s, &d)
		if err != nil {
			t.Fatalf("Failed to deserialize IpcResponse: %v", err)
		}
		if !reflect.DeepEqual(d, resp) {
			t.Errorf("Round-trip failed for response: got %+v, want %+v", d, resp)
		}
	}
}

func TestTelemetryEventV11RoundTrip(t *testing.T) {
	t.Parallel()

	apps := make(map[string]AppTelemetry)
	apps["pedidosya"] = AppTelemetry{
		State:          AgentStateHunting,
		LastReadAgeSec: 240,
		Capture:        CaptureStatusRot,
	}
	apps["rappi"] = AppTelemetry{
		State:          AgentStateHealthy,
		LastReadAgeSec: 95,
		Capture:        CaptureStatusOk,
	}

	captureShape := json.RawMessage(`{"orders":[{"id":"string","status":"string","total":"number"}]}`)

	ev := TelemetryEvent{
		SchemaVersion: TelemetrySchemaVersion,
		EventID:       "01JDX000000000000000000001",
		Seq:           1842,
		NodeID:        "estacion-demo-1",
		AgentVersion:  "0.1.0",
		Timestamp:     "2026-11-22T15:30:00Z",
		State:         AgentStateHunting,
		Source:        EventSourceProactiveWatchdog,
		Layers:        TelemetryLayers{OsOnline: true, ChromeRunning: true, ExtensionPingMs: new(uint32)},
		Apps:          apps,
		Incident: &IncidentPayload{
			Code:             IncidentCodeCaptureRot,
			App:              "pedidosya",
			ExtensionVersion: new(string),
			UserNote:         nil,
			URLPath:          new(string),
			CaptureShape:     &captureShape,
		},
		TelemetryWindowSec: 60,
	}

	raw, err := json.Marshal(ev)
	if err != nil {
		t.Fatalf("Failed to serialize TelemetryEvent: %v", err)
	}

	if !json.Valid(raw) {
		t.Error("Serialized TelemetryEvent is not valid JSON")
	}

	var decoded TelemetryEvent
	err = json.Unmarshal(raw, &decoded)
	if err != nil {
		t.Fatalf("Failed to deserialize TelemetryEvent: %v", err)
	}

	if !reflect.DeepEqual(decoded, ev) {
		t.Errorf("Round-trip failed for TelemetryEvent: got %+v, want %+v", decoded, ev)
	}
}

func TestExtensionCommandFromJSONValidated(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		json        string
		expectError bool
	}{
		{
			name: "valid ping",
			json: `{"cmd":"ping"}`,
		},
		{
			name: "valid collect_diag",
			json: `{"cmd":"collect_diag"}`,
		},
		{
			name: "valid focus_existing_tab with human trigger",
			json: `{"cmd":"focus_existing_tab","payload":{"tab_id":42,"triggered_by_human":true}}`,
		},
		{
			name:        "invalid focus_existing_tab without human trigger",
			json:        `{"cmd":"focus_existing_tab","payload":{"tab_id":42,"triggered_by_human":false}}`,
			expectError: true,
		},
		{
			name:        "invalid command",
			json:        `{"cmd":"open_url","payload":{"url":"https://pedidosya.com"}}`,
			expectError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ExtensionCommandFromJSONValidated(tc.json)
			if tc.expectError && err == nil {
				t.Error("Expected error but got none")
			}
			if !tc.expectError && err != nil {
				t.Errorf("Unexpected error: %v", err)
			}
		})
	}
}

func TestControlCommandRoundTripAllVariants(t *testing.T) {
	t.Parallel()

	commands := []ControlCommandPayload{
		{Command: ControlCommandCollectDiag, Payload: nil},
		{Command: ControlCommandVerifyDeploy, Payload: VerifyDeployPayload{
			IssueID:    42,
			SummaryEs:  "Ya arreglamos la lectura de PedidosYa.",
			GuideSteps: []string{"Revisa tus pedidos nuevos"},
		}},
		{Command: ControlCommandSyncPolicy, Payload: RemotePolicy{}},
		{Command: ControlCommandPushNotice, Payload: PushNoticePayload{
			NoticeID:   "notice-01",
			IssueID:    new(uint64),
			Title:      "PedidosYa actualizado",
			BodyEs:     "Todo vuelve a entrar normal.",
			Kind:       NoticeKindFishDelivered,
			GuideSteps: []string{},
		}},
		{Command: ControlCommandStageUpdate, Payload: StageUpdatePayload{
			Version:          "0.2.0",
			URL:              "https://updates.example.com/gato-cero-0.2.0.bin",
			Sha256:           "e3b0c44298fc1c149afbf4c8996fb924",
			SignatureEd25519: "sig_deadbeef",
		}},
	}

	for _, cmd := range commands {
		jsonStr, err := json.Marshal(cmd)
		if err != nil {
			t.Fatalf("Failed to serialize ControlCommand: %v", err)
		}
		var parsed ControlCommandPayload
		err = json.Unmarshal(jsonStr, &parsed)
		if err != nil {
			t.Fatalf("Failed to deserialize ControlCommand: %v", err)
		}
		if !reflect.DeepEqual(parsed, cmd) {
			t.Errorf("Round-trip failed for ControlCommand: got %+v, want %+v", parsed, cmd)
		}
	}
}

func TestC3RejectsNonHumanFocusTab(t *testing.T) {
	t.Parallel()

	// Test the validation function directly
	jsonStr := `{"cmd":"focus_existing_tab","payload":{"tab_id":42,"triggered_by_human":false}}`
	_, err := ExtensionCommandFromJSONValidated(jsonStr)
	if err == nil {
		t.Error("Expected error for non-human focus tab")
	} else if err.Error() != "C3 violation: FocusExistingTab requires triggered_by_human == true" {
		t.Errorf("Expected HumanTriggerRequired error, got: %v", err)
	}

	// Test valid command creation
	jsonStr = `{"cmd":"focus_existing_tab","payload":{"tab_id":42,"triggered_by_human":true}}`
	cmd, err := ExtensionCommandFromJSONValidated(jsonStr)
	if err != nil {
		t.Fatalf("Unexpected error creating valid command: %v", err)
	}
	if cmd.Command != ExtensionCommandFocusExistingTab {
		t.Errorf("Expected FocusExistingTab command, got: %v", cmd.Command)
	}

	// Test forbidden command
	forbidden := `{"cmd":"open_url","payload":{"url":"https://pedidosya.com"}}`
	_, err = ExtensionCommandFromJSONValidated(forbidden)
	if err == nil {
		t.Error("Expected error for forbidden command")
	}
}
