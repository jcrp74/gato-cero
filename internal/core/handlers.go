package core

import (
	"context"
	"fmt"
	"strings"

	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/reporter"
)

// HandleIPC despacha una petición IPC unificada según su tipo.
func (s *CoreService) HandleIPC(req proto.IpcRequestPayload) proto.IpcResponsePayload {
	switch req.RequestType {
	case proto.IpcRequestCara:
		c, _ := req.Payload.(proto.CaraCommandPayload)
		return s.handleCara(c)
	case proto.IpcRequestNm:
		m, _ := req.Payload.(proto.NmMessage)
		return s.handleNm(m)
	case proto.IpcRequestSim:
		sim, _ := req.Payload.(proto.SimCommandPayload)
		return s.handleSim(sim)
	case proto.IpcRequestAdmin:
		a, _ := req.Payload.(proto.ControlCommandPayload)
		return s.handleAdmin(a)
	}
	return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "UNKNOWN", Message: "unknown request"}}
}

func (s *CoreService) handleCara(cmd proto.CaraCommandPayload) proto.IpcResponsePayload {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.inner
	nowMs := g.nowMs()
	if cmd.Action != proto.CaraCommandGetSnapshot {
		g.humanActivity = true // la persona está usando la tarjeta: la ventana de arranque ya no instala sola
	}
	nowMono := g.monoMs()
	g.detectWakeOrClockJump(nowMs, nowMono)
	g.checkCalendarRollover(nowMs)
	switch cmd.Action {
	case proto.CaraCommandGetSnapshot:
		g.sweepExtCmdsDual(nowMs, nowMono)
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandFocusExistingTab:
		p, _ := cmd.Payload.(proto.CaraFocusExistingTabPayload)
		norm := CanonicalAppID(p.AppID)
		g.ensureSimTab(norm)
		found := false
		for i := range g.simTabs {
			if strings.EqualFold(g.simTabs[i].AppID, norm) {
				g.simTabs[i].Focused = true
				found = true
				break
			}
		}
		if found {
			// La pestaña simulada (demo/escenas) se marca arriba; la real la enfoca la extensión
			// cuando gato-nm-host toma esta orden. El toast dice «Buscando…» hasta saber el resultado.
			g.enqueueFocusTab(norm, nowMs)
		} else {
			g.lastFocusToast = ptrOf("No encontré una pestaña de " + AppDisplayNameFor(g.policy, norm) + "; no abro portales por seguridad.")
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandSnoozeNeedsHuman:
		p, _ := cmd.Payload.(proto.SnoozeNeedsHumanPayload)
		g.snoozeUntilMs = ptrOf(nowMs + p.DurationSec*1000)
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandSubmitUserReport:
		p, _ := cmd.Payload.(proto.SubmitUserReportPayload)
		norm := CanonicalAppID(p.AppID)
		g.ensureLocalChannel(norm, nowMs)
		if p.SimulateOffline {
			_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindNetworkStatus, NetworkStatus: &proto.SignalNetworkStatus{Online: false}})
			g.clockOffsetMs += 25000
			_ = g.engine.Process(g.nowMs(), proto.Signal{Kind: proto.SignalKindTick})
			g.simulatedOffline = true
		}
		note := p.Chip.LabelEs()
		if p.Note != nil && *p.Note != "" {
			note += ": " + *p.Note
		}
		if cat := strings.TrimSpace(g.prefs.CatName); cat != "" {
			note = "[" + cat + "] " + note
		}
		tRep := g.nowMs()
		out := g.engine.Process(tRep, proto.Signal{Kind: proto.SignalKindUserReport, UserReport: &proto.SignalUserReport{AppID: norm, Note: ptrOf(note), ExtensionVersion: g.lastExtensionVersion}})
		g.recordEvent(tRep, proto.EventSourceUserReport, out.EmittedIncident, fmt.Sprintf("Reporte manual (%s) — %s", AppDisplayNameFor(g.policy, norm), note))
		snap := g.buildSnapshot()
		if !p.SimulateOffline {
			s.mu.Unlock()
			_ = s.FlushRingBuffer(context.Background())
			s.mu.Lock()
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: snap}
	case proto.CaraCommandSetPresenceMode:
		mode, _ := cmd.Payload.(proto.PresenceMode)
		g.prefs.PresenceMode = mode
		g.savePrefs()
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandUpdatePreferences:
		np, _ := cmd.Payload.(proto.UserPreferences)
		sc, dl := np.StoreClosedToday, np.DisabledAppsToday
		g.prefs = np
		g.savePrefs()
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindStoreClosedToday, StoreClosedToday: &proto.SignalStoreClosedToday{Closed: sc}})
		for id := range g.engine.Apps() {
			dis := false
			for _, a := range dl {
				if strings.EqualFold(a, id) {
					dis = true
					break
				}
			}
			_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindAppDisabledToday, AppDisabledToday: &proto.SignalAppDisabledToday{AppID: id, Disabled: dis}})
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandToggleStoreClosedToday:
		closed, _ := cmd.Payload.(bool)
		g.prefs.StoreClosedToday = closed
		if nowMs >= minSaneEpochMs {
			g.prefs.StoreClosedDate = g.localDateYMD(nowMs)
		}
		g.savePrefs()
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindStoreClosedToday, StoreClosedToday: &proto.SignalStoreClosedToday{Closed: closed}})
		g.lastNegativeControlNote = map[bool]*string{true: ptrOf("Tienda cerrada hoy: cero alertas mientras no atiendas."), false: nil}[closed]
		g.recordEvent(nowMs, proto.EventSourceUserReport, nil, "Declaración: tienda "+map[bool]string{true: "cerrada", false: "abierta"}[closed])
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandToggleAppDisabledToday:
		p, _ := cmd.Payload.(proto.ToggleAppDisabledTodayPayload)
		norm := CanonicalAppID(p.AppID)
		g.ensureLocalChannel(norm, nowMs)
		if p.Disabled {
			exists := false
			for _, a := range g.prefs.DisabledAppsToday {
				if a == norm {
					exists = true
					break
				}
			}
			if !exists {
				g.prefs.DisabledAppsToday = append(g.prefs.DisabledAppsToday, norm)
			}
		} else {
			var kept []string
			for _, a := range g.prefs.DisabledAppsToday {
				if a != norm {
					kept = append(kept, a)
				}
			}
			g.prefs.DisabledAppsToday = kept
		}
		if nowMs >= minSaneEpochMs {
			g.prefs.DisabledAppsDate = g.localDateYMD(nowMs)
		}
		g.savePrefs()
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindAppDisabledToday, AppDisabledToday: &proto.SignalAppDisabledToday{AppID: norm, Disabled: p.Disabled}})
		if !p.Disabled && !g.anyStoreClosed() {
			g.lastNegativeControlNote = nil
		}
		g.recordEvent(nowMs, proto.EventSourceUserReport, nil, fmt.Sprintf("%s %s hoy", AppDisplayNameFor(g.policy, norm), map[bool]string{true: "desactivado", false: "reactivado"}[p.Disabled]))
		if g.storeControlAllowed() && isCRMConnector(norm) {
			g.enqueueCRMPause(reporter.ConnectorPauseNotice{
				Conector: norm,
				Pausado:  p.Disabled,
				Por:      "gato",
				Quien:    g.config.NodeID,
			})
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandSetPortalStoreState:
		p, _ := cmd.Payload.(proto.SetPortalStoreStatePayload)
		g.enqueueStoreControl(p, nowMs, nowMono)
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandFeedbackFish:
		p, _ := cmd.Payload.(proto.FeedbackFishPayload)
		var issueID *uint64
		if p.IssueID != nil && *p.IssueID > 0 {
			issueID = p.IssueID
		} else if g.activeNotice != nil && g.activeNotice.IssueID != nil && *g.activeNotice.IssueID > 0 {
			issueID = g.activeNotice.IssueID
		} else if g.activeIssue != nil && g.activeIssue.IssueID > 0 {
			v := g.activeIssue.IssueID
			issueID = &v
		}
		if g.activeNotice != nil && g.activeNotice.NoticeID == p.NoticeID {
			g.activeNotice = nil
			g.promoteReadyNotices()
		}
		g.rateFishHistory(p.NoticeID, p.Helpful, nowMs)
		var comment *string
		if p.Comment != nil && strings.TrimSpace(*p.Comment) != "" {
			sanitizedComment := proto.SanitizeText(strings.TrimSpace(*p.Comment))
			comment = &sanitizedComment
		}
		var ev proto.TelemetryEvent
		if !p.Helpful {
			n := "Usuario marcó 👎: el problema continúa"
			if comment != nil {
				n = *comment
			}
			appID := "pedidosya"
			if g.activeIssue != nil && strings.TrimSpace(g.activeIssue.AppID) != "" {
				appID = g.activeIssue.AppID
			}
			out := g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindUserReport, UserReport: &proto.SignalUserReport{AppID: appID, Note: ptrOf(n), ExtensionVersion: g.lastExtensionVersion}})
			if g.activeIssue != nil {
				g.activeIssue.Status = "reopened"
			}
			ev = g.recordEvent(nowMs, proto.EventSourceUserReport, out.EmittedIncident, "Feedback 👎: reabriendo ("+n+")")
		} else {
			if g.activeIssue != nil {
				g.activeIssue.Status = "closed"
			}
			ev = g.recordEvent(nowMs, proto.EventSourceDeployVerification, nil, "Feedback 👍: todo funciona bien")
		}
		snap := g.buildSnapshot()
		if !g.simulatedOffline && s.worker != nil {
			s.mu.Unlock()
			_ = s.worker.SendFeedback(context.Background(), g.token, g.config.NodeID, reporter.FeedbackReport{NoticeID: p.NoticeID, IssueID: issueID, Helpful: p.Helpful, Comment: comment, Snapshot: ev})
			s.mu.Lock()
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: snap}
	case proto.CaraCommandInstallPendingUpdate:
		g.installPendingUpdateByClick()
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandDismissNotice:
		p, _ := cmd.Payload.(proto.DismissNoticePayload)
		if g.activeNotice != nil && g.activeNotice.NoticeID == p.NoticeID {
			g.activeNotice = nil
			g.promoteReadyNotices()
		}
		g.markFishReminded(p.NoticeID, nowMs)
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.CaraCommandTriggerDemoScene:
		scene, _ := cmd.Payload.(proto.DemoScene)
		g.runDemoScene(scene)
		snap := g.buildSnapshot()
		if !g.simulatedOffline {
			s.mu.Unlock()
			_ = s.FlushRingBuffer(context.Background())
			s.mu.Lock()
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: snap}
	}
	return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "UNKNOWN", Message: "unknown cara command"}}
}

