package nmhost

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"io"
	"sync"
	"testing"
	"time"

	"gato-cero-go/internal/proto"
)

func writeNativeFrame(t *testing.T, w io.Writer, v any) {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal native frame: %v", err)
	}
	var hdr [4]byte
	binary.LittleEndian.PutUint32(hdr[:], uint32(len(b))) //nolint:gosec // prueba: mensajes cortos, nunca pasan de 4 GiB
	if _, err := w.Write(hdr[:]); err != nil {
		t.Fatalf("write frame hdr: %v", err)
	}
	if _, err := w.Write(b); err != nil {
		t.Fatalf("write frame body: %v", err)
	}
}

func readNativeFrame(t *testing.T, r io.Reader) map[string]any {
	t.Helper()
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		t.Fatalf("read frame hdr: %v", err)
	}
	n := binary.LittleEndian.Uint32(hdr[:])
	buf := make([]byte, n)
	if _, err := io.ReadFull(r, buf); err != nil {
		t.Fatalf("read frame body: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(buf, &m); err != nil {
		t.Fatalf("unmarshal frame %s: %v", buf, err)
	}
	return m
}

func TestTranslateChromeJSONPreservesPortInstanceIDAcrossPayloads(t *testing.T) {
	t.Parallel()

	hbRaw := []byte(`{
		"schema": "gato-heartbeat-v1",
		"ts": 1797290000000,
		"extension_id": "ext-1",
		"extension_version": "1.6.6",
		"profile_hint": "Default",
		"port_instance_id": "win-a",
		"apps": [{"app_id": "rappi", "enabled": true, "tab_open": true, "store_control_ready": true, "status": "ok"}]
	}`)
	reqs, err := TranslateChromeJSON(hbRaw, "ext-1", "Default")
	if err != nil {
		t.Fatalf("TranslateChromeJSON heartbeat: %v", err)
	}
	if len(reqs) == 0 {
		t.Fatal("expected at least 1 IPC request from heartbeat")
	}
	hbMsg, ok := reqs[0].Payload.(proto.NmMessage)
	if !ok {
		t.Fatalf("unexpected payload type %T", reqs[0].Payload)
	}
	if hbMsg.PortInstanceID != "win-a" {
		t.Fatalf("PortInstanceID = %q, want win-a", hbMsg.PortInstanceID)
	}
	if hbMsg.Heartbeat == nil || len(hbMsg.Heartbeat.StoreControlReadyApps) != 1 || hbMsg.Heartbeat.StoreControlReadyApps[0] != "rappi" {
		t.Fatalf("StoreControlReadyApps = %#v", hbMsg.Heartbeat)
	}

	for _, tc := range []struct {
		name string
		raw  string
	}{
		{"auth_wall", `{"extension_id":"ext-1","chrome_profile":"Default","port_instance_id":"win-b","payload":{"event":"auth_wall","payload":{"app_id":"rappi"}}}`},
		{"tab_orphaned", `{"extension_id":"ext-1","chrome_profile":"Default","port_instance_id":"win-b","payload":{"event":"tab_orphaned","payload":{"app_id":"rappi"}}}`},
		{"capture_rot", `{"extension_id":"ext-1","chrome_profile":"Default","port_instance_id":"win-b","payload":{"event":"capture_rot","payload":{"app_id":"rappi","url_path":"/orders","capture_shape":{}}}}`},
		{"app_read", `{"extension_id":"ext-1","chrome_profile":"Default","port_instance_id":"win-b","payload":{"event":"app_read","payload":{"app_id":"rappi"}}}`},
	} {
		out, err := TranslateChromeJSON([]byte(tc.raw), "ext-1", "Default")
		if err != nil {
			t.Fatalf("%s TranslateChromeJSON: %v", tc.name, err)
		}
		if len(out) != 1 {
			t.Fatalf("%s len=%d, want 1", tc.name, len(out))
		}
		msg, ok := out[0].Payload.(proto.NmMessage)
		if !ok {
			t.Fatalf("%s unexpected payload %T", tc.name, out[0].Payload)
		}
		if msg.PortInstanceID != "win-b" {
			t.Fatalf("%s PortInstanceID=%q, want win-b", tc.name, msg.PortInstanceID)
		}
	}
}

