package reporter

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gato-cero-go/internal/proto"
)

func TestWorkerClientEndpointsC4AndC2Bounds(t *testing.T) {
	t.Parallel()

	const testToken = "station-auth-sample" //nolint:gosec // G101: valor ficticio de prueba
	var (
		mu              sync.Mutex
		receivedTelBody string
		receivedAuth    string
		receivedResult  CommandResultReport
		receivedFB      FeedbackReport
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		receivedAuth = r.Header.Get("Authorization")
		mu.Unlock()

		switch r.URL.Path {
		case "/api/v1/telemetry":
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(r.Body)
			mu.Lock()
			receivedTelBody = buf.String()
			mu.Unlock()
			issueID := uint64(77)
			pending := 2
			_ = json.NewEncoder(w).Encode(TelemetryAck{
				Ok:              true,
				EventID:         "01JDX000000000000000000001",
				IssueID:         &issueID,
				PendingCommands: &pending,
			})
		case "/api/v1/nodes/estacion-demo-1/commands":
			_ = json.NewEncoder(w).Encode(PendingCommandsResponse{
				Commands: []QueuedControlCommand{
					{
						CommandID: "cmd-01",
						Command: proto.ControlCommandPayload{
							Command: proto.ControlCommandVerifyDeploy,
							Payload: proto.VerifyDeployPayload{
								IssueID:    77,
								SummaryEs:  "Conector inDrive reparado.",
								GuideSteps: []string{"Verifica tus solicitudes activas"},
							},
						},
					},
				},
			})
		case "/api/v1/nodes/estacion-demo-1/command-result":
			_ = json.NewDecoder(r.Body).Decode(&receivedResult)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/api/v1/nodes/estacion-demo-1/feedback":
			_ = json.NewDecoder(r.Body).Decode(&receivedFB)
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`{"ok":true}`))
		case "/oversized/api/v1/telemetry":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(bytes.Repeat([]byte("A"), MaxHTTPResponseBytes+128))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	client := NewWorkerClient(srv.URL, 2*time.Second)
	ctx := context.Background()

	note := "Falla en inDrive, llamar a +51 987654321 o escribir a maria@ejemplo.pe"
	rawURL := "https://partner.indrive.com/trips/99887766?token=abc123456"
	ev := proto.NewTelemetryEvent(
		"01JDX000000000000000000001",
		1,
		"estacion-demo-1",
		"0.1.0",
		1_795_800_000_000,
		proto.AgentStateHunting,
		proto.EventSourceUserReport,
		map[string]proto.AppTelemetry{},
		&proto.IncidentPayload{
			Code:     proto.IncidentCodeUserReport,
			App:      "inDrive",
			UserNote: &note,
			URLPath:  &rawURL,
		},
		60,
	)

	ack, status, err := client.SendTelemetry(ctx, testToken, ev)
	if err != nil {
		t.Fatalf("SendTelemetry failed: %v", err)
	}
	if status != http.StatusOK || !ack.Ok || ack.IssueID == nil || *ack.IssueID != 77 {
		t.Fatalf("unexpected ack: status=%d ack=%+v", status, ack)
	}

	mu.Lock()
	authSnap := receivedAuth
	telSnap := receivedTelBody
	mu.Unlock()

	if authSnap != "Bearer "+testToken {
		t.Errorf("Authorization = %q, want Bearer token", authSnap)
	}
	for _, pii := range []string{"987654321", "maria@ejemplo.pe", "99887766", "abc123456"} {
		if strings.Contains(telSnap, pii) {
			t.Errorf("C4 leak over HTTP wire: %q present in %s", pii, telSnap)
		}
	}

	cmds, err := client.FetchCommands(ctx, testToken, "estacion-demo-1")
	if err != nil || len(cmds) != 1 || cmds[0].Command.Command != proto.ControlCommandVerifyDeploy {
		t.Fatalf("FetchCommands unexpected: cmds=%+v err=%v", cmds, err)
	}

	verified := true
	if err := client.ReportCommandResult(ctx, testToken, "estacion-demo-1", CommandResultReport{
		CommandID: "cmd-01",
		Ok:        true,
		Verified:  &verified,
	}); err != nil {
		t.Fatalf("ReportCommandResult failed: %v", err)
	}
	if receivedResult.CommandID != "cmd-01" || !receivedResult.Ok {
		t.Errorf("unexpected receivedResult: %+v", receivedResult)
	}

	fbComment := "Gracias, ya funciona; mi cel es 987654321"
	if err := client.SendFeedback(ctx, testToken, "estacion-demo-1", FeedbackReport{
		NoticeID: "notice-01",
		Helpful:  true,
		Comment:  &fbComment,
		Snapshot: ev,
	}); err != nil {
		t.Fatalf("SendFeedback failed: %v", err)
	}
	if receivedFB.Comment == nil || strings.Contains(*receivedFB.Comment, "987654321") {
		t.Errorf("expected C4 sanitized feedback comment, got %v", receivedFB.Comment)
	}

	// Verify C2 > 1 MiB response rejection
	oversizedClient := NewWorkerClient(srv.URL+"/oversized", 2*time.Second)
	if _, _, err := oversizedClient.SendTelemetry(ctx, testToken, ev); err == nil {
		t.Error("expected error on response exceeding 1 MiB C2 cap")
	}
}