func (s *CoreService) handleNm(msg proto.NmMessage) proto.IpcResponsePayload {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.inner
	if err := msg.ValidateOrigin(&g.policy); err != nil {
		return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "C9_UNAUTHORIZED_ORIGIN", Message: err.Error()}}
	}
	nowMs := g.nowMs()
	g.checkCalendarRollover(nowMs)
	var summary string
	var out proto.EngineOutput
	switch msg.Payload {
	case proto.NmPayloadHeartbeat:
		hb := msg.Heartbeat
		if hb == nil {
			return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "BAD_PAYLOAD", Message: "nil heartbeat"}}
		}
		g.rememberExtVersion(hb.ExtensionVersion)
		g.recordPortHeartbeat(msg, g.monoMs())
		_ = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindExtensionPingResult, ExtensionPingResult: &proto.SignalExtensionPingResult{Ok: hb.PingMs != nil && !hb.WorkerAsleep, LatencyMs: hb.PingMs, WorkerAsleep: hb.WorkerAsleep}})
		summary = "Latido de extensión Chrome"
	case proto.NmPayloadAppRead:
		ar := msg.AppRead
		if ar == nil {
			return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "BAD_PAYLOAD", Message: "nil app_read"}}
		}
		g.rememberExtVersion(ar.ExtensionVersion)
		norm := CanonicalAppID(ar.AppID)
		g.ensureLocalChannel(norm, nowMs)
		out = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindAppReadOk, AppReadOk: &proto.SignalAppReadOk{AppID: norm, URLPath: ar.URLPath, CaptureShape: ar.CaptureShape, ExtensionVersion: ptrOf(ar.ExtensionVersion)}})
		summary = "Lectura OK de " + AppDisplayNameFor(g.policy, norm)
	case proto.NmPayloadCaptureRot:
		cr := msg.CaptureRot
		if cr == nil {
			return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "BAD_PAYLOAD", Message: "nil capture_rot"}}
		}
		g.rememberExtVersion(cr.ExtensionVersion)
		norm := CanonicalAppID(cr.AppID)
		g.ensureLocalChannel(norm, nowMs)
		out = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindCaptureRotObserved, CaptureRotObserved: &proto.SignalCaptureRotObserved{AppID: norm, URLPath: cr.URLPath, CaptureShape: cr.CaptureShape, ExtensionVersion: ptrOf(cr.ExtensionVersion)}})
		summary = "Deriva de captura en " + AppDisplayNameFor(g.policy, norm)
	case proto.NmPayloadAuthWall:
		aw := msg.AuthWall
		if aw == nil {
			return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "BAD_PAYLOAD", Message: "nil auth_wall"}}
		}
		g.rememberExtVersion(aw.ExtensionVersion)
		norm := CanonicalAppID(aw.AppID)
		g.ensureLocalChannel(norm, nowMs)
		for i := range g.simTabs {
			if strings.EqualFold(g.simTabs[i].AppID, norm) {
				g.simTabs[i].AuthWall = true
				g.simTabs[i].URLPath = proto.SanitizeURLPath(aw.URLPath)
			}
		}
		out = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindAuthWallDetected, AuthWallDetected: &proto.SignalAuthWallDetected{AppID: norm, StatusCode: aw.HTTPStatus, URLPath: aw.URLPath, ExtensionVersion: ptrOf(aw.ExtensionVersion)}})
		summary = "Sesión vencida en " + AppDisplayNameFor(g.policy, norm)
	case proto.NmPayloadTabOrphaned:
		to := msg.TabOrphaned
		if to == nil {
			return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "BAD_PAYLOAD", Message: "nil tab_orphaned"}}
		}
		g.rememberExtVersion(to.ExtensionVersion)
		norm := CanonicalAppID(to.AppID)
		g.ensureLocalChannel(norm, nowMs)
		out = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindTabOrphaned, TabOrphaned: &proto.SignalTabOrphaned{AppID: norm, ExtensionVersion: ptrOf(to.ExtensionVersion)}})
		summary = "Pestaña huérfana en " + AppDisplayNameFor(g.policy, norm)
	case proto.NmPayloadPortalStoreClosed:
		ps := msg.PortalStoreClosed
		if ps == nil {
			return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "BAD_PAYLOAD", Message: "nil portal_store_closed"}}
		}
		norm := CanonicalAppID(ps.AppID)
		g.ensureLocalChannel(norm, nowMs)
		out = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindPortalStoreClosed, PortalStoreClosed: &proto.SignalPortalStoreClosed{AppID: norm, Closed: ps.Closed}})
		g.syncPortalStoreStateFromHeartbeat(norm, ps.Closed, nowMs)
		summary = "Estado tienda en " + AppDisplayNameFor(g.policy, norm)
	case proto.NmPayloadCommandResult:
		cr := msg.CommandResult
		if cr == nil {
			return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "BAD_PAYLOAD", Message: "nil command_result"}}
		}
		detail := ""
		if cr.Detail != nil {
			detail = *cr.Detail
		}
		known := ""
		if cr.CmdID != "" {
			known = " cmd_id=" + cr.CmdID
			if !g.applyCommandResult(*cr) {
				known += " (desconocida o vencida)"
			}
		}
		if len(g.pendingCRMPauses) > 0 && !g.simulatedOffline && s.crm != nil {
			s.mu.Unlock()
			_ = s.FlushCRMPauses(context.Background())
			s.mu.Lock()
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseAck, Payload: proto.AckPayload{Message: fmt.Sprintf("nm command_result ok=%v detail=%s%s", cr.Ok, detail, known)}}
	case proto.NmPayloadTakeCommands:
		originKey := portOriginKey(msg.ExtensionID, msg.ChromeProfile, msg.PortInstanceID)
		return proto.IpcResponsePayload{Response: proto.IpcResponseCommands, Payload: proto.ExtCommandsPayload{Commands: g.takeExtCmdsFor(originKey, nowMs, g.monoMs())}}
	}
	if out.EmittedIncident != nil || out.StateChanged {
		g.recordEvent(nowMs, proto.EventSourceProactiveWatchdog, out.EmittedIncident, summary)
	}
	return proto.IpcResponsePayload{Response: proto.IpcResponseAck, Payload: proto.AckPayload{Message: "accepted state=" + g.engine.GlobalState().String()}}
}

