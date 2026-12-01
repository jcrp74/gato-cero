// Package core implementa CoreService, el servicio central sin ventana de gato-core:
// integra StateEngine, DiskRingBuffer (C2/C4/C8), TokenStore DPAPI, WorkerClient
// hacia Cloudflare/Vultr/GitHub, LocalIngestServer loopback, validación C9,
// diferimiento en horas punta (C5), comandos cerrados C6 y escenas diagnósticas.
package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/reporter"
)

// tempDir crea un directorio temporal único para tests.
func tempDir(t *testing.T, tag string) string {
	dir := filepath.Join(os.TempDir(), fmt.Sprintf("gato-core-test-%s-%d", tag, os.Getpid()))
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("RemoveAll %s: %v", dir, err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("MkdirAll %s: %v", dir, err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Logf("RemoveAll cleanup %s: %v", dir, err)
		}
	})
	return dir
}

// fakeClock implementa probes.Clock para tests.
type fakeClock struct {
	nowMs   uint64
	offset  uint64
	locHour uint8
	locMin  uint8
	mu      sync.Mutex
}

func (c *fakeClock) NowMs() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nowMs + c.offset
}

func (c *fakeClock) LocalHourMinute() (uint8, uint8) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.locHour, c.locMin
}

func (c *fakeClock) AdvanceMs(ms uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.offset += ms
}

func (c *fakeClock) SetLocalHM(h, m uint8) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.locHour = h
	c.locMin = m
}

// mockWorker implementa reporter.CloudReporter para tests.
type mockWorker struct {
	t         *testing.T
	tele      []proto.TelemetryEvent
	cmds      []reporter.QueuedControlCommand
	results   []reporter.CommandResultReport
	feedbacks []reporter.FeedbackReport
	mu        sync.Mutex
}

func (m *mockWorker) SendTelemetry(_ context.Context, _ string, ev proto.TelemetryEvent) (reporter.TelemetryAck, int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tele = append(m.tele, ev)
	return reporter.TelemetryAck{Ok: true, IssueID: ptrOf(uint64(77)), PendingCommands: ptrOf(0)}, http.StatusOK, nil
}

func (m *mockWorker) FetchCommands(_ context.Context, _, _ string) ([]reporter.QueuedControlCommand, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	cmds := make([]reporter.QueuedControlCommand, len(m.cmds))
	copy(cmds, m.cmds)
	m.cmds = nil
	return cmds, nil
}

func (m *mockWorker) ReportCommandResult(_ context.Context, _, _ string, res reporter.CommandResultReport) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.results = append(m.results, res)
	return nil
}

func (m *mockWorker) SendFeedback(_ context.Context, _, _ string, fb reporter.FeedbackReport) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.feedbacks = append(m.feedbacks, fb)
	return nil
}

func (m *mockWorker) Telemetry() []proto.TelemetryEvent {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]proto.TelemetryEvent(nil), m.tele...)
}

func (m *mockWorker) Commands() []reporter.QueuedControlCommand {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]reporter.QueuedControlCommand(nil), m.cmds...)
}

func (m *mockWorker) Results() []reporter.CommandResultReport {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]reporter.CommandResultReport(nil), m.results...)
}

func (m *mockWorker) Feedbacks() []reporter.FeedbackReport {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]reporter.FeedbackReport(nil), m.feedbacks...)
}

func (m *mockWorker) PushCommands(cmds ...reporter.QueuedControlCommand) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cmds = append(m.cmds, cmds...)
}

func (m *mockWorker) Reset() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tele = nil
	m.cmds = nil
	m.results = nil
	m.feedbacks = nil
}

