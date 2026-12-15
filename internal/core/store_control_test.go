package core

import (
	"encoding/json"
	"runtime"
	"strings"
	"testing"

	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
)

const saneBaseWallMs uint64 = 1_765_130_000_000 // 2026-12-07

func newStoreControlSvc(t *testing.T, tag string) (*CoreService, *probes.FakeClock) {
	t.Helper()
	dir := tempDir(t, tag)
	clk := probes.NewFakeClock(saneBaseWallMs, 14, 0)
	clk.SetLocalDateYMD("2026-12-07")
	svc, err := OpenWithDeps(Config{
		NodeID:                "estacion-test-1",
		DataDir:               dir,
		WorkerURL:             "http://127.0.0.1:1",
		AllowStoreControlDemo: true,
	}, clk, nil)
	if err != nil {
		t.Fatalf("OpenWithDeps: %v", err)
	}
	return svc, clk
}

func sendReadyHeartbeat(t *testing.T, svc *CoreService, extID, prof, portID string, readyApps []string) {
	t.Helper()
	resp := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    extID,
			ChromeProfile:  prof,
			PortInstanceID: portID,
			Payload:        proto.NmPayloadHeartbeat,
			Heartbeat: &proto.HeartbeatPayload{
				ChromeRunning:         true,
				ExtensionVersion:      "1.6.4",
				StoreControlReadyApps: readyApps,
			},
		},
	})
	if resp.Response != proto.IpcResponseAck {
		t.Fatalf("heartbeat failed: %+v", resp)
	}
}

func takeCmdsFromPort(t *testing.T, svc *CoreService, extID, prof, portID string) []proto.CommandV1 {
	t.Helper()
	resp := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    extID,
			ChromeProfile:  prof,
			PortInstanceID: portID,
			Payload:        proto.NmPayloadTakeCommands,
		},
	})
	if resp.Response != proto.IpcResponseCommands {
		t.Fatalf("take_commands: %+v", resp)
	}
	p, _ := resp.Payload.(proto.ExtCommandsPayload)
	return p.Commands
}

func findAppView(snap proto.CoreSnapshot, appID string) (proto.AppView, bool) {
	for _, a := range snap.Apps {
		if a.AppID == appID {
			return a, true
		}
	}
	return proto.AppView{}, false
}

// 1. Cierre + relectura verificada + reapertura + auditoría.
func TestStoreControlCloseVerifyAndReopen(t *testing.T) {
	t.Parallel()
	svc, clk := newStoreControlSvc(t, "sc-happy")
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-conectores", []string{"rappi"})

	resp := svc.HandleIPC(proto.IpcRequestPayload{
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
	snap := resp.Payload.(proto.CoreSnapshot)
	if !snap.AllowStoreControl {
		t.Fatal("AllowStoreControl should be true")
	}
	av, ok := findAppView(snap, "rappi")
	if !ok || av.StoreActionStatus != "in_flight" {
		t.Fatalf("expected in_flight, got %+v", av)
	}

	cmds := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-conectores")
	if len(cmds) != 1 || cmds[0].Action != proto.CommandActionCloseStore {
		t.Fatalf("expected 1 close_store command, got %+v", cmds)
	}

	clk.Advance(1200)
	resResp := svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    testExtID,
			ChromeProfile:  testProfile,
			PortInstanceID: "port-conectores",
			Payload:        proto.NmPayloadCommandResult,
			CommandResult: &proto.CommandResultPayload{
				CmdID:              cmds[0].CmdID,
				Ok:                 true,
				StoreState:         "closed",
				VerifiedFromPortal: true,
				ReopensAt:          "2026-12-08T09:00:00-05:00",
				Detail:             ptrOf("cerrada hasta mañana"),
			},
		},
	})
	if resResp.Response != proto.IpcResponseAck {
		t.Fatalf("expected ack, got %+v", resResp)
	}

	snap = svc.Snapshot()
	av, _ = findAppView(snap, "rappi")
	if av.StoreActionStatus != "verified_closed" || av.StoreVerifiedState != "closed" || !av.PortalStoreClosed {
		t.Fatalf("expected verified_closed, got %+v", av)
	}
	if len(snap.RecentSent) < 2 {
		t.Fatalf("expected audit events in RecentSent, got %d", len(snap.RecentSent))
	}

	// Reabrir
	svc.HandleIPC(proto.IpcRequestPayload{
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
	cmds = takeCmdsFromPort(t, svc, testExtID, testProfile, "port-conectores")
	if len(cmds) != 1 || cmds[0].Action != proto.CommandActionOpenStore {
		t.Fatalf("expected 1 open_store command, got %+v", cmds)
	}
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID:    testExtID,
			ChromeProfile:  testProfile,
			PortInstanceID: "port-conectores",
			Payload:        proto.NmPayloadCommandResult,
			CommandResult: &proto.CommandResultPayload{
				CmdID:              cmds[0].CmdID,
				Ok:                 true,
				StoreState:         "open",
				VerifiedFromPortal: true,
			},
		},
	})
	av, _ = findAppView(svc.Snapshot(), "rappi")
	if av.StoreActionStatus != "verified_open" || av.StoreVerifiedState != "open" || av.PortalStoreClosed {
		t.Fatalf("expected verified_open, got %+v", av)
	}
}