func (s *CoreService) handleSim(sim proto.SimCommandPayload) proto.IpcResponsePayload {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.inner
	switch sim.Command {
	case proto.SimCommandRunScene:
		scene, _ := sim.Payload.(proto.DemoScene)
		g.runDemoScene(scene)
		snap := g.buildSnapshot()
		if !g.simulatedOffline {
			s.mu.Unlock()
			_ = s.FlushRingBuffer(context.Background())
			s.mu.Lock()
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: snap}
	case proto.SimCommandInjectSignal:
		p, _ := sim.Payload.(proto.InjectSignalPayload)
		g.clockOffsetMs += p.AdvanceMs
		nowMs := g.nowMs()
		g.ensureSignalChannel(&p.Signal, nowMs)
		out := g.engine.Process(nowMs, p.Signal)
		if out.EmittedIncident != nil || out.StateChanged {
			g.recordEvent(nowMs, proto.EventSourceProactiveWatchdog, out.EmittedIncident, "Señal inyectada por simulador")
		}
		snap := g.buildSnapshot()
		if !g.simulatedOffline {
			s.mu.Unlock()
			_ = s.FlushRingBuffer(context.Background())
			s.mu.Lock()
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: snap}
	case proto.SimCommandAdvanceClock:
		p, _ := sim.Payload.(proto.AdvanceClockPayload)
		g.clockOffsetMs += p.Ms
		nowMs := g.nowMs()
		out := g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindTick})
		if out.EmittedIncident != nil || out.StateChanged {
			g.recordEvent(nowMs, proto.EventSourceProactiveWatchdog, out.EmittedIncident, "Avance de reloj simulado")
		}
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.SimCommandSimulateDeploy:
		p, _ := sim.Payload.(proto.SimulateDeployPayload)
		g.simulatedOffline = false
		g.recoverAllAppsWithTwoReads()
		nowMs := g.nowMs()
		noticeID := "fish-" + g.ulid.Generate(nowMs)
		g.deliverNotice(noticeID, ptrOf(p.IssueID), "Mejora verificada en vivo", p.SummaryEs, proto.NoticeKindFishDelivered, p.GuideSteps, p.IgnorePeakHours)
		g.recordEvent(g.nowMs(), proto.EventSourceDeployVerification, nil, fmt.Sprintf("Deploy verificado para issue #%d", p.IssueID))
		snap := g.buildSnapshot()
		s.mu.Unlock()
		_ = s.FlushRingBuffer(context.Background())
		s.mu.Lock()
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: snap}
	case proto.SimCommandForceOfflineQueueTest:
		p, _ := sim.Payload.(proto.ForceOfflineQueueTestPayload)
		t0 := g.nowMs()
		_ = g.engine.Process(t0, proto.Signal{Kind: proto.SignalKindNetworkStatus, NetworkStatus: &proto.SignalNetworkStatus{Online: false}})
		durMs := uint64(p.DurationSec)
		if durMs < 25 {
			durMs = 25
		}
		g.clockOffsetMs += durMs * 1000
		t1 := g.nowMs()
		_ = g.engine.Process(t1, proto.Signal{Kind: proto.SignalKindTick})
		g.simulatedOffline = true
		for i := uint32(0); i < p.EventsDuringOutage; i++ {
			ti := t1 + uint64(i+1)*100
			g.recordEvent(ti, proto.EventSourceProactiveWatchdog, nil, fmt.Sprintf("Evento offline #%d/%d guardado en ring buffer", i+1, p.EventsDuringOutage))
		}
		t2 := t1 + uint64(p.EventsDuringOutage+2)*100
		_ = g.engine.Process(t2, proto.Signal{Kind: proto.SignalKindNetworkStatus, NetworkStatus: &proto.SignalNetworkStatus{Online: true}})
		g.simulatedOffline = false
		s.mu.Unlock()
		_ = s.FlushRingBuffer(context.Background())
		s.mu.Lock()
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	case proto.SimCommandReset:
		g.runDemoScene(proto.DemoSceneHealthyReset)
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: g.buildSnapshot()}
	}
	return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "UNKNOWN", Message: "unknown sim command"}}
}