type fakeIngestHandler struct {
	mu      sync.Mutex
	lastApp string
}

func (f *fakeIngestHandler) HandleEndpointHeartbeat(hb LocalEndpointHeartbeat) (proto.AgentState, error) {
	f.mu.Lock()
	f.lastApp = hb.AppID
	f.mu.Unlock()
	return proto.AgentStateHealthy, nil
}

func (f *fakeIngestHandler) HandleNmMessage(msg proto.NmMessage) proto.IpcResponsePayload {
	if msg.ExtensionID == "" {
		return proto.IpcResponsePayload{
			Response: proto.IpcResponseError,
			Payload:  proto.ErrorPayload{Code: "C9_UNAUTHORIZED", Message: "empty extension_id"},
		}
	}
	return proto.IpcResponsePayload{Response: proto.IpcResponseOk}
}

func TestLocalIngestServerAuthBoundsAndMultiConnector(t *testing.T) {
	t.Parallel()

	const localTok = "local-loopback-sample" //nolint:gosec // G101: valor ficticio de prueba
	h := &fakeIngestHandler{}
	srv, err := StartLocalIngestServer(0, localTok, h)
	if err != nil {
		t.Fatalf("StartLocalIngestServer: %v", err)
	}
	defer func() { _ = srv.Close() }()

	if !strings.HasPrefix(srv.Addr(), "127.0.0.1:") || srv.Port() == 0 {
		t.Fatalf("expected loopback address and non-zero port, got %s (%d)", srv.Addr(), srv.Port())
	}

	baseURL := "http://" + srv.Addr()
	hc := &http.Client{Timeout: 2 * time.Second}

	// 1. 401 on invalid token
	req1, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, baseURL+"/local/v1/endpoint-heartbeat", strings.NewReader(`{}`))
	req1.Header.Set("Authorization", "Bearer invalid")
	resp1, err := hc.Do(req1)
	if err != nil {
		t.Fatalf("POST invalid auth: %v", err)
	}
	_ = resp1.Body.Close()
	if resp1.StatusCode != http.StatusUnauthorized {
		t.Errorf("got status %d, want 401", resp1.StatusCode)
	}

	// 2. 413 on > 256 KiB payload
	bigPayload := `{"note":"` + strings.Repeat("x", MaxLocalIngestBytes+64) + `"}`
	req2, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, baseURL+"/local/v1/endpoint-heartbeat", strings.NewReader(bigPayload))
	req2.Header.Set("Authorization", "Bearer "+localTok)
	resp2, err := hc.Do(req2)
	if err != nil {
		t.Fatalf("POST oversized: %v", err)
	}
	_ = resp2.Body.Close()
	if resp2.StatusCode != http.StatusRequestEntityTooLarge {
		t.Errorf("got status %d, want 413", resp2.StatusCode)
	}

	// 3. 200 on valid connector heartbeats (alexa + default endpoint-local CRM)
	for _, payload := range []struct {
		body    string
		wantApp string
	}{
		{`{"app_id":"alexa","ok":true}`, "alexa"},
		{`{}`, DefaultEndpointAppID},
	} {
		req, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, baseURL+"/local/v1/endpoint-heartbeat", strings.NewReader(payload.body))
		req.Header.Set("Authorization", "Bearer "+localTok)
		resp, doErr := hc.Do(req)
		if doErr != nil {
			t.Fatalf("POST valid heartbeat: %v", doErr)
		}
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("got status %d, want 200", resp.StatusCode)
		}
		h.mu.Lock()
		gotApp := h.lastApp
		h.mu.Unlock()
		if gotApp != payload.wantApp {
			t.Errorf("lastApp = %q, want %q", gotApp, payload.wantApp)
		}
	}

	// 4. 200 on /local/v1/nm
	nmJSON := `{"extension_id":"ext-valid","chrome_profile":"Default","payload":{"event":"portal_store_closed","payload":{"app_id":"indrive","closed":false}}}`
	reqNm, _ := http.NewRequestWithContext(context.Background(), http.MethodPost, baseURL+"/local/v1/nm", strings.NewReader(nmJSON))
	reqNm.Header.Set("Authorization", "Bearer "+localTok)
	respNm, err := hc.Do(reqNm)
	if err != nil {
		t.Fatalf("POST /local/v1/nm: %v", err)
	}
	_ = respNm.Body.Close()
	if respNm.StatusCode != http.StatusOK {
		t.Errorf("got status %d, want 200", respNm.StatusCode)
	}
}

