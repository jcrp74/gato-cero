package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/reporter"
	"gato-cero-go/internal/store"
)

func TestDeveloper24x7HuntingDuringQuietHoursWhileClientNoticeQueues(t *testing.T) {
	t.Parallel()
	dir := tempDir(t, "quiet24x7")
	worker := &mockWorker{t: t}
	clk := &fakeClock{nowMs: 1_795_850_000_000, locHour: 23, locMin: 45}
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

	svc.RunPeriodicTick()
	if !svc.Snapshot().QuietHoursActive {
		t.Fatal("expected QuietHoursActive at 23:45")
	}

	// Developer plane stays 24/7 awake: 2 CAPTURE_ROT frames on Alexa MUST trigger Hunting & flush to cloud!
	for i := 0; i < 2; i++ {
		clk.AdvanceMs(5_000)
		svc.HandleIPC(proto.IpcRequestPayload{
			RequestType: proto.IpcRequestNm,
			Payload: proto.NmMessage{
				ExtensionID:   "njnilegieoakpmdaeedcplhnniamphbo",
				ChromeProfile: "Default",
				Payload:       proto.NmPayloadCaptureRot,
				CaptureRot: &proto.CaptureRotPayload{
					AppID:            "alexa",
					URLPath:          "/api/notifications",
					CaptureShape:     json.RawMessage(`{"unexpected":"schema"}`),
					ExtensionVersion: "0.4.0",
				},
			},
		})
	}
	snap := svc.Snapshot()
	if snap.GlobalState != proto.AgentStateHunting {
		t.Fatalf("expected Hunting at 23:45, got %v", snap.GlobalState)
	}
	if delivered := svc.FlushRingBuffer(context.Background()); delivered == 0 {
		t.Fatal("expected developer telemetry to flush during quiet hours")
	}
	tele := worker.Telemetry()
	lastEv := tele[len(tele)-1]
	if lastEv.Incident == nil || lastEv.Incident.ExtensionVersion == nil || *lastEv.Incident.ExtensionVersion != "0.4.0" {
		t.Fatalf("expected dynamic extension_version 0.4.0, got %+v", lastEv.Incident)
	}

	// Recover Alexa with 2 healthy reads, then push a client notice at 23:45 -> MUST queue silently!
	for i := 0; i < 2; i++ {
		clk.AdvanceMs(5_000)
		svc.HandleIPC(proto.IpcRequestPayload{
			RequestType: proto.IpcRequestNm,
			Payload: proto.NmMessage{
				ExtensionID:   "njnilegieoakpmdaeedcplhnniamphbo",
				ChromeProfile: "Default",
				Payload:       proto.NmPayloadAppRead,
				AppRead: &proto.AppReadPayload{
					AppID:            "alexa",
					ExtensionVersion: "0.4.0",
				},
			},
		})
	}
	res := svc.ExecuteControlCommand(proto.ControlCommandPayload{
		Command: proto.ControlCommandPushNotice,
		Payload: proto.PushNoticePayload{
			NoticeID: "fish-night-1",
			IssueID:  ptrOf(uint64(77)),
			Title:    "Alexa al día",
			BodyEs:   "Conector verificado.",
			Kind:     proto.NoticeKindFishDelivered,
		},
	}, false)
	if !res.Ok {
		t.Fatalf("PushNotice failed: %v", res.Message)
	}
	snap = svc.Snapshot()
	if snap.DeferredNoticesCount != 1 || snap.VisualState == proto.VisualStateFish {
		t.Fatalf("expected notice queued during quiet hours, got deferred=%d visual=%v", snap.DeferredNoticesCount, snap.VisualState)
	}

	// Morning attention window opens at 10:15 -> queued notice promotes automatically!
	clk.SetLocalHM(10, 15)
	svc.RunPeriodicTick()
	snap = svc.Snapshot()
	if snap.DeferredNoticesCount != 0 || snap.VisualState != proto.VisualStateFish {
		t.Fatalf("expected Fish notice promoted at 10:15, got deferred=%d visual=%v", snap.DeferredNoticesCount, snap.VisualState)
	}
}

func TestUnassignedLocalIssueUsesZeroAndIsolatesLocalToken(t *testing.T) {
	t.Parallel()
	dir := tempDir(t, "issuezero")
	clk := &fakeClock{nowMs: 1_795_850_000_000, locHour: 11, locMin: 0}
	svc, err := OpenWithDeps(Config{NodeID: "estacion-demo-1", DataDir: dir, TokenOverride: "secret-cloud-token"}, clk, nil)
	if err != nil {
		t.Fatalf("OpenWithDeps: %v", err)
	}

	if svc.LocalIngestToken() == "secret-cloud-token" || svc.LocalIngestToken() == "" {
		t.Fatalf("LocalIngestToken must never expose cloud token, got %q", svc.LocalIngestToken())
	}

	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action: proto.CaraCommandSubmitUserReport,
			Payload: proto.SubmitUserReportPayload{
				Chip:  proto.UserReportChipNoOrders,
				AppID: "alexa",
			},
		},
	})
	snap := svc.Snapshot()
	if snap.ActiveIssue == nil || snap.ActiveIssue.IssueID != 0 {
		t.Fatalf("expected unassigned IssueID == 0, got %+v", snap.ActiveIssue)
	}
}

func TestWorkerClientRejectsNon2xxStatus(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"ok":false,"error":"unauthorized"}`))
	}))
	t.Cleanup(srv.Close)

	wc := reporter.NewWorkerClient(srv.URL, 0)
	ctx := context.Background()
	if _, err := wc.FetchCommands(ctx, "bad", "node-1"); err == nil {
		t.Error("expected FetchCommands error on 401")
	}
	if err := wc.ReportCommandResult(ctx, "bad", "node-1", reporter.CommandResultReport{CommandID: "c1", Ok: true}); err == nil {
		t.Error("expected ReportCommandResult error on 401")
	}
	if err := wc.SendFeedback(ctx, "bad", "node-1", reporter.FeedbackReport{NoticeID: "n1", Helpful: true}); err == nil {
		t.Error("expected SendFeedback error on 401")
	}
}

func TestStationConfigRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	want := store.StationConfig{NodeID: "estacion-caja-norte", WorkerURL: "https://gato.example.workers.dev", ClientHours: "10:00-22:30"}
	if err := store.SaveStationConfig(dir, want); err != nil {
		t.Fatalf("SaveStationConfig: %v", err)
	}
	got := store.LoadStationConfig(dir)
	if got != want {
		t.Fatalf("expected %+v, got %+v", want, got)
	}
}