// 2. Falso positivo: extensión dice ok=true pero portal sigue open o sin verificar.
func TestStoreControlVerifyMismatchDefense(t *testing.T) {
	t.Parallel()
	svc, _ := newStoreControlSvc(t, "sc-mismatch")
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-1", []string{"pedidosya"})

	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{AppID: "pedidosya", Action: proto.CommandActionCloseStore, HumanConfirmed: true},
		},
	})
	cmds := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-1")
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID: testExtID, ChromeProfile: testProfile, PortInstanceID: "port-1",
			Payload: proto.NmPayloadCommandResult,
			CommandResult: &proto.CommandResultPayload{
				CmdID: cmds[0].CmdID, Ok: true, StoreState: "open", VerifiedFromPortal: true,
			},
		},
	})
	av, _ := findAppView(svc.Snapshot(), "pedidosya")
	if av.StoreActionStatus != "unverified_error" || av.PortalStoreClosed {
		t.Fatalf("expected unverified_error on mismatch, got %+v", av)
	}
}

// 3. Suspensión de laptop: AdvanceWallOnly congela monótono -> aborta orden en vuelo y marca stale.
func TestStoreControlSleepWakeAbortsInFlightAndMarksStale(t *testing.T) {
	t.Parallel()
	svc, clk := newStoreControlSvc(t, "sc-sleep")
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-1", []string{"rappi", "pedidosya"})

	// Primero verificamos un estado en pedidosya para comprobar que quede stale tras despertar.
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{AppID: "pedidosya", Action: proto.CommandActionCloseStore, HumanConfirmed: true},
		},
	})
	c0 := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-1")
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestNm,
		Payload: proto.NmMessage{
			ExtensionID: testExtID, ChromeProfile: testProfile, PortInstanceID: "port-1",
			Payload:       proto.NmPayloadCommandResult,
			CommandResult: &proto.CommandResultPayload{CmdID: c0[0].CmdID, Ok: true, StoreState: "closed", VerifiedFromPortal: true},
		},
	})

	// Ahora encolamos rappi y la laptop se suspende 60 s (pared avanza, monótono congelado).
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{AppID: "rappi", Action: proto.CommandActionCloseStore, HumanConfirmed: true},
		},
	})
	clk.AdvanceWallOnly(60_000)

	cmds := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-1")
	if len(cmds) != 0 {
		t.Fatalf("suspended command must never be delivered after wake, got %+v", cmds)
	}
	snap := svc.Snapshot()
	avRappi, _ := findAppView(snap, "rappi")
	if avRappi.StoreActionStatus != "unverified_error" || !avRappi.StoreStateStale {
		t.Fatalf("expected unverified_error + stale on rappi, got %+v", avRappi)
	}
	avPY, _ := findAppView(snap, "pedidosya")
	if !avPY.StoreStateStale || avPY.StoreActionStatus != "stale_after_wake" {
		t.Fatalf("expected pedidosya marked stale_after_wake, got %+v", avPY)
	}
}

