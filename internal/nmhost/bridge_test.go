package nmhost

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"testing"
	"time"

	"gato-cero-go/internal/proto"
)

func TestWriteFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		payload []byte
		wantErr bool
	}{
		{"empty", []byte{}, true},
		{"small", []byte("hello"), false},
		{"1MiB", make([]byte, MaxNMMessageBytes), false},
		{"1MiB+1", make([]byte, MaxNMMessageBytes+1), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			err := WriteFrame(&buf, tt.payload)
			if (err != nil) != tt.wantErr {
				t.Errorf("WriteFrame() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestReadFrame(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		data    []byte
		wantErr bool
	}{
		{"clean EOF", []byte{}, true},
		{"truncated header", []byte{0x01}, true},
		{"zero length", []byte{0x00, 0x00, 0x00, 0x00}, true},
		{"small payload", []byte{0x05, 0x00, 0x00, 0x00, 'h', 'e', 'l', 'l', 'o'}, false},
		{"1MiB payload", append([]byte{0x00, 0x00, 0x10, 0x00}, make([]byte, MaxNMMessageBytes)...), false},
		{"1MiB+1 payload", append([]byte{0x01, 0x00, 0x10, 0x00}, make([]byte, MaxNMMessageBytes+1)...), true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := bytes.NewReader(tt.data)
			got, err := ReadFrame(r)
			if (err != nil) != tt.wantErr {
				t.Errorf("ReadFrame() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if !tt.wantErr && !bytes.Equal(got, tt.data[4:]) {
				t.Errorf("ReadFrame() = %v, want %v", got, tt.data[4:])
			}
		})
	}
}

func TestWriteReadRoundTrip(t *testing.T) {
	t.Parallel()

	payload := []byte("test payload")
	var buf bytes.Buffer
	if err := WriteFrame(&buf, payload); err != nil {
		t.Fatalf("WriteFrame() error = %v", err)
	}

	r := bytes.NewReader(buf.Bytes())
	got, err := ReadFrame(r)
	if err != nil {
		t.Fatalf("ReadFrame() error = %v", err)
	}
	if !bytes.Equal(got, payload) {
		t.Errorf("round-trip failed: got %v, want %v", got, payload)
	}
}

func TestParseChromeOriginArg(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		arg    string
		wantID string
		wantOk bool
	}{
		{"valid", "chrome-extension://abcdefghijklmnopabcdefghijklmnop/", "abcdefghijklmnopabcdefghijklmnop", true},
		{"trailing slash", "chrome-extension://abcdefghijklmnopabcdefghijklmnop", "abcdefghijklmnopabcdefghijklmnop", true},
		{"invalid prefix", "chrome-extension://", "", false},
		{"empty", "", "", false},
		{"whitespace", "  chrome-extension://abcdefghijklmnopabcdefghijklmnop/  ", "abcdefghijklmnopabcdefghijklmnop", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gotID, gotOk := ParseChromeOriginArg(tt.arg)
			if gotID != tt.wantID || gotOk != tt.wantOk {
				t.Errorf("ParseChromeOriginArg() = (%v, %v), want (%v, %v)", gotID, gotOk, tt.wantID, tt.wantOk)
			}
		})
	}
}