// TestC3FocusExistingTabZeroNavigations verifica invariante C3: gato-core JAMÁS navega ni abre URLs.
func TestC3FocusExistingTabZeroNavigations(t *testing.T) {
	t.Parallel()
	dir := tempDir(t, "c3")
	cfg := Config{
		NodeID:    "estacion-demo-1",
		DataDir:   dir,
		WorkerURL: "http://127.0.0.1:1",
	}
	clk := &fakeClock{nowMs: 1700000000000, locHour: 12, locMin: 0}
	svc, err := OpenWithDeps(cfg, clk, nil)
	if err != nil {
		t.Fatalf("OpenWithDeps: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	// Trigger AUTH_WALL -> NEEDS_HUMAN
	resp := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandTriggerDemoScene,
			Payload: proto.DemoSceneAuthWall,
		},
	})
	if resp.Response != proto.IpcResponseSnapshot {
		t.Fatalf("expected Snapshot, got %v", resp.Response)
	}
	snap, ok := resp.Payload.(proto.CoreSnapshot)
	if !ok {
		t.Fatalf("invalid snapshot payload")
	}
	if snap.GlobalState != proto.AgentStateNeedsHuman {
		t.Errorf("expected NeedsHuman, got %v", snap.GlobalState)
	}
	if snap.PortalNavigationsCount != 0 {
		t.Errorf("expected 0 navigations, got %d", snap.PortalNavigationsCount)
	}

	// Human clicks "Llévame" -> FocusExistingTab
	resp = svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandFocusExistingTab,
			Payload: proto.CaraFocusExistingTabPayload{AppID: "pedidosya"},
		},
	})
	if resp.Response != proto.IpcResponseSnapshot {
		t.Fatalf("expected Snapshot, got %v", resp.Response)
	}
	snap, ok = resp.Payload.(proto.CoreSnapshot)
	if !ok {
		t.Fatalf("invalid snapshot payload")
	}
	if snap.PortalNavigationsCount != 0 {
		t.Errorf("expected 0 navigations after focus, got %d", snap.PortalNavigationsCount)
	}
	if snap.LastFocusToast == nil {
		t.Fatal("focus toast must be set")
	}
	// Al encolar todavía no se sabe si funcionó: el toast no promete nada.
	if toast := *snap.LastFocusToast; !strings.Contains(toast, "Buscando tu pestaña de PedidosYa") {
		t.Errorf("toast al encolar debe decir 'Buscando tu pestaña de PedidosYa', got %q", toast)
	}
	// La extensión toma la orden y confirma: recién ahí «¡Vamos a PedidosYa!».
	cmds := takeCmds(t, svc)
	if len(cmds) != 1 {
		t.Fatalf("se esperaba 1 orden focus_tab, hubo %d", len(cmds))
	}
	sendResult(t, svc, cmds[0].CmdID, true)
	toast := focusToast(t, svc)
	if !strings.Contains(toast, "¡Vamos a PedidosYa!") {
		t.Errorf("toast must contain '¡Vamos a PedidosYa!', got %q", toast)
	}
	if !strings.Contains(toast, "yo no toco nada") {
		t.Errorf("toast must contain 'yo no toco nada', got %q", toast)
	}
	if n := svc.Snapshot().PortalNavigationsCount; n != 0 {
		t.Errorf("expected 0 navigations after real focus, got %d", n)
	}
	pyTab := findSimTab(snap.SimTabs, "pedidosya")
	if pyTab == nil {
		t.Fatal("pedidosya tab not found")
	}
	if !pyTab.Focused {
		t.Error("pedidosya tab must be focused")
	}
}