// 4. Fallo de pila CMOS (año 2000) y retroceso brusco.
func TestStoreControlCMOSClockFailure(t *testing.T) {
	t.Parallel()
	svc, clk := newStoreControlSvc(t, "sc-cmos")
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-1", []string{"rappi"})

	clk.SetWallMs(946_684_800_000) // 2000-01-01
	svc.RunPeriodicTick()

	snap := svc.Snapshot()
	if snap.ClockWarning != "CLOCK_UNSAFE_CMOS" {
		t.Fatalf("expected CLOCK_UNSAFE_CMOS, got %q", snap.ClockWarning)
	}
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{AppID: "rappi", Action: proto.CommandActionCloseStore, HumanConfirmed: true},
		},
	})
	if cmds := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-1"); len(cmds) != 0 {
		t.Fatalf("must not enqueue store command with corrupt CMOS clock, got %+v", cmds)
	}
}

// 5. Cambio de día calendario tras suspensión limpia silencio local sin tocar portales.
func TestStoreControlCalendarRolloverClearsLocalMute(t *testing.T) {
	t.Parallel()
	svc, clk := newStoreControlSvc(t, "sc-rollover")
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-1", []string{"rappi"})

	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload:     proto.CaraCommandPayload{Action: proto.CaraCommandToggleAppDisabledToday, Payload: proto.ToggleAppDisabledTodayPayload{AppID: "rappi", Disabled: true}},
	})
	if len(svc.Snapshot().Prefs.DisabledAppsToday) != 1 {
		t.Fatal("expected rappi disabled today")
	}

	clk.Advance(10 * 3600 * 1000)
	clk.SetLocalDateYMD("2026-12-08")
	svc.RunPeriodicTick()

	if got := len(svc.Snapshot().Prefs.DisabledAppsToday); got != 0 {
		t.Fatalf("expected DisabledAppsToday cleared on new day, got %d", got)
	}
	if cmds := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-1"); len(cmds) != 0 {
		t.Fatalf("rollover must never send commands to portals, got %+v", cmds)
	}
}

// 6. Doble Chrome: solo el puerto con la pestaña lista recibe la orden.
func TestStoreControlRoutingToConnectorWindowOnly(t *testing.T) {
	t.Parallel()
	svc, _ := newStoreControlSvc(t, "sc-dual-chrome")
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-principal", []string{})
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-conectores", []string{"rappi"})

	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{AppID: "rappi", Action: proto.CommandActionCloseStore, HumanConfirmed: true},
		},
	})
	if wrong := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-principal"); len(wrong) != 0 {
		t.Fatalf("main Chrome must not steal command, got %+v", wrong)
	}
	right := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-conectores")
	if len(right) != 1 || right[0].AppID != "rappi" {
		t.Fatalf("expected command delivered to connector window, got %+v", right)
	}
}

// 7 & 8. Sin puerto listo y timeout a 18 s sin respuesta.
func TestStoreControlNoReadyWindowAndTimeout(t *testing.T) {
	t.Parallel()
	svc, clk := newStoreControlSvc(t, "sc-timeout")

	// Sin puerto listo -> rechazo inmediato.
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{AppID: "rappi", Action: proto.CommandActionCloseStore, HumanConfirmed: true},
		},
	})
	av, _ := findAppView(svc.Snapshot(), "rappi")
	if av.StoreActionStatus != "unverified_error" {
		t.Fatalf("expected immediate error without ready port, got %+v", av)
	}

	// Con puerto listo pero sin respuesta -> timeout a 18 s.
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-1", []string{"rappi"})
	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{AppID: "rappi", Action: proto.CommandActionCloseStore, HumanConfirmed: true},
		},
	})
	_ = takeCmdsFromPort(t, svc, testExtID, testProfile, "port-1")
	clk.Advance(19_000)
	svc.RunPeriodicTick()

	av, _ = findAppView(svc.Snapshot(), "rappi")
	if av.StoreActionStatus != "unverified_error" || !strings.Contains(av.StoreActionDetail, "no respondió") {
		t.Fatalf("expected timeout unverified_error, got %+v", av)
	}
}