func TestTranslateChromeJSON(t *testing.T) {
	t.Parallel()

	// Heartbeat real gato-heartbeat-v1
	heartbeatJSON := []byte(`{
		"schema": "gato-heartbeat-v1",
		"ts": 1732627200000,
		"extension_id": "ext123",
		"extension_version": "1.0.0",
		"profile_hint": "Default",
		"apps": [
			{"app_id": "pedidosya", "enabled": true, "status": "ok", "last_ok_ts": 1732627200000, "tab_open": true, "needs_login": false, "error_code": "", "selector_version": "v1", "detail": ""},
			{"app_id": "rappi", "enabled": true, "status": "auth_wall", "last_ok_ts": 0, "tab_open": true, "needs_login": true, "error_code": "401", "selector_version": "v1", "detail": ""},
			{"app_id": "indriver", "enabled": false, "status": "stub", "last_ok_ts": 0, "tab_open": false, "needs_login": false, "error_code": "", "selector_version": "", "detail": ""},
			{"app_id": "alexa", "enabled": true, "status": "ok", "last_ok_ts": 1732627200000, "tab_open": true, "needs_login": false, "error_code": "", "selector_version": "v1", "detail": ""}
		]
	}`)

	got, err := TranslateChromeJSON(heartbeatJSON, "default_ext", "default_profile")
	if err != nil {
		t.Fatalf("TranslateChromeJSON() error = %v", err)
	}

	if len(got) != 4 {
		t.Fatalf("TranslateChromeJSON() returned %d requests, want 4", len(got))
	}

	// Verificar Heartbeat
	if got[0].RequestType != proto.IpcRequestNm {
		t.Errorf("first request type = %v, want %v", got[0].RequestType, proto.IpcRequestNm)
	}
	nmMsg, ok := got[0].Payload.(proto.NmMessage)
	if !ok {
		t.Fatalf("first request payload not NmMessage")
	}
	if nmMsg.Payload != proto.NmPayloadHeartbeat {
		t.Errorf("first request payload event = %v, want %v", nmMsg.Payload, proto.NmPayloadHeartbeat)
	}
	if nmMsg.ExtensionID != "ext123" {
		t.Errorf("first request extension_id = %v, want ext123", nmMsg.ExtensionID)
	}
	if nmMsg.ChromeProfile != "Default" {
		t.Errorf("first request chrome_profile = %v, want Default", nmMsg.ChromeProfile)
	}

	// Verificar AppRead (pedidosya)
	if got[1].RequestType != proto.IpcRequestNm {
		t.Errorf("second request type = %v, want %v", got[1].RequestType, proto.IpcRequestNm)
	}
	nmMsg2, ok := got[1].Payload.(proto.NmMessage)
	if !ok {
		t.Fatalf("second request payload not NmMessage")
	}
	if nmMsg2.Payload != proto.NmPayloadAppRead {
		t.Errorf("second request payload event = %v, want %v", nmMsg2.Payload, proto.NmPayloadAppRead)
	}
	appRead := nmMsg2.AppRead
	if appRead == nil {
		t.Fatalf("second request AppRead payload is nil")
	}
	if appRead.AppID != "pedidosya" {
		t.Errorf("second request app_id = %v, want pedidosya", appRead.AppID)
	}

	// Verificar AuthWall (rappi)
	if got[2].RequestType != proto.IpcRequestNm {
		t.Errorf("third request type = %v, want %v", got[2].RequestType, proto.IpcRequestNm)
	}
	nmMsg3, ok := got[2].Payload.(proto.NmMessage)
	if !ok {
		t.Fatalf("third request payload not NmMessage")
	}
	if nmMsg3.Payload != proto.NmPayloadAuthWall {
		t.Errorf("third request payload event = %v, want %v", nmMsg3.Payload, proto.NmPayloadAuthWall)
	}
	authWall := nmMsg3.AuthWall
	if authWall == nil {
		t.Fatalf("third request AuthWall payload is nil")
	}
	if authWall.AppID != "rappi" {
		t.Errorf("third request app_id = %v, want rappi", authWall.AppID)
	}

	// Verificar AppRead para alexa (posición 3)
	if got[3].RequestType != proto.IpcRequestNm {
		t.Errorf("fourth request type = %v, want %v", got[3].RequestType, proto.IpcRequestNm)
	}
	nmMsg4, ok := got[3].Payload.(proto.NmMessage)
	if !ok {
		t.Fatalf("fourth request payload not NmMessage")
	}
	if nmMsg4.Payload != proto.NmPayloadAppRead {
		t.Errorf("fourth request payload event = %v, want %v", nmMsg4.Payload, proto.NmPayloadAppRead)
	}
	appReadAlexa := nmMsg4.AppRead
	if appReadAlexa == nil {
		t.Fatalf("fourth request AppRead payload is nil")
	}
	if appReadAlexa.AppID != "alexa" {
		t.Errorf("fourth request app_id = %v, want alexa", appReadAlexa.AppID)
	}
}

func TestRunStdioBridge(t *testing.T) {
	t.Parallel()

	// Simular un sobre NmPayload
	nmPayloadJSON := []byte(`{"event":"heartbeat","payload":{"chrome_running":true,"extension_version":"1.0.0"}}`)

	// Buffer para simular stdio
	var inBuf, outBuf bytes.Buffer

	// Escribir frame de entrada
	if err := WriteFrame(&inBuf, nmPayloadJSON); err != nil {
		t.Fatalf("WriteFrame() error = %v", err)
	}

	// Función forward de prueba
	forward := func(_ proto.IpcRequestPayload) proto.IpcResponsePayload {
		return proto.IpcResponsePayload{
			Response: proto.IpcResponseAck,
			Payload:  proto.AckPayload{Message: "ok"},
		}
	}

	// Ejecutar puente
	processed, err := RunStdioBridge(&inBuf, &outBuf, "default_ext", "default_profile", forward)
	if err != nil {
		t.Fatalf("RunStdioBridge() error = %v", err)
	}
	if processed != 1 {
		t.Errorf("RunStdioBridge() processed = %d, want 1", processed)
	}

	// Leer respuesta
	respFrame, err := ReadFrame(&outBuf)
	if err != nil {
		t.Fatalf("ReadFrame() error = %v", err)
	}

	var resp proto.IpcResponsePayload
	if err := json.Unmarshal(respFrame, &resp); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if resp.Response != proto.IpcResponseAck {
		t.Errorf("response type = %v, want %v", resp.Response, proto.IpcResponseAck)
	}
}

