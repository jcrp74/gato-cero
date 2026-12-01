package core

import (
	"encoding/json"

	"gato-cero-go/internal/proto"
)

// runDemoScene ejecuta una escena de demostración QA sobre el estado interno.
func (g *coreInner) runDemoScene(scene proto.DemoScene) {
	nowMs := g.nowMs()
	g.lastNegativeControlNote = nil

	if scene != proto.DemoSceneHealthyReset && scene != proto.DemoSceneDeployVerifiedFish {
		g.activeNotice = nil
		g.lastFocusToast = nil
		g.focusToastCmdID = ""
		if scene != proto.DemoSceneNetworkFlapLong5m {
			g.simulatedOffline = false
			_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindNetworkStatus, NetworkStatus: &proto.SignalNetworkStatus{Online: true}})
		}
		if (scene != proto.DemoSceneWorkerAsleep && scene != proto.DemoSceneNetworkFlapShort15s && scene != proto.DemoSceneStoreClosed) || g.engine.GlobalState() != proto.AgentStateHealthy {
			if scene != proto.DemoSceneStoreClosed {
				g.prefs.StoreClosedToday = false
			}
			_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindReset})
			g.resetSimTabs()
		}
	}

	switch scene {
	case proto.DemoSceneHealthyReset:
		g.simulatedOffline = false
		g.demoOverrideQuietHours = false
		g.prefs.StoreClosedToday = false
		g.prefs.DisabledAppsToday = []string{}
		g.savePrefs()
		g.activeNotice = nil
		g.activeIssue = nil
		g.lastFocusToast = nil
		g.focusToastCmdID = ""
		g.snoozeUntilMs = nil
		g.resetSimTabs()
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindReset})
		g.recordEvent(nowMs, proto.EventSourceStartupCheck, nil, "Chequeo limpio: PedidosYa y Rappi al día")

	case proto.DemoSceneRecovering:
		g.simulatedOffline = false
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindExtensionPingResult, ExtensionPingResult: &proto.SignalExtensionPingResult{Ok: false, WorkerAsleep: false}})

	case proto.DemoSceneWorkerStall:
		g.simulatedOffline = false
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindExtensionPingResult, ExtensionPingResult: &proto.SignalExtensionPingResult{Ok: false, WorkerAsleep: false}})
		g.clockOffsetMs += 5000
		_ = g.engine.Process(g.nowMs(), proto.Signal{Kind: proto.SignalKindExtensionPingResult, ExtensionPingResult: &proto.SignalExtensionPingResult{Ok: false, WorkerAsleep: false}})
		g.clockOffsetMs += 6000
		t3 := g.nowMs()
		out := g.engine.Process(t3, proto.Signal{Kind: proto.SignalKindExtensionPingResult, ExtensionPingResult: &proto.SignalExtensionPingResult{Ok: false, WorkerAsleep: false}})
		if out.EmittedIncident != nil {
			g.recordEvent(t3, proto.EventSourceProactiveWatchdog, out.EmittedIncident, "Extensión sin respuesta (WORKER_STALL) — gato cazando")
		}

	case proto.DemoSceneWorkerAsleep:
		g.simulatedOffline = false
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindExtensionPingResult, ExtensionPingResult: &proto.SignalExtensionPingResult{Ok: false, WorkerAsleep: true}})
		g.lastNegativeControlNote = ptrStr("Control negativo: Service Worker MV3 en reposo normal (0 alertas).")

	case proto.DemoSceneCaptureRot:
		g.simulatedOffline = false
		g.demoOverrideQuietHours = true
		g.prefs.StoreClosedToday = false
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindQuietHoursStatus, QuietHoursStatus: &proto.SignalQuietHoursStatus{Active: false}})
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindStoreClosedToday, StoreClosedToday: &proto.SignalStoreClosedToday{Closed: false}})
		rawURL := "https://partner.pedidosya.com/v2/orders/987654321?token=secret_abc&phone=999888777"
		rawShape := json.RawMessage(`{"orders":[{"id":"ORD-9912345","customer_name":"María Perez","phone":"999888777","total":45.50,"status":"NEW"}]}`)
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindCaptureRotObserved, CaptureRotObserved: &proto.SignalCaptureRotObserved{AppID: "pedidosya", URLPath: rawURL, CaptureShape: rawShape, ExtensionVersion: ptrStr("1.4.5")}})
		g.clockOffsetMs += 2000
		t2 := g.nowMs()
		out := g.engine.Process(t2, proto.Signal{Kind: proto.SignalKindCaptureRotObserved, CaptureRotObserved: &proto.SignalCaptureRotObserved{AppID: "pedidosya", URLPath: rawURL, CaptureShape: rawShape, ExtensionVersion: ptrStr("1.4.5")}})
		if out.EmittedIncident != nil {
			g.recordEvent(t2, proto.EventSourceProactiveWatchdog, out.EmittedIncident, "Cambio de formato detectado en PedidosYa (CAPTURE_ROT sanitizado)")
		}

	case proto.DemoSceneNetworkFlapShort15s:
		g.simulatedOffline = false
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindNetworkStatus, NetworkStatus: &proto.SignalNetworkStatus{Online: false}})
		g.clockOffsetMs += 15000
		t1 := g.nowMs()
		_ = g.engine.Process(t1, proto.Signal{Kind: proto.SignalKindTick})
		_ = g.engine.Process(t1, proto.Signal{Kind: proto.SignalKindNetworkStatus, NetworkStatus: &proto.SignalNetworkStatus{Online: true}})
		g.lastNegativeControlNote = ptrStr("Control negativo: microcorte de red de 15 s absorbido (0 alertas).")

	case proto.DemoSceneNetworkFlapLong5m:
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindNetworkStatus, NetworkStatus: &proto.SignalNetworkStatus{Online: false}})
		g.clockOffsetMs += 300000
		t1 := g.nowMs()
		_ = g.engine.Process(t1, proto.Signal{Kind: proto.SignalKindTick})
		g.simulatedOffline = true
		g.recordEvent(t1, proto.EventSourceProactiveWatchdog, nil, "Sin conexión por 5 min — evento encolado en ring buffer local")

	case proto.DemoSceneAuthWall:
		g.simulatedOffline = false
		g.prefs.StoreClosedToday = false
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindStoreClosedToday, StoreClosedToday: &proto.SignalStoreClosedToday{Closed: false}})
		g.snoozeUntilMs = nil
		for i := range g.simTabs {
			if g.simTabs[i].AppID == "pedidosya" {
				g.simTabs[i].AuthWall = true
				g.simTabs[i].URLPath = "/login"
				g.simTabs[i].Focused = false
			}
		}
		out := g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindAuthWallDetected, AuthWallDetected: &proto.SignalAuthWallDetected{AppID: "pedidosya", StatusCode: ptrU16(401), URLPath: "/login?redirect=/orders", ExtensionVersion: ptrStr("1.4.5")}})
		if out.EmittedIncident != nil {
			g.recordEvent(nowMs, proto.EventSourceProactiveWatchdog, out.EmittedIncident, "PedidosYa pidió iniciar sesión (NEEDS_HUMAN)")
		}

	case proto.DemoSceneTabOrphaned:
		g.simulatedOffline = false
		g.demoOverrideQuietHours = true
		g.prefs.StoreClosedToday = false
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindQuietHoursStatus, QuietHoursStatus: &proto.SignalQuietHoursStatus{Active: false}})
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindStoreClosedToday, StoreClosedToday: &proto.SignalStoreClosedToday{Closed: false}})
		out := g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindTabOrphaned, TabOrphaned: &proto.SignalTabOrphaned{AppID: "pedidosya", ExtensionVersion: ptrStr("1.4.5")}})
		if out.EmittedIncident != nil {
			g.recordEvent(nowMs, proto.EventSourceProactiveWatchdog, out.EmittedIncident, "Pestaña de PedidosYa desacoplada tras recarga (TAB_ORPHANED)")
		}

	case proto.DemoSceneStoreClosed:
		g.prefs.StoreClosedToday = true
		g.savePrefs()
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindStoreClosedToday, StoreClosedToday: &proto.SignalStoreClosedToday{Closed: true}})
		g.lastNegativeControlNote = ptrStr("Control negativo: tienda cerrada hoy declarada (0 alertas).")

	case proto.DemoSceneUserReport:
		g.simulatedOffline = false
		out := g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindUserReport, UserReport: &proto.SignalUserReport{AppID: "pedidosya", Note: ptrStr("No entran pedidos en mostrador"), ExtensionVersion: ptrStr("1.4.5")}})
		if out.EmittedIncident != nil {
			g.recordEvent(nowMs, proto.EventSourceUserReport, out.EmittedIncident, "Reporte manual del mostrador: No entran pedidos")
		}

	case proto.DemoSceneDeployVerifiedFish:
		g.simulatedOffline = false
		g.recoverAllAppsWithTwoReads()
		var issueID *uint64
		if g.activeIssue != nil {
			v := g.activeIssue.IssueID
			issueID = &v
		} else {
			one := uint64(1)
			issueID = &one
		}
		noticeID := "fish-" + g.ulid.Generate(g.nowMs())
		g.deliverNotice(noticeID, issueID, "PedidosYa actualizado",
			"Ya arreglamos la lectura de PedidosYa. Los pedidos vuelven a entrar normal.",
			proto.NoticeKindFishDelivered,
			[]string{
				"Tus pedidos nuevos ya entran en automático.",
				"Si notas algo raro, toca 👎 y reabrimos el caso al instante.",
			}, true)
		t := g.nowMs()
		g.recordEvent(t, proto.EventSourceDeployVerification, nil, "Verificación post-despliegue exitosa (2 lecturas sanas) — pescado entregado")
	}
}

