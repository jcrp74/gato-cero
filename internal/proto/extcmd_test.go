package proto

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// Cable de órdenes para la extensión: take_commands sin payload, respuesta "commands",
// y cmd_id opcional en command_result sin romper el formato anterior.
func TestExtCommandWire(t *testing.T) {
	t.Parallel()

	take := IpcRequestPayload{RequestType: IpcRequestNm, Payload: NmMessage{ExtensionID: "ext", ChromeProfile: "Default", Payload: NmPayloadTakeCommands}}
	b, err := json.Marshal(take)
	if err != nil {
		t.Fatalf("marshal take: %v", err)
	}
	if want := `{"type":"nm","payload":{"extension_id":"ext","chrome_profile":"Default","payload":{"event":"take_commands"}}}`; string(b) != want {
		t.Errorf("take_commands en cable =\n%s\nwant\n%s", b, want)
	}
	var takeBack IpcRequestPayload
	if err := json.Unmarshal(b, &takeBack); err != nil || !reflect.DeepEqual(takeBack, take) {
		t.Errorf("ida y vuelta take_commands: %+v err=%v", takeBack, err)
	}

	resp := IpcResponsePayload{Response: IpcResponseCommands, Payload: ExtCommandsPayload{Commands: []CommandV1{{Schema: CommandSchemaV1, CmdID: "cmd-1", Action: CommandActionFocusTab, AppID: "rappi"}}}}
	b, err = json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal commands: %v", err)
	}
	var respBack IpcResponsePayload
	if err := json.Unmarshal(b, &respBack); err != nil || !reflect.DeepEqual(respBack, resp) {
		t.Errorf("ida y vuelta commands: %+v err=%v (%s)", respBack, err, b)
	}

	// Formato anterior (sin cmd_id) sigue decodificando; con cmd_id se conserva.
	var old NmPayloadEnvelope
	if err := json.Unmarshal([]byte(`{"event":"command_result","payload":{"ok":true,"detail":"x"}}`), &old); err != nil {
		t.Fatalf("command_result sin cmd_id: %v", err)
	}
	if cr, ok := old.Payload.(CommandResultPayload); !ok || cr.CmdID != "" || !cr.Ok {
		t.Errorf("command_result sin cmd_id = %+v", old.Payload)
	}
	var withID NmPayloadEnvelope
	if err := json.Unmarshal([]byte(`{"event":"command_result","payload":{"cmd_id":"cmd-1","ok":false}}`), &withID); err != nil {
		t.Fatalf("command_result con cmd_id: %v", err)
	}
	if cr, ok := withID.Payload.(CommandResultPayload); !ok || cr.CmdID != "cmd-1" || cr.Ok {
		t.Errorf("command_result con cmd_id = %+v", withID.Payload)
	}
	// Sin cmd_id, el JSON emitido es idéntico al de antes (campo omitido).
	b, _ = json.Marshal(CommandResultPayload{Ok: true})
	if strings.Contains(string(b), "cmd_id") {
		t.Errorf("cmd_id vacío no debe emitirse: %s", b)
	}
}

func TestStoreControlCommandValidation(t *testing.T) {
	t.Parallel()
	truth := true
	falsity := false

	valid := CommandV1{
		Schema:            CommandSchemaV1,
		CmdID:             "cmd-1",
		Action:            CommandActionCloseStore,
		AppID:             "rappi",
		TriggeredByHuman:  &truth,
		ConfirmationNonce: "cf-1",
		TTLMs:             25_000,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("valid close_store rejected: %v", err)
	}

	cases := []struct {
		name string
		mod  func(c *CommandV1)
	}{
		{"missing_human", func(c *CommandV1) { c.TriggeredByHuman = nil }},
		{"false_human", func(c *CommandV1) { c.TriggeredByHuman = &falsity }},
		{"missing_nonce", func(c *CommandV1) { c.ConfirmationNonce = "" }},
		{"zero_ttl", func(c *CommandV1) { c.TTLMs = 0 }},
		{"excess_ttl", func(c *CommandV1) { c.TTLMs = 31_000 }},
		{"bad_app", func(c *CommandV1) { c.AppID = "alexa" }},
	}
	for _, tc := range cases {
		c := valid
		tc.mod(&c)
		if err := c.Validate(); err == nil {
			t.Errorf("%s: expected validation error", tc.name)
		}
	}
}
