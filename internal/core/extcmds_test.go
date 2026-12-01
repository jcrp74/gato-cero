package core

import (
	"strings"
	"testing"

	"gato-cero-go/internal/proto"
)

const (
	testExtID   = "abcdefghijklmnopabcdefghijklmnop"
	testProfile = "Default"
)

func newExtCmdSvc(t *testing.T, tag string) (*CoreService, *fakeClock) {
	t.Helper()
	dir := tempDir(t, tag)
	clk := &fakeClock{nowMs: 1700000000000, locHour: 12, locMin: 0}
	svc, err := OpenWithDeps(Config{NodeID: "estacion-demo-1", DataDir: dir, WorkerURL: "http://127.0.0.1:1"}, clk, nil)
	if err != nil {
		t.Fatalf("OpenWithDeps: %v", err)
	}
	return svc, clk
}

func focusTab(t *testing.T, svc *CoreService, appID string) {
	t.Helper()
	resp := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload:     proto.CaraCommandPayload{Action: proto.CaraCommandFocusExistingTab, Payload: proto.CaraFocusExistingTabPayload{AppID: appID}},
	})
	if resp.Response != proto.IpcResponseSnapshot {
		t.Fatalf("FocusExistingTab: se esperaba Snapshot, llegó %v", resp.Response)
	}
}

func takeCmds(t *testing.T, svc *CoreService) []proto.CommandV1 {
	t.Helper()
	resp := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload:     proto.NmMessage{ExtensionID: testExtID, ChromeProfile: testProfile, Payload: proto.NmPayloadTakeCommands},
	})
	if resp.Response != proto.IpcResponseCommands {
		t.Fatalf("take_commands: se esperaba Commands, llegó %v %+v", resp.Response, resp.Payload)
	}
	p, ok := resp.Payload.(proto.ExtCommandsPayload)
	if !ok {
		t.Fatalf("take_commands: payload %T", resp.Payload)
	}
	return p.Commands
}

func sendResult(t *testing.T, svc *CoreService, cmdID string, ok bool) {
	t.Helper()
	resp := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID: testExtID, ChromeProfile: testProfile, Payload: proto.NmPayloadCommandResult,
			CommandResult: &proto.CommandResultPayload{CmdID: cmdID, Ok: ok, Detail: ptrOf("prueba")},
		},
	})
	if resp.Response != proto.IpcResponseAck {
		t.Fatalf("command_result: se esperaba Ack, llegó %v", resp.Response)
	}
}

func focusToast(t *testing.T, svc *CoreService) string {
	t.Helper()
	resp := svc.HandleIPC(proto.IpcRequestPayload{RequestType: proto.IpcRequestCara, Payload: proto.CaraCommandPayload{Action: proto.CaraCommandGetSnapshot}})
	snap, _ := resp.Payload.(proto.CoreSnapshot)
	if snap.LastFocusToast == nil {
		return ""
	}
	return *snap.LastFocusToast
}

// Encola, entrega una sola vez y reemplaza la pendiente vieja de la misma app.
func TestExtCmdFocusTabQueuedDeliveredOnce(t *testing.T) {
	t.Parallel()
	svc, _ := newExtCmdSvc(t, "extcmd-once")

	if got := takeCmds(t, svc); len(got) != 0 {
		t.Fatalf("sin clic no debe haber órdenes, hubo %+v", got)
	}
	focusTab(t, svc, "pedidosya")
	focusTab(t, svc, "pedidosya") // la nueva reemplaza a la vieja
	focusTab(t, svc, "rappi")
	if toast := focusToast(t, svc); toast != "Buscando tu pestaña de Rappi…" {
		t.Errorf("toast al encolar = %q", toast)
	}

	cmds := takeCmds(t, svc)
	if len(cmds) != 2 {
		t.Fatalf("se esperaban 2 órdenes (una por app), hubo %d: %+v", len(cmds), cmds)
	}
	seen := map[string]bool{}
	for _, c := range cmds {
		if err := c.Validate(); err != nil {
			t.Errorf("orden inválida %+v: %v", c, err)
		}
		if c.Schema != proto.CommandSchemaV1 || c.Action != "focus_tab" || c.CmdID == "" {
			t.Errorf("orden mal formada: %+v", c)
		}
		seen[c.AppID] = true
	}
	if !seen["pedidosya"] || !seen["rappi"] {
		t.Errorf("apps entregadas = %v", seen)
	}
	if again := takeCmds(t, svc); len(again) != 0 {
		t.Fatalf("las órdenes se entregan una sola vez; segunda toma = %+v", again)
	}
}