// TestC9RejectsUnauthorizedOrigin verifica invariante C9: origen no autorizado es rechazado.
func TestC9RejectsUnauthorizedOrigin(t *testing.T) {
	t.Parallel()
	dir := tempDir(t, "c9")
	cfg := Config{
		NodeID:    "estacion-demo-1",
		DataDir:   dir,
		WorkerURL: "http://127.0.0.1:1",
	}
	svc, err := Open(cfg)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	// Sync strict C9 policy allowlist
	strictPolicy := proto.RemotePolicy{
		AllowedExtensionIDs:   []string{"abcdefghijklmnopabcdefghijklmnop"},
		AllowedChromeProfiles: []string{"Ejemplo-Caja-1"},
		Version:               1,
	}
	res := svc.ExecuteControlCommand(proto.ControlCommandPayload{
		Command: proto.ControlCommandSyncPolicy,
		Payload: strictPolicy,
	}, false)
	if !res.Ok {
		t.Fatalf("SyncPolicy failed: %v", res.Message)
	}

	// Unauthorized extension ID -> rejected
	badExt := proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:   "rogue-ext-999",
			ChromeProfile: "Ejemplo-Caja-1",
			Payload:       proto.NmPayloadHeartbeat,
			Heartbeat: &proto.HeartbeatPayload{
				ChromeRunning:    true,
				ExtensionVersion: "1.4.5",
				PingMs:           ptrOf(uint32(10)),
				WorkerAsleep:     false,
			},
		},
	}
	resp := svc.HandleIPC(badExt)
	if resp.Response != proto.IpcResponseError {
		t.Fatalf("expected Error, got %v", resp.Response)
	}
	errPayload, ok := resp.Payload.(proto.ErrorPayload)
	if !ok {
		t.Fatal("invalid error payload")
	}
	if errPayload.Code != "C9_UNAUTHORIZED_ORIGIN" {
		t.Errorf("expected C9_UNAUTHORIZED_ORIGIN, got %q", errPayload.Code)
	}

	// Unauthorized profile -> rejected
	badProf := proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:   "abcdefghijklmnopabcdefghijklmnop",
			ChromeProfile: "OtroCliente",
			Payload:       proto.NmPayloadHeartbeat,
			Heartbeat: &proto.HeartbeatPayload{
				ChromeRunning:    true,
				ExtensionVersion: "1.4.5",
				PingMs:           ptrOf(uint32(10)),
				WorkerAsleep:     false,
			},
		},
	}
	resp = svc.HandleIPC(badProf)
	if resp.Response != proto.IpcResponseError {
		t.Fatalf("expected Error, got %v", resp.Response)
	}
	errPayload, ok = resp.Payload.(proto.ErrorPayload)
	if !ok {
		t.Fatal("invalid error payload")
	}
	if errPayload.Code != "C9_UNAUTHORIZED_ORIGIN" {
		t.Errorf("expected C9_UNAUTHORIZED_ORIGIN, got %q", errPayload.Code)
	}

	// Authorized extension + profile -> accepted
	good := proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:   "abcdefghijklmnopabcdefghijklmnop",
			ChromeProfile: "Ejemplo-Caja-1",
			Payload:       proto.NmPayloadHeartbeat,
			Heartbeat: &proto.HeartbeatPayload{
				ChromeRunning:    true,
				ExtensionVersion: "1.4.5",
				PingMs:           ptrOf(uint32(8)),
				WorkerAsleep:     false,
			},
		},
	}
	resp = svc.HandleIPC(good)
	if resp.Response != proto.IpcResponseAck {
		t.Fatalf("expected Ack, got %v", resp.Response)
	}
}