func (s *CoreService) handleAdmin(ctrl proto.ControlCommandPayload) proto.IpcResponsePayload {
	if ctrl.Command == proto.ControlCommandCollectDiag {
		s.mu.Lock()
		diag := s.inner.buildDiag()
		s.mu.Unlock()
		return proto.IpcResponsePayload{Response: proto.IpcResponseDiag, Payload: diag}
	}
	res := s.ExecuteControlCommand(ctrl, true)
	if res.Ok {
		return proto.IpcResponsePayload{Response: proto.IpcResponseSnapshot, Payload: s.Snapshot()}
	}
	msg := "command failed"
	if res.Message != nil {
		msg = *res.Message
	}
	return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "CONTROL_FAILED", Message: msg}}
}

// HandleEndpointHeartbeat implementa reporter.LocalIngestHandler para POST /local/v1/endpoint-heartbeat.
func (s *CoreService) HandleEndpointHeartbeat(hb reporter.LocalEndpointHeartbeat) (proto.AgentState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	g := s.inner
	nowMs := g.nowMs()
	norm := strings.ToLower(strings.TrimSpace(hb.AppID))
	if norm == "" {
		norm = "endpoint-local"
	}
	g.ensureLocalChannel(norm, nowMs)
	var out proto.EngineOutput
	if hb.Ok != nil && *hb.Ok {
		out = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindAppReadOk, AppReadOk: &proto.SignalAppReadOk{AppID: norm, URLPath: hb.URLPath, CaptureShape: hb.CaptureShape, ExtensionVersion: hb.Version}})
	} else if hb.CaptureShape != nil {
		out = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindCaptureRotObserved, CaptureRotObserved: &proto.SignalCaptureRotObserved{AppID: norm, URLPath: derefStr(hb.URLPath, "/dashboard"), CaptureShape: *hb.CaptureShape, ExtensionVersion: hb.Version}})
	} else {
		note := "Fallo reportado por endpoint local"
		if hb.Note != nil {
			note = *hb.Note
		}
		out = g.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindUserReport, UserReport: &proto.SignalUserReport{AppID: norm, Note: ptrOf(note), ExtensionVersion: hb.Version}})
	}
	if out.EmittedIncident != nil || out.StateChanged {
		okStr := "false"
		if hb.Ok != nil && *hb.Ok {
			okStr = "true"
		}
		g.recordEvent(nowMs, proto.EventSourceProactiveWatchdog, out.EmittedIncident, fmt.Sprintf("Heartbeat de %s (ok=%s)", AppDisplayNameFor(g.policy, norm), okStr))
	}
	return g.engine.GlobalState(), nil
}

// HandleNmMessage implementa reporter.LocalIngestHandler para POST /local/v1/nm.
// Las órdenes para la extensión solo se toman por el pipe IPC (gato-nm-host), nunca por HTTP.
func (s *CoreService) HandleNmMessage(msg proto.NmMessage) proto.IpcResponsePayload {
	if msg.Payload == proto.NmPayloadTakeCommands {
		return proto.IpcResponsePayload{Response: proto.IpcResponseError, Payload: proto.ErrorPayload{Code: "BAD_PAYLOAD", Message: "take_commands solo por el pipe de gato-nm-host"}}
	}
	return s.handleNm(msg)
}

func (ci *coreInner) rememberExtVersion(v string) {
	if trimmed := strings.TrimSpace(v); trimmed != "" {
		ci.lastExtensionVersion = &trimmed
	}
}

func derefStr(p *string, def string) string {
	if p != nil {
		return *p
	}
	return def
}
