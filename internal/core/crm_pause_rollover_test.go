package core

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/reporter"
)

type spyCloudReporter struct {
	mu     sync.Mutex
	events []proto.TelemetryEvent
}

func (s *spyCloudReporter) SendTelemetry(_ context.Context, _ string, ev proto.TelemetryEvent) (reporter.TelemetryAck, int, error) {
	s.mu.Lock()
	s.events = append(s.events, ev)
	s.mu.Unlock()
	return reporter.TelemetryAck{Ok: true, EventID: ev.EventID}, http.StatusOK, nil
}

func (s *spyCloudReporter) FetchCommands(context.Context, string, string) ([]reporter.QueuedControlCommand, error) {
	return nil, nil
}

func (s *spyCloudReporter) ReportCommandResult(context.Context, string, string, reporter.CommandResultReport) error {
	return nil
}

func (s *spyCloudReporter) SendFeedback(context.Context, string, string, reporter.FeedbackReport) error {
	return nil
}

func (s *spyCloudReporter) snapshotEvents() []proto.TelemetryEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]proto.TelemetryEvent, len(s.events))
	copy(out, s.events)
	return out
}

func TestCRMConnectorPauseAndDailyRollover(t *testing.T) {
	t.Parallel()

	var (
		crmMu      sync.Mutex
		crmNotices []reporter.ConnectorPauseNotice
		crmAuths   []string
		crmStatus  = http.StatusOK
	)
	crmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/endpoint/conector-pausa" {
			http.NotFound(w, r)
			return
		}
		var n reporter.ConnectorPauseNotice
		if err := json.NewDecoder(r.Body).Decode(&n); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		crmMu.Lock()
		crmNotices = append(crmNotices, n)
		crmAuths = append(crmAuths, r.Header.Get("Authorization"))
		code := crmStatus
		crmMu.Unlock()

		w.WriteHeader(code)
		if code == http.StatusOK {
			_, _ = w.Write([]byte(`{"ok":true,"cambio":true}`))
		}
	}))
	defer crmSrv.Close()

	clk := probes.NewFakeClock(1_797_282_000_000, 15, 0)
	clk.SetLocalDateYMD("2026-12-14")
	cloud := &spyCloudReporter{}

	cfg := DefaultConfig()
	cfg.NodeID = "nodo-g4-test"
	cfg.DataDir = t.TempDir()
	cfg.CRMURL = crmSrv.URL
	cfg.CRMToken = "crm-token-demo" //nolint:gosec // G101: token ficticio de prueba
	cfg.LocalApps = []string{"rappi", "pedidosya"}

	svc, err := OpenWithDeps(cfg, clk, cloud)
	if err != nil {
		t.Fatalf("OpenWithDeps: %v", err)
	}

	// 1. Interruptor apagado por defecto: ni mutaciones UI ni avisos CRM.
	if svc.Snapshot().AllowStoreControl {
		t.Fatal("AllowStoreControl must default to false")
	}
	resBlocked := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action: proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{
				AppID:          "rappi",
				Action:         proto.CommandActionCloseStore,
				Duration:       "rest_of_day",
				HumanConfirmed: true,
			},
		},
	})
	blockedSnap, ok := resBlocked.Payload.(proto.CoreSnapshot)
	if !ok {
		t.Fatalf("expected CoreSnapshot on HandleIPC, got %T", resBlocked.Payload)
	}
	if blockedSnap.LastFocusToast == nil || !strings.Contains(*blockedSnap.LastFocusToast, "apagado") {
		t.Fatalf("expected disabled store control toast, got %v", blockedSnap.LastFocusToast)
	}
	takeNone := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    "ext-1",
			ChromeProfile:  "Default",
			PortInstanceID: "win-1",
			Payload:        proto.NmPayloadTakeCommands,
		},
	}).Payload.(proto.ExtCommandsPayload).Commands
	if len(takeNone) != 0 {
		t.Fatalf("expected 0 commands when allow_store_control=false, got %+v", takeNone)
	}
	svc.HandleNmMessage(proto.NmMessage{
		ExtensionID:   "ext-1",
		ChromeProfile: "Default",
		Payload:       proto.NmPayloadPortalStoreClosed,
		PortalStoreClosed: &proto.PortalStoreClosedPayload{
			AppID:  "rappi",
			Closed: true,
		},
	})
	if flushed := svc.FlushCRMPauses(context.Background()); flushed != 0 {
		t.Fatalf("expected 0 CRM pauses flushed while disabled, got %d", flushed)
	}

	// 2. SyncPolicy enciende allow_store_control e inyecta nombre del realm ("Pastelería Demo").
	pol := proto.DefaultRemotePolicy()
	pol.Version = 2
	pol.AllowStoreControl = true
	pol.Realm = &proto.RealmProfile{ID: "demo", Name: "Pastelería Demo"}
	syncRes := svc.ExecuteControlCommand(proto.ControlCommandPayload{
		Command: proto.ControlCommandSyncPolicy,
		Payload: pol,
	}, false)
	if !syncRes.Ok {
		t.Fatalf("SyncPolicy failed: %+v", syncRes)
	}
	if !svc.Snapshot().AllowStoreControl {
		t.Fatal("expected AllowStoreControl=true after SyncPolicy")
	}

	// Latido con ventana lista, port_instance_id y ambas apps sanas.
	svc.HandleNmMessage(proto.NmMessage{
		ExtensionID:    "ext-1",
		ChromeProfile:  "Default",
		PortInstanceID: "win-1",
		Payload:        proto.NmPayloadHeartbeat,
		Heartbeat: &proto.HeartbeatPayload{
			ChromeRunning:         true,
			ExtensionVersion:      "1.6.6",
			StoreControlReadyApps: []string{"rappi"},
			OpenTabApps:           []string{"rappi", "pedidosya"},
		},
	})
	svc.HandleNmMessage(proto.NmMessage{
		ExtensionID:    "ext-1",
		ChromeProfile:  "Default",
		PortInstanceID: "win-1",
		Payload:        proto.NmPayloadAppRead,
		AppRead: &proto.AppReadPayload{
			AppID:            "pedidosya",
			ExtensionVersion: "1.6.6",
		},
	})

	// Duración inválida debe rechazarse; "until:18:30" debe validarse.
	badDurRes := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action: proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{
				AppID:          "rappi",
				Action:         proto.CommandActionCloseStore,
				Duration:       "toda_la_semana",
				HumanConfirmed: true,
			},
		},
	})
	badDurSnap := badDurRes.Payload.(proto.CoreSnapshot)
	if badDurSnap.LastFocusToast == nil || !strings.Contains(*badDurSnap.LastFocusToast, "Duración no permitida") {
		t.Fatalf("expected invalid duration toast, got %v", badDurSnap.LastFocusToast)
	}
	takeBad := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    "ext-1",
			ChromeProfile:  "Default",
			PortInstanceID: "win-1",
			Payload:        proto.NmPayloadTakeCommands,
		},
	}).Payload.(proto.ExtCommandsPayload).Commands
	if len(takeBad) != 0 {
		t.Fatalf("expected 0 queued commands for invalid duration, got %+v", takeBad)
	}

	// Cerrar tienda real por el resto del día (2 clics humanos confirmados).
	closeAck := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action: proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{
				AppID:          "rappi",
				Action:         proto.CommandActionCloseStore,
				Duration:       "rest_of_day",
				HumanConfirmed: true,
			},
		},
	})
	if closeAck.Response == proto.IpcResponseError {
		t.Fatalf("SetPortalStoreState close failed: %#v", closeAck.Payload)
	}

	takeRes := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    "ext-1",
			ChromeProfile:  "Default",
			PortInstanceID: "win-1",
			Payload:        proto.NmPayloadTakeCommands,
		},
	})
	cmdsPayload, ok := takeRes.Payload.(proto.ExtCommandsPayload)
	if !ok || len(cmdsPayload.Commands) != 1 {
		t.Fatalf("expected 1 queued command, got %#v", takeRes.Payload)
	}
	cmd := cmdsPayload.Commands[0]
	if cmd.Action != proto.CommandActionCloseStore || cmd.Params == nil || cmd.Params.Duration != "rest_of_day" {
		t.Fatalf("unexpected queued command: %+v", cmd)
	}

	// Extensión confirma cierre verificado en el portal mock.
	detail := "tienda cerrada en mock"
	svc.HandleNmMessage(proto.NmMessage{
		ExtensionID:    "ext-1",
		ChromeProfile:  "Default",
		PortInstanceID: "win-1",
		Payload:        proto.NmPayloadCommandResult,
		CommandResult: &proto.CommandResultPayload{
			CmdID:              cmd.CmdID,
			Ok:                 true,
			Detail:             &detail,
			StoreState:         "closed",
			VerifiedFromPortal: true,
			ReopensAt:          "2026-12-15T06:00:00-05:00",
			LatencyMs:          95,
		},
	})

	svc.FlushRingBuffer(context.Background())

	// Verifica aviso no-error a Visor Perú y aviso al CRM.
	events := cloud.snapshotEvents()
	foundNotice := false
	for _, ev := range events {
		if app, ok := ev.Apps["rappi"]; ok && app.Capture == proto.CaptureStatusClosed {
			if ev.Incident != nil || app.State != proto.AgentStateAllClear {
				t.Fatalf("expected non-error ALL_CLEAR app state for store closed, got ev.State=%v app=%+v incident=%v", ev.State, app, ev.Incident)
			}
			foundNotice = true
		}
	}
	if !foundNotice {
		t.Fatalf("expected Visor telemetry event with rappi CaptureStatusClosed, got %+v", events)
	}

	snap := svc.Snapshot()
	if snap.RecentSent == nil || !strings.Contains(snap.RecentSent[0].SummaryEs, "Pastelería Demo") || !strings.Contains(snap.RecentSent[0].SummaryEs, "no es una falla") {
		t.Fatalf("expected informative non-error summary mentioning Pastelería Demo and 'no es una falla', got %+v", snap.RecentSent)
	}

	crmMu.Lock()
	if len(crmNotices) != 1 || crmNotices[0].Conector != "rappi" || !crmNotices[0].Pausado || !crmNotices[0].TiendaCerrada || crmNotices[0].Por != "gato" || crmAuths[0] != "Bearer crm-token-demo" {
		crmMu.Unlock()
		t.Fatalf("unexpected CRM notices after close: %+v auths=%+v", crmNotices, crmAuths)
	}
	crmStatus = http.StatusNoContent // simula interruptor CRM apagado -> 204 sin reintentos
	crmMu.Unlock()

	// 3. Reabrir tienda verificada -> despausa CRM y acepta 204 sin fallo.
	reopenAck := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action: proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{
				AppID:          "rappi",
				Action:         proto.CommandActionOpenStore,
				HumanConfirmed: true,
			},
		},
	})
	if reopenAck.Response == proto.IpcResponseError {
		t.Fatalf("open_store ack error: %#v", reopenAck.Payload)
	}
	takeReopen := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    "ext-1",
			ChromeProfile:  "Default",
			PortInstanceID: "win-1",
			Payload:        proto.NmPayloadTakeCommands,
		},
	})
	reopenCmds := takeReopen.Payload.(proto.ExtCommandsPayload).Commands
	if len(reopenCmds) != 1 || reopenCmds[0].Action != proto.CommandActionOpenStore {
		t.Fatalf("expected open_store command, got %+v", reopenCmds)
	}
	svc.HandleNmMessage(proto.NmMessage{
		ExtensionID:    "ext-1",
		ChromeProfile:  "Default",
		PortInstanceID: "win-1",
		Payload:        proto.NmPayloadCommandResult,
		CommandResult: &proto.CommandResultPayload{
			CmdID:              reopenCmds[0].CmdID,
			Ok:                 true,
			StoreState:         "open",
			VerifiedFromPortal: true,
		},
	})
	svc.FlushRingBuffer(context.Background())

	crmMu.Lock()
	if len(crmNotices) != 2 || crmNotices[1].Pausado || !crmNotices[1].TiendaReabierta {
		crmMu.Unlock()
		t.Fatalf("expected reopen CRM notice at index 1, got %+v", crmNotices)
	}
	crmStatus = http.StatusOK
	crmMu.Unlock()

	// 4. Cierre con until:18:30 seguido de rollover al día siguiente (reloj simulado):
	// debe resetear todo el estado cerrado sin emitir órdenes automáticas al portal.
	untilAck := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action: proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{
				AppID:          "rappi",
				Action:         proto.CommandActionCloseStore,
				Duration:       "until:18:30",
				HumanConfirmed: true,
			},
		},
	})
	if untilAck.Response == proto.IpcResponseError {
		t.Fatalf("until:18:30 close ack error: %#v", untilAck.Payload)
	}
	takeUntil := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    "ext-1",
			ChromeProfile:  "Default",
			PortInstanceID: "win-1",
			Payload:        proto.NmPayloadTakeCommands,
		},
	}).Payload.(proto.ExtCommandsPayload).Commands
	svc.HandleNmMessage(proto.NmMessage{
		ExtensionID:    "ext-1",
		ChromeProfile:  "Default",
		PortInstanceID: "win-1",
		Payload:        proto.NmPayloadCommandResult,
		CommandResult: &proto.CommandResultPayload{
			CmdID:              takeUntil[0].CmdID,
			Ok:                 true,
			StoreState:         "closed",
			VerifiedFromPortal: true,
		},
	})

	// Cambia calendario a 2026-12-15 09:05 sin volver a cerrar tienda.
	clk.Advance(uint64(18 * time.Hour / time.Millisecond))
	clk.SetLocalDateYMD("2026-12-15")
	clk.SetLocalHourMinute(9, 5)

	svc.HandleNmMessage(proto.NmMessage{
		ExtensionID:    "ext-1",
		ChromeProfile:  "Default",
		PortInstanceID: "win-1",
		Payload:        proto.NmPayloadHeartbeat,
		Heartbeat: &proto.HeartbeatPayload{
			ChromeRunning:    true,
			ExtensionVersion: "1.6.6",
			OpenTabApps:      []string{"rappi"},
		},
	})
	svc.RunPeriodicTick()

	afterRollover := svc.Snapshot()
	for _, app := range afterRollover.Apps {
		if app.AppID == "rappi" {
			if app.PortalStoreClosed || app.DisabledToday || app.StoreActionStatus != "idle" || app.StoreVerifiedState != "" {
				t.Fatalf("rappi stale store state leaked into next day: %+v", app)
			}
		}
	}

	pendingNextDay := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    "ext-1",
			ChromeProfile:  "Default",
			PortInstanceID: "win-1",
			Payload:        proto.NmPayloadTakeCommands,
		},
	}).Payload.(proto.ExtCommandsPayload).Commands
	if len(pendingNextDay) != 0 {
		t.Fatalf("expected 0 automatic portal commands on day rollover, got %+v", pendingNextDay)
	}
}