// TestC5C6C8PeakHoursOfflineFlushAndFeedbackReopen verifica C5 (horas punta), C6 (comandos cerrados) y C8 (cola offline).
func TestC5C6C8PeakHoursOfflineFlushAndFeedbackReopen(t *testing.T) {
	t.Parallel()
	dir := tempDir(t, "c6c8")
	worker := &mockWorker{t: t}
	clk := &fakeClock{nowMs: 1700000000000, locHour: 12, locMin: 0}
	cfg := Config{
		NodeID:       "estacion-demo-1",
		DataDir:      dir,
		WorkerURL:    "http://127.0.0.1:1",
		RingMaxBytes: 64 * 1024,
	}
	svc, err := OpenWithDeps(cfg, clk, worker)
	if err != nil {
		t.Fatalf("OpenWithDeps: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	// 1. Negative controls must produce 0 alerts & stay HEALTHY.
	for _, scene := range []proto.DemoScene{
		proto.DemoSceneWorkerAsleep,
		proto.DemoSceneNetworkFlapShort15s,
		proto.DemoSceneStoreClosed,
	} {
		resp := svc.HandleIPC(proto.IpcRequestPayload{
			RequestType: proto.IpcRequestCara,
			Payload: proto.CaraCommandPayload{
				Action:  proto.CaraCommandTriggerDemoScene,
				Payload: scene,
			},
		})
		if resp.Response != proto.IpcResponseSnapshot {
			t.Fatalf("expected Snapshot, got %v", resp.Response)
		}
		snap, ok := resp.Payload.(proto.CoreSnapshot)
		if !ok {
			t.Fatal("invalid snapshot payload")
		}
		if snap.GlobalState != proto.AgentStateHealthy {
			t.Errorf("expected Healthy after %v, got %v", scene, snap.GlobalState)
		}
		if snap.ActiveIssue != nil {
			t.Errorf("expected no active issue after %v, got %v", scene, snap.ActiveIssue)
		}
	}
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandTriggerDemoScene,
			Payload: proto.DemoSceneHealthyReset,
		},
	})

	// 2. Offline queue test: queues 5 events during outage and flushes FIFO with unique ULIDs.
	resp := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestSim,
		Payload: proto.SimCommandPayload{
			Command: proto.SimCommandForceOfflineQueueTest,
			Payload: proto.ForceOfflineQueueTestPayload{
				EventsDuringOutage: 5,
				DurationSec:        30,
			},
		},
	})
	if resp.Response != proto.IpcResponseSnapshot {
		t.Fatalf("expected Snapshot, got %v", resp.Response)
	}
	snap, ok := resp.Payload.(proto.CoreSnapshot)
	if !ok {
		t.Fatal("invalid snapshot payload")
	}
	if snap.QueuedEvents != 0 {
		t.Errorf("expected 0 queued events after flush, got %d", snap.QueuedEvents)
	}
	tele := worker.Telemetry()
	if len(tele) < 5 {
		t.Fatalf("expected at least 5 telemetry events, got %d", len(tele))
	}
	// Verify FIFO seq order and unique ULIDs
	for i := 1; i < len(tele); i++ {
		if tele[i-1].Seq >= tele[i].Seq {
			t.Errorf("flushed events must arrive in strict FIFO seq order: %d >= %d", tele[i-1].Seq, tele[i].Seq)
		}
	}
	seen := make(map[string]bool)
	for _, ev := range tele {
		if !seen[ev.EventID] {
			seen[ev.EventID] = true
		} else {
			t.Errorf("duplicate ULID %s", ev.EventID)
		}
	}

	// Ensure all registered apps have 2 consecutive healthy reads before VerifyDeploy.
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestSim,
		Payload: proto.SimCommandPayload{
			Command: proto.SimCommandSimulateDeploy,
			Payload: proto.SimulateDeployPayload{
				IssueID:         77,
				SummaryEs:       "Lectura estabilizada",
				GuideSteps:      []string{},
				IgnorePeakHours: true,
			},
		},
	})
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandDismissNotice,
			Payload: proto.DismissNoticePayload{NoticeID: svc.Snapshot().ActiveNotice.NoticeID},
		},
	})

	// 3. Control Plane polling: CollectDiag, VerifyDeploy, PushNotice (peak deferral), StageUpdate.
	svc.SetForcedLocalHM(&[2]uint8{13, 30}) // Peak hour (12:00-16:00)
	worker.PushCommands(
		reporter.QueuedControlCommand{
			CommandID: "cmd-1",
			Command:   proto.ControlCommandPayload{Command: proto.ControlCommandCollectDiag},
		},
		reporter.QueuedControlCommand{
			CommandID: "cmd-2",
			Command: proto.ControlCommandPayload{
				Command: proto.ControlCommandVerifyDeploy,
				Payload: proto.VerifyDeployPayload{
					IssueID:    77,
					SummaryEs:  "Arreglo de PedidosYa listo.",
					GuideSteps: []string{},
				},
			},
		},
		reporter.QueuedControlCommand{
			CommandID: "cmd-3",
			Command: proto.ControlCommandPayload{
				Command: proto.ControlCommandPushNotice,
				Payload: proto.PushNoticePayload{
					NoticeID:   "notice-peak-1",
					IssueID:    ptrOf(uint64(77)),
					Title:      "PedidosYa actualizado",
					BodyEs:     "Todo vuelve a entrar normal.",
					Kind:       proto.NoticeKindFishDelivered,
					GuideSteps: []string{},
				},
			},
		},
		reporter.QueuedControlCommand{
			CommandID: "cmd-4",
			Command: proto.ControlCommandPayload{
				Command: proto.ControlCommandStageUpdate,
				Payload: proto.StageUpdatePayload{
					Version:          "0.2.0",
					URL:              "https://updates.example.com/gato-core-0.2.0.bin",
					Sha256:           "b" + strings.Repeat("0", 63),
					SignatureEd25519: "b" + strings.Repeat("0", 127),
				},
			},
		},
	)

	executed := svc.PollWorkerCommands(context.Background())
	if executed != 4 {
		t.Errorf("expected 4 commands executed, got %d", executed)
	}

	// During peak hours (13:30), FishDelivered is deferred and visual_state stays Healthy!
	snap = svc.Snapshot()
	if !snap.PeakHoursActive {
		t.Error("peak hours must be active at 13:30")
	}
	if snap.ActiveNotice == nil {
		t.Fatal("deferred notice must be stored")
	}
	if !snap.ActiveNotice.DeferredByPeakHours {
		t.Error("notice must be deferred by peak hours")
	}
	if snap.VisualState != proto.VisualStateHealthy {
		t.Errorf("expected Healthy during peak, got %v", snap.VisualState)
	}

	// Once peak hour ends (17:00), periodic tick promotes notice to VisualState::Fish!
	svc.SetForcedLocalHM(&[2]uint8{17, 0})
	svc.RunPeriodicTick()
	snap = svc.Snapshot()
	if snap.PeakHoursActive {
		t.Error("peak hours must be inactive at 17:00")
	}
	if snap.ActiveNotice == nil || snap.ActiveNotice.DeferredByPeakHours {
		t.Error("notice must no longer be deferred")
	}
	if snap.VisualState != proto.VisualStateFish {
		t.Errorf("expected Fish after peak, got %v", snap.VisualState)
	}

	// 4. Feedback 👎 sends POST /feedback with fresh sanitized snapshot and reopens Hunting!
	resp = svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action: proto.CaraCommandFeedbackFish,
			Payload: proto.FeedbackFishPayload{
				NoticeID: "notice-peak-1",
				IssueID:  ptrOf(uint64(77)),
				Helpful:  false,
				Comment:  ptrOf("Sigue fallando, llamar a 999888777 o admin@ejemplo.pe"),
			},
		},
	})
	if resp.Response != proto.IpcResponseSnapshot {
		t.Fatalf("expected Snapshot, got %v", resp.Response)
	}
	snap, ok = resp.Payload.(proto.CoreSnapshot)
	if !ok {
		t.Fatal("invalid snapshot payload")
	}
	if snap.GlobalState != proto.AgentStateHunting {
		t.Errorf("expected Hunting after 👎 feedback, got %v", snap.GlobalState)
	}

	results := worker.Results()
	if len(results) != 4 {
		t.Fatalf("expected 4 command results, got %d", len(results))
	}
	if results[1].Verified == nil || !*results[1].Verified {
		t.Error("VerifyDeploy must be verified")
	}
	feedbacks := worker.Feedbacks()
	if len(feedbacks) != 1 {
		t.Fatalf("expected 1 feedback, got %d", len(feedbacks))
	}
	fb := feedbacks[0]
	if fb.Helpful {
		t.Error("feedback must be marked as not helpful")
	}
	if fb.IssueID == nil || *fb.IssueID != 77 {
		t.Errorf("expected issue_id 77, got %v", fb.IssueID)
	}
	fbRaw, _ := json.Marshal(fb)
	fbStr := string(fbRaw)
	if strings.Contains(fbStr, "999888777") {
		t.Error("PII phone leaked in feedback")
	}
	if strings.Contains(fbStr, "admin@ejemplo.pe") {
		t.Error("PII email leaked in feedback")
	}
}