func TestTranslateChromeJSON_NmPayloadEnvelope(t *testing.T) {
	t.Parallel()

	// NmPayloadEnvelope sin extension_id ni chrome_profile
	nmEnvelopeJSON := []byte(`{"event":"heartbeat","payload":{"chrome_running":true,"extension_version":"1.0.0"}}`)

	got, err := TranslateChromeJSON(nmEnvelopeJSON, "default_ext", "default_profile")
	if err != nil {
		t.Fatalf("TranslateChromeJSON() error = %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("TranslateChromeJSON() returned %d requests, want 1", len(got))
	}

	nmMsg, ok := got[0].Payload.(proto.NmMessage)
	if !ok {
		t.Fatalf("request payload not NmMessage")
	}
	if nmMsg.ExtensionID != "default_ext" {
		t.Errorf("extension_id = %v, want default_ext", nmMsg.ExtensionID)
	}
	if nmMsg.ChromeProfile != "default_profile" {
		t.Errorf("chrome_profile = %v, want default_profile", nmMsg.ChromeProfile)
	}
	if nmMsg.Payload != proto.NmPayloadHeartbeat {
		t.Errorf("payload event = %v, want %v", nmMsg.Payload, proto.NmPayloadHeartbeat)
	}
}

func TestTranslateChromeJSON_NmMessage(t *testing.T) {
	t.Parallel()

	// NmMessage completo
	nmMessageJSON := []byte(`{"extension_id":"ext123","chrome_profile":"Profile1","payload":{"event":"heartbeat","payload":{"chrome_running":true,"extension_version":"1.0.0"}}}`)

	got, err := TranslateChromeJSON(nmMessageJSON, "default_ext", "default_profile")
	if err != nil {
		t.Fatalf("TranslateChromeJSON() error = %v", err)
	}

	if len(got) != 1 {
		t.Fatalf("TranslateChromeJSON() returned %d requests, want 1", len(got))
	}

	nmMsg, ok := got[0].Payload.(proto.NmMessage)
	if !ok {
		t.Fatalf("request payload not NmMessage")
	}
	if nmMsg.ExtensionID != "ext123" {
		t.Errorf("extension_id = %v, want ext123", nmMsg.ExtensionID)
	}
	if nmMsg.ChromeProfile != "Profile1" {
		t.Errorf("chrome_profile = %v, want Profile1", nmMsg.ChromeProfile)
	}
	if nmMsg.Payload != proto.NmPayloadHeartbeat {
		t.Errorf("payload event = %v, want %v", nmMsg.Payload, proto.NmPayloadHeartbeat)
	}
}

func TestTranslateChromeJSON_Invalid(t *testing.T) {
	t.Parallel()

	invalidJSON := []byte(`{"invalid": "json"}`)

	_, err := TranslateChromeJSON(invalidJSON, "default_ext", "default_profile")
	if err == nil {
		t.Errorf("TranslateChromeJSON() error = nil, want error")
	}
}

// fakeCore simula gato-core: responde latidos con Ack y entrega la orden una sola vez.
type fakeCore struct {
	mu    sync.Mutex
	cmds  []proto.CommandV1
	takes int
	seen  []proto.NmMessage
}

func (f *fakeCore) forward(req proto.IpcRequestPayload) proto.IpcResponsePayload {
	f.mu.Lock()
	defer f.mu.Unlock()
	m, _ := req.Payload.(proto.NmMessage)
	if m.Payload == proto.NmPayloadTakeCommands {
		f.takes++
		f.seen = append(f.seen, m)
		out := f.cmds
		f.cmds = nil
		if out == nil {
			out = []proto.CommandV1{}
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseCommands, Payload: proto.ExtCommandsPayload{Commands: out}}
	}
	return proto.IpcResponsePayload{Response: proto.IpcResponseAck, Payload: proto.AckPayload{Message: "ok"}}
}

func (f *fakeCore) takeCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.takes
}