// recoverAllAppsWithTwoReads simula dos lecturas sanas consecutivas para todos los apps registrados.
func (g *coreInner) recoverAllAppsWithTwoReads() {
	nowMs := g.nowMs()
	_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindNetworkStatus, NetworkStatus: &proto.SignalNetworkStatus{Online: true}})
	_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindExtensionPingResult, ExtensionPingResult: &proto.SignalExtensionPingResult{Ok: true, LatencyMs: ptrU32(11), WorkerAsleep: false}})
	g.clockOffsetMs += 1000
	t2 := g.nowMs()
	_ = g.engine.Process(t2, proto.Signal{Kind: proto.SignalKindExtensionPingResult, ExtensionPingResult: &proto.SignalExtensionPingResult{Ok: true, LatencyMs: ptrU32(10), WorkerAsleep: false}})
	appIDs := make([]string, 0, len(g.engine.Apps()))
	for id := range g.engine.Apps() {
		appIDs = append(appIDs, id)
	}
	for _, id := range appIDs {
		_ = g.engine.Process(t2, proto.Signal{Kind: proto.SignalKindAppReadOk, AppReadOk: &proto.SignalAppReadOk{AppID: id, URLPath: ptrStr("/orders"), ExtensionVersion: ptrStr("1.4.6")}})
		_ = g.engine.Process(t2+500, proto.Signal{Kind: proto.SignalKindAppReadOk, AppReadOk: &proto.SignalAppReadOk{AppID: id, URLPath: ptrStr("/orders"), ExtensionVersion: ptrStr("1.4.6")}})
	}
	g.clockOffsetMs += 500
	for i := range g.simTabs {
		g.simTabs[i].AuthWall = false
		if g.simTabs[i].AppID == "pedidosya" {
			g.simTabs[i].URLPath = "/orders"
		}
	}
}

// ptrStr devuelve un puntero a la cadena dada.
func ptrStr(s string) *string { return &s }

// ptrU16 devuelve un puntero a un uint16.
func ptrU16(v uint16) *uint16 { return &v }

// ptrU32 devuelve un puntero a un uint32.
func ptrU32(v uint32) *uint32 { return &v }