// 9. Seguridad C3/C6: sin confirmación humana se rechaza; ControlCommand no acepta close_store.
func TestStoreControlSecurityBoundaries(t *testing.T) {
	t.Parallel()
	svc, _ := newStoreControlSvc(t, "sc-sec")
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-1", []string{"rappi"})

	svc.HandleIPC(proto.IpcRequestPayload{
		RequestType: proto.IpcRequestCara,
		Payload: proto.CaraCommandPayload{
			Action:  proto.CaraCommandSetPortalStoreState,
			Payload: proto.SetPortalStoreStatePayload{AppID: "rappi", Action: proto.CommandActionCloseStore, HumanConfirmed: false},
		},
	})
	if cmds := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-1"); len(cmds) != 0 {
		t.Fatalf("expected 0 commands without human confirmation")
	}

	var ctrl proto.ControlCommandPayload
	if err := json.Unmarshal([]byte(`{"cmd":"close_store","payload":{"app_id":"rappi"}}`), &ctrl); err == nil {
		t.Fatal("ControlCommandPayload must reject close_store from cloud")
	}
}

// 10. Presupuesto de RAM y cero fugas de goroutines en 1000 ciclos.
func TestStoreControlBoundedMemoryAndNoGoroutineLeaks(t *testing.T) {
	t.Parallel()
	svc, clk := newStoreControlSvc(t, "sc-ram")
	sendReadyHeartbeat(t, svc, testExtID, testProfile, "port-1", []string{"rappi", "pedidosya"})
	gBefore := runtime.NumGoroutine()

	for i := 0; i < 1000; i++ {
		app := "rappi"
		if i%2 == 1 {
			app = "pedidosya"
		}
		svc.HandleIPC(proto.IpcRequestPayload{
			RequestType: proto.IpcRequestCara,
			Payload: proto.CaraCommandPayload{
				Action:  proto.CaraCommandSetPortalStoreState,
				Payload: proto.SetPortalStoreStatePayload{AppID: app, Action: proto.CommandActionCloseStore, HumanConfirmed: true},
			},
		})
		cmds := takeCmdsFromPort(t, svc, testExtID, testProfile, "port-1")
		for _, c := range cmds {
			svc.HandleIPC(proto.IpcRequestPayload{
				RequestType: proto.IpcRequestNm,
				Payload: proto.NmMessage{
					ExtensionID: testExtID, ChromeProfile: testProfile, PortInstanceID: "port-1",
					Payload:       proto.NmPayloadCommandResult,
					CommandResult: &proto.CommandResultPayload{CmdID: c.CmdID, Ok: true, StoreState: "closed", VerifiedFromPortal: true},
				},
			})
		}
		clk.Advance(100)
	}
	svc.RunPeriodicTick()

	svc.mu.Lock()
	extLen := len(svc.inner.extCmds)
	stLen := len(svc.inner.storeStates)
	svc.mu.Unlock()
	if extLen != 0 {
		t.Errorf("expected extCmds empty, got %d", extLen)
	}
	if stLen > 2 {
		t.Errorf("expected storeStates <= 2, got %d", stLen)
	}
	gAfter := runtime.NumGoroutine()
	if gAfter > gBefore+2 {
		t.Errorf("possible goroutine leak: before=%d after=%d", gBefore, gAfter)
	}
}
