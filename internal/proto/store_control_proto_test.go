package proto

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRemotePolicyAllowStoreControlJSONRoundTrip(t *testing.T) {
	t.Parallel()

	def := DefaultRemotePolicy()
	if def.AllowStoreControl {
		t.Fatal("DefaultRemotePolicy must keep AllowStoreControl=false by default")
	}

	rawOff, err := json.Marshal(def)
	if err != nil {
		t.Fatalf("Marshal off: %v", err)
	}
	var gotOff RemotePolicy
	if err := json.Unmarshal(rawOff, &gotOff); err != nil {
		t.Fatalf("Unmarshal off: %v", err)
	}
	if gotOff.AllowStoreControl {
		t.Fatal("expected AllowStoreControl=false when omitted in JSON")
	}

	def.AllowStoreControl = true
	rawOn, err := json.Marshal(def)
	if err != nil {
		t.Fatalf("Marshal on: %v", err)
	}
	if !strings.Contains(string(rawOn), `"allow_store_control":true`) {
		t.Fatalf("expected allow_store_control:true in JSON, got %s", rawOn)
	}
	var gotOn RemotePolicy
	if err := json.Unmarshal(rawOn, &gotOn); err != nil {
		t.Fatalf("Unmarshal on: %v", err)
	}
	if !gotOn.AllowStoreControl {
		t.Fatal("RemotePolicy.UnmarshalJSON dropped AllowStoreControl=true")
	}
}

func TestNmMessagePortInstanceIDJSONRoundTrip(t *testing.T) {
	t.Parallel()

	withPort := NmMessage{
		ExtensionID:    "ext-demo",
		ChromeProfile:  "Default",
		PortInstanceID: "win-42",
		Payload:        NmPayloadHeartbeat,
		Heartbeat: &HeartbeatPayload{
			ChromeRunning:    true,
			ExtensionVersion: "1.6.6",
		},
	}
	bWith, err := json.Marshal(withPort)
	if err != nil {
		t.Fatalf("Marshal withPort: %v", err)
	}
	if !strings.Contains(string(bWith), `"port_instance_id":"win-42"`) {
		t.Fatalf("expected port_instance_id in JSON, got %s", bWith)
	}
	var decodedWith NmMessage
	if err := json.Unmarshal(bWith, &decodedWith); err != nil {
		t.Fatalf("Unmarshal withPort: %v", err)
	}
	if decodedWith.PortInstanceID != "win-42" {
		t.Fatalf("PortInstanceID = %q, want win-42", decodedWith.PortInstanceID)
	}

	withoutPort := NmMessage{
		ExtensionID:   "ext-demo",
		ChromeProfile: "Default",
		Payload:       NmPayloadTakeCommands,
	}
	bWithout, err := json.Marshal(withoutPort)
	if err != nil {
		t.Fatalf("Marshal withoutPort: %v", err)
	}
	if strings.Contains(string(bWithout), "port_instance_id") {
		t.Fatalf("expected port_instance_id omitted when empty, got %s", bWithout)
	}
}

func TestCommandV1ValidateReadStoreStatusAndWindowTTL(t *testing.T) {
	t.Parallel()

	readOk := CommandV1{
		Schema:      CommandSchemaV1,
		CmdID:       "cmd-read-1",
		Action:      CommandActionReadStoreStatus,
		AppID:       "rappi",
		SentAtMs:    1_700_000_000_000,
		ExpiresAtMs: 1_700_000_025_000,
	}
	if err := readOk.Validate(); err != nil {
		t.Fatalf("expected read_store_status for rappi to validate, got %v", err)
	}

	readBadApp := readOk
	readBadApp.AppID = "indrive"
	if err := readBadApp.Validate(); err == nil {
		t.Fatal("expected read_store_status for indrive to fail validation")
	}

	human := true
	expiredWindow := CommandV1{
		Schema:            CommandSchemaV1,
		CmdID:             "cmd-close-1",
		Action:            CommandActionCloseStore,
		AppID:             "pedidosya",
		TriggeredByHuman:  &human,
		ConfirmationNonce: "nonce-1",
		SentAtMs:          1_700_000_000_000,
		ExpiresAtMs:       1_700_000_031_000,
		TTLMs:             25_000,
		Params:            &CommandParams{Duration: "rest_of_day"},
	}
	if err := expiredWindow.Validate(); err == nil {
		t.Fatal("expected ExpiresAtMs - SentAtMs > 30s to fail validation")
	}

	expiredWindow.ExpiresAtMs = 1_700_000_025_000
	if err := expiredWindow.Validate(); err != nil {
		t.Fatalf("expected 25s window to validate, got %v", err)
	}
}