func TestRunStdioBridgePropagatesPortInstanceIDAndCommandResult(t *testing.T) {
	t.Parallel()

	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	deadline := time.AfterFunc(3*time.Second, func() {
		_ = inW.Close()
		_ = outR.Close()
	})
	t.Cleanup(func() {
		deadline.Stop()
		_ = inW.Close()
		_ = outR.Close()
	})

	human := true
	queued := []proto.CommandV1{{
		Schema:            proto.CommandSchemaV1,
		CmdID:             "cmd-close-7",
		Action:            proto.CommandActionCloseStore,
		AppID:             "rappi",
		TriggeredByHuman:  &human,
		ConfirmationNonce: "nonce-7",
		SentAtMs:          1_700_000_000_000,
		ExpiresAtMs:       1_700_000_025_000,
		TTLMs:             25_000,
		Params:            &proto.CommandParams{Duration: "rest_of_day"},
	}}

	var (
		mu               sync.Mutex
		takePortID       string
		gotCommandResult *proto.CommandResultPayload
		servedOnce       bool
	)
	forward := func(req proto.IpcRequestPayload) proto.IpcResponsePayload {
		msg, ok := req.Payload.(proto.NmMessage)
		if !ok {
			return proto.IpcResponsePayload{Response: proto.IpcResponseOk}
		}
		switch msg.Payload {
		case proto.NmPayloadTakeCommands:
			mu.Lock()
			takePortID = msg.PortInstanceID
			var cmds []proto.CommandV1
			if !servedOnce {
				servedOnce = true
				cmds = queued
			}
			mu.Unlock()
			return proto.IpcResponsePayload{
				Response: proto.IpcResponseCommands,
				Payload:  proto.ExtCommandsPayload{Commands: cmds},
			}
		case proto.NmPayloadCommandResult:
			mu.Lock()
			gotCommandResult = msg.CommandResult
			mu.Unlock()
			return proto.IpcResponsePayload{Response: proto.IpcResponseAck, Payload: proto.AckPayload{Message: "ok"}}
		default:
			return proto.IpcResponsePayload{Response: proto.IpcResponseAck, Payload: proto.AckPayload{Message: "ok"}}
		}
	}

	bridgeDone := make(chan error, 1)
	go func() {
		_, err := RunStdioBridgeWithOptions(inR, outW, "ext-1", "Default", forward, BridgeOptions{
			CommandPollInterval: 10 * time.Millisecond,
		})
		_ = outW.Close()
		bridgeDone <- err
	}()

	writeNativeFrame(t, inW, map[string]any{
		"schema":                   "gato-heartbeat-v1",
		"ts":                       1797290000000,
		"extension_id":             "ext-1",
		"extension_version":        "1.6.6",
		"profile_hint":             "Default",
		"port_instance_id":         "win-7",
		"store_control_ready_apps": []string{"rappi"},
		"apps":                     []map[string]any{{"app_id": "rappi", "status": "ok"}},
	})

	hbAck := readNativeFrame(t, outR) // heartbeat ack
	if hbAck["type"] != "ack" {
		t.Fatalf("unexpected heartbeat response frame: %#v", hbAck)
	}
	cmdFrame := readNativeFrame(t, outR)
	if cmdFrame["schema"] != proto.CommandSchemaV1 || cmdFrame["cmd_id"] != "cmd-close-7" || cmdFrame["action"] != proto.CommandActionCloseStore {
		t.Fatalf("unexpected command frame: %#v", cmdFrame)
	}

	writeNativeFrame(t, inW, map[string]any{
		"extension_id":     "ext-1",
		"chrome_profile":   "Default",
		"port_instance_id": "win-7",
		"payload": map[string]any{
			"event": "command_result",
			"payload": map[string]any{
				"cmd_id":               "cmd-close-7",
				"ok":                   true,
				"store_state":          "closed",
				"verified_from_portal": true,
				"reopens_at":           "2026-12-15T06:00:00-05:00",
				"latency_ms":           120,
			},
		},
	})
	cmdResAck := readNativeFrame(t, outR) // command_result ack
	if cmdResAck["type"] != "ack" {
		t.Fatalf("unexpected command_result response frame: %#v", cmdResAck)
	}
	_ = inW.Close()

	var drain bytes.Buffer
	_, _ = io.Copy(&drain, outR)

	select {
	case err := <-bridgeDone:
		if err != nil {
			t.Fatalf("RunStdioBridgeWithOptions returned error: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for RunStdioBridgeWithOptions exit")
	}

	mu.Lock()
	defer mu.Unlock()
	if takePortID != "win-7" {
		t.Fatalf("NmPayloadTakeCommands PortInstanceID = %q, want win-7", takePortID)
	}
	if gotCommandResult == nil || gotCommandResult.CmdID != "cmd-close-7" || !gotCommandResult.VerifiedFromPortal || gotCommandResult.StoreState != "closed" {
		t.Fatalf("unexpected CommandResult forwarded: %#v", gotCommandResult)
	}
}