const persistentHeartbeat = `{"schema":"gato-heartbeat-v1","ts":1732627200000,"extension_id":"ext123","extension_version":"1.0.0","profile_hint":"Caja-1","apps":[]}`

// Puerto persistente: tras el latido, el puente pide órdenes y escribe el frame gato-cmd-v1.
func TestRunStdioBridgePersistentWritesCommand(t *testing.T) {
	t.Parallel()
	core := &fakeCore{cmds: []proto.CommandV1{{Schema: proto.CommandSchemaV1, CmdID: "cmd-01", Action: "focus_tab", AppID: "rappi"}}}
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()

	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, err := RunStdioBridgeWithOptions(inR, outW, "default_ext", "default_profile", core.forward, BridgeOptions{CommandPollInterval: 10 * time.Millisecond})
		_ = outW.Close()
		done <- result{n, err}
	}()

	go func() { _ = WriteFrame(inW, []byte(persistentHeartbeat)) }()

	// 1) Respuesta al latido, como siempre.
	first, err := ReadFrame(outR)
	if err != nil {
		t.Fatalf("leyendo respuesta al latido: %v", err)
	}
	var resp proto.IpcResponsePayload
	if err := json.Unmarshal(first, &resp); err != nil || resp.Response != proto.IpcResponseAck {
		t.Fatalf("respuesta al latido = %s (err %v)", first, err)
	}

	// 2) La orden, como frame propio gato-cmd-v1.
	second, err := ReadFrame(outR)
	if err != nil {
		t.Fatalf("leyendo frame de orden: %v", err)
	}
	want := `{"schema":"gato-cmd-v1","cmd_id":"cmd-01","action":"focus_tab","app_id":"rappi"}`
	if string(second) != want {
		t.Errorf("frame de orden =\n%s\nwant\n%s", second, want)
	}

	// 3) Cerrar stdin termina el puente sin error.
	_ = inW.Close()
	go func() { _, _ = io.Copy(io.Discard, outR) }()
	select {
	case r := <-done:
		if r.err != nil || r.n != 1 {
			t.Errorf("RunStdioBridgeWithOptions = (%d, %v), want (1, nil)", r.n, r.err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("el puente no terminó tras EOF")
	}

	core.mu.Lock()
	defer core.mu.Unlock()
	if len(core.seen) == 0 {
		t.Fatal("no hubo take_commands")
	}
	if m := core.seen[0]; m.ExtensionID != "ext123" || m.ChromeProfile != "Caja-1" {
		t.Errorf("take_commands debe usar la identidad del latido, got ext=%q profile=%q", m.ExtensionID, m.ChromeProfile)
	}
}

// Modo de un solo mensaje (sendNativeMessage): 1 frame, EOF, una sola respuesta y cero consultas.
func TestRunStdioBridgeSingleFrameUnchanged(t *testing.T) {
	t.Parallel()
	core := &fakeCore{cmds: []proto.CommandV1{{Schema: proto.CommandSchemaV1, CmdID: "cmd-02", Action: "focus_tab", AppID: "pedidosya"}}}
	var inBuf, outBuf bytes.Buffer
	if err := WriteFrame(&inBuf, []byte(persistentHeartbeat)); err != nil {
		t.Fatal(err)
	}
	n, err := RunStdioBridgeWithOptions(&inBuf, &outBuf, "default_ext", "default_profile", core.forward, BridgeOptions{CommandPollInterval: 50 * time.Millisecond})
	if err != nil || n != 1 {
		t.Fatalf("RunStdioBridgeWithOptions = (%d, %v), want (1, nil)", n, err)
	}
	frame, err := ReadFrame(&outBuf)
	if err != nil {
		t.Fatalf("ReadFrame: %v", err)
	}
	var resp proto.IpcResponsePayload
	if err := json.Unmarshal(frame, &resp); err != nil || resp.Response != proto.IpcResponseAck {
		t.Fatalf("respuesta = %s (err %v)", frame, err)
	}
	if _, err := ReadFrame(&outBuf); !errors.Is(err, io.EOF) {
		t.Errorf("en modo de un solo mensaje debe haber exactamente 1 frame de salida; err=%v", err)
	}
	if k := core.takeCount(); k != 0 {
		t.Errorf("en modo de un solo mensaje no se consultan órdenes; hubo %d", k)
	}
	if len(core.cmds) != 1 {
		t.Errorf("la orden pendiente no debe consumirse en modo de un solo mensaje")
	}
}