// Una orden no tomada en 60 s vence y nunca se entrega; a los 10 s el toast dice la verdad.
func TestExtCmdFocusTabExpiresByTTL(t *testing.T) {
	t.Parallel()
	svc, clk := newExtCmdSvc(t, "extcmd-ttl")

	focusTab(t, svc, "pedidosya")
	clk.AdvanceMs(9_000)
	svc.RunPeriodicTick()
	if toast := focusToast(t, svc); !strings.HasPrefix(toast, "Buscando tu pestaña de PedidosYa") {
		t.Errorf("antes de 10 s el toast sigue buscando, got %q", toast)
	}
	clk.AdvanceMs(2_000)
	svc.RunPeriodicTick()
	if toast := focusToast(t, svc); toast != "No pude llevarte a PedidosYa: abre su pestaña en Chrome." {
		t.Errorf("a los 10 s sin resultado el toast debe ser honesto, got %q", toast)
	}
	clk.AdvanceMs(50_000) // 61 s desde el clic
	if got := takeCmds(t, svc); len(got) != 0 {
		t.Fatalf("una orden vencida (TTL 60 s) no se entrega, hubo %+v", got)
	}
}

// Resultado ok → «¡Vamos a…!»; resultado fallido → toast honesto; cmd_id desconocido no toca nada.
func TestExtCmdFocusTabResultToasts(t *testing.T) {
	t.Parallel()
	svc, _ := newExtCmdSvc(t, "extcmd-result")

	focusTab(t, svc, "rappi")
	cmds := takeCmds(t, svc)
	if len(cmds) != 1 {
		t.Fatalf("se esperaba 1 orden, hubo %d", len(cmds))
	}
	sendResult(t, svc, "cmd-desconocida", true)
	if toast := focusToast(t, svc); !strings.HasPrefix(toast, "Buscando") {
		t.Errorf("un cmd_id desconocido no cambia el toast, got %q", toast)
	}
	sendResult(t, svc, cmds[0].CmdID, false)
	if toast := focusToast(t, svc); toast != "No pude llevarte a Rappi: abre su pestaña en Chrome." {
		t.Errorf("toast tras fallo = %q", toast)
	}

	focusTab(t, svc, "rappi")
	cmds = takeCmds(t, svc)
	sendResult(t, svc, cmds[0].CmdID, true)
	if toast := focusToast(t, svc); toast != "¡Vamos a Rappi! Solo enfoco tu pestaña; yo no toco nada." {
		t.Errorf("toast tras ok = %q", toast)
	}
}

// take_commands exige el mismo origen C9 que el resto de mensajes y no se acepta por HTTP local.
func TestExtCmdTakeRequiresPipeAndOrigin(t *testing.T) {
	t.Parallel()
	svc, _ := newExtCmdSvc(t, "extcmd-origin")
	focusTab(t, svc, "pedidosya")

	resp := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload:     proto.NmMessage{ExtensionID: "", ChromeProfile: testProfile, Payload: proto.NmPayloadTakeCommands},
	})
	if resp.Response != proto.IpcResponseError {
		t.Fatalf("sin extension_id debe rechazarse, llegó %v", resp.Response)
	}
	resp = svc.HandleNmMessage(proto.NmMessage{ExtensionID: testExtID, ChromeProfile: testProfile, Payload: proto.NmPayloadTakeCommands})
	if resp.Response != proto.IpcResponseError {
		t.Fatalf("por HTTP local take_commands debe rechazarse, llegó %v", resp.Response)
	}
	if got := takeCmds(t, svc); len(got) != 1 {
		t.Fatalf("los rechazos no deben consumir la orden; hubo %d", len(got))
	}
}