// TestMultiConnectorInDriveAlexaAndLocalIngest verifica arranque con múltiples conectores e ingesta loopback.
func TestMultiConnectorInDriveAlexaAndLocalIngest(t *testing.T) {
	t.Parallel()
	dir := tempDir(t, "multi")
	worker := &mockWorker{t: t}
	clk := &fakeClock{nowMs: 1700000000000, locHour: 12, locMin: 0}
	cfg := Config{
		NodeID:    "estacion-demo-1",
		DataDir:   dir,
		WorkerURL: "http://127.0.0.1:1",
		LocalApps: []string{"pedidosya", "rappi", "indrive", "alexa"},
	}
	svc, err := OpenWithDeps(cfg, clk, worker)
	if err != nil {
		t.Fatalf("OpenWithDeps: %v", err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })

	// Verify apps are returned in deterministic alphabetical order without re-sorting!
	snap := svc.Snapshot()
	appIDs := make([]string, 0, len(snap.Apps))
	for _, a := range snap.Apps {
		appIDs = append(appIDs, a.AppID)
	}
	expected := []string{"alexa", "indrive", "pedidosya", "rappi"}
	if !equalStrings(appIDs, expected) {
		t.Errorf("expected sorted apps %v, got %v", expected, appIDs)
	}

	// Start local ingest server on ephemeral port 0
	token := svc.LocalIngestToken()
	server, err := reporter.StartLocalIngestServer(0, token, svc)
	if err != nil {
		t.Fatalf("StartLocalIngestServer: %v", err)
	}
	t.Cleanup(func() { _ = server.Close() })

	// Test endpoint heartbeat (crm)
	client := &http.Client{}
	hbURL := fmt.Sprintf("http://%s/local/v1/endpoint-heartbeat", server.Addr())
	req, _ := http.NewRequest(http.MethodPost, hbURL, strings.NewReader(`{"app_id":"crm","ok":true,"version":"1.0.0"}`))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("endpoint heartbeat: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	var hbResp map[string]interface{}
	if err := json.Unmarshal(body, &hbResp); err != nil {
		t.Fatalf("unmarshal heartbeat response: %v", err)
	}
	if hbResp["ok"] != true {
		t.Errorf("heartbeat must succeed, got %v", hbResp)
	}

	// Test NM message (indriver -> canonical indrive) on /local/v1/nm
	nmURL := fmt.Sprintf("http://%s/local/v1/nm", server.Addr())
	nmBody := `{"extension_id":"abcdefghijklmnopabcdefghijklmnop","chrome_profile":"Ejemplo-Caja-1","payload":{"event":"app_read","payload":{"app_id":"indriver","url_path":"/orders","extension_version":"1.4.5"}}}`
	req, _ = http.NewRequest(http.MethodPost, nmURL, strings.NewReader(nmBody))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err = client.Do(req)
	if err != nil {
		t.Fatalf("nm message: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	var nmResp map[string]interface{}
	if err := json.Unmarshal(body, &nmResp); err != nil {
		t.Fatalf("unmarshal nm response: %v", err)
	}
	if nmResp["type"] != "ack" {
		t.Errorf("nm message must return ack response, got %v", nmResp)
	}
}

// localIngestHandler adapts CoreService to LocalIngestHandler.
type localIngestHandler struct {
	svc *CoreService
}

func (h *localIngestHandler) HandleEndpointHeartbeat(hb reporter.LocalEndpointHeartbeat) (proto.AgentState, error) {
	return h.svc.HandleEndpointHeartbeat(hb)
}

func (h *localIngestHandler) HandleNmMessage(msg proto.NmMessage) proto.IpcResponsePayload {
	return h.svc.HandleNmMessage(msg)
}

// Helper functions
func findSimTab(tabs []proto.SimTab, appID string) *proto.SimTab {
	for i := range tabs {
		if strings.EqualFold(tabs[i].AppID, appID) {
			return &tabs[i]
		}
	}
	return nil
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