func TestCRMClientSendConnectorPause(t *testing.T) {
	t.Parallel()

	const crmToken = "crm-bearer-demo" //nolint:gosec // G101: token ficticio de prueba
	var (
		mu       sync.Mutex
		calls    int
		lastAuth string
		lastCT   string
		lastBody ConnectorPauseNotice
		status   = http.StatusOK
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/endpoint/conector-pausa" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		mu.Lock()
		calls++
		lastAuth = r.Header.Get("Authorization")
		lastCT = r.Header.Get("Content-Type")
		_ = json.NewDecoder(r.Body).Decode(&lastBody)
		code := status
		mu.Unlock()

		w.WriteHeader(code)
		if code == http.StatusOK {
			_, _ = w.Write([]byte(`{"ok":true,"cambio":true}`))
		}
	}))
	defer srv.Close()

	client := NewCRMClient(srv.URL, 2*time.Second)
	hastaMs := int64(1797292800000)

	// 1. 200 OK al cerrar tienda
	if err := client.SendConnectorPause(context.Background(), crmToken, ConnectorPauseNotice{
		Conector:      "rappi",
		Pausado:       true,
		HastaMs:       &hastaMs,
		TiendaCerrada: true,
		Por:           "tienda_cerrada_manual",
		Quien:         "encargado",
	}); err != nil {
		t.Fatalf("SendConnectorPause 200 error = %v", err)
	}

	mu.Lock()
	if calls != 1 || lastAuth != "Bearer "+crmToken || lastCT != "application/json" {
		mu.Unlock()
		t.Fatalf("calls=%d auth=%q ct=%q", calls, lastAuth, lastCT)
	}
	if lastBody.Conector != "rappi" || !lastBody.Pausado || !lastBody.TiendaCerrada || lastBody.HastaMs == nil || *lastBody.HastaMs != hastaMs || lastBody.Por != "tienda_cerrada_manual" {
		mu.Unlock()
		t.Fatalf("unexpected body: %+v", lastBody)
	}

	// 2. 204 No Content (interruptor apagado en CRM) -> nil sin reintentos
	status = http.StatusNoContent
	mu.Unlock()

	if err := client.SendConnectorPause(context.Background(), crmToken, ConnectorPauseNotice{
		Conector:        "rappi",
		Pausado:         false,
		TiendaReabierta: true,
		Por:             "tienda_reabierta_manual",
		Quien:           "encargado",
	}); err != nil {
		t.Fatalf("SendConnectorPause 204 error = %v", err)
	}
	mu.Lock()
	if calls != 2 || !lastBody.TiendaReabierta || lastBody.Pausado {
		mu.Unlock()
		t.Fatalf("after 204 calls=%d body=%+v", calls, lastBody)
	}

	// 3. 401 Unauthorized -> HTTPStatusError
	status = http.StatusUnauthorized
	mu.Unlock()

	err := client.SendConnectorPause(context.Background(), "bad", ConnectorPauseNotice{Conector: "rappi", Pausado: true})
	if err == nil {
		t.Fatal("expected HTTPStatusError on 401")
	}
	if !strings.Contains(err.Error(), "401") {
		t.Fatalf("expected 401 in error, got %v", err)
	}

	// 4. Cliente vacío / nil es no-op seguro
	if err := NewCRMClient("", time.Second).SendConnectorPause(context.Background(), crmToken, ConnectorPauseNotice{Conector: "rappi"}); err != nil {
		t.Fatalf("empty client error = %v", err)
	}
	var nilClient *CRMClient
	if err := nilClient.SendConnectorPause(context.Background(), crmToken, ConnectorPauseNotice{Conector: "rappi"}); err != nil {
		t.Fatalf("nil client error = %v", err)
	}
}
