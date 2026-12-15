package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/reporter"
)

// ExecuteControlCommand maneja las 5 variantes C6.
func (s *CoreService) ExecuteControlCommand(cmd proto.ControlCommandPayload, deliverFishLocally bool) ControlExecResult {
	s.mu.Lock()
	defer s.mu.Unlock()
	nowMs := s.inner.nowMs()
	switch cmd.Command {
	case proto.ControlCommandCollectDiag:
		diag := s.inner.buildDiag()
		return ControlExecResult{Ok: true, Diag: &diag, Message: ptrOf("diag collected")}
	case proto.ControlCommandVerifyDeploy:
		payload, ok := cmd.Payload.(proto.VerifyDeployPayload)
		if !ok {
			return ControlExecResult{Ok: false, Message: ptrOf("invalid payload for VerifyDeploy")}
		}
		verified := s.inner.verifyDeployCheck()
		diag := s.inner.buildDiag()
		if verified {
			s.inner.recordEvent(nowMs, proto.EventSourceDeployVerification, nil, "VerifyDeploy OK (2 lecturas sanas) para issue #"+strconv.FormatUint(payload.IssueID, 10))
			if deliverFishLocally {
				noticeID := "fish-" + s.inner.ulid.Generate(nowMs)
				s.inner.deliverNotice(noticeID, &payload.IssueID, "Mejora verificada", payload.SummaryEs, proto.NoticeKindFishDelivered, payload.GuideSteps, false)
			}
			return ControlExecResult{Ok: true, Diag: &diag, Verified: ptrOf(true), Message: ptrOf("2 lecturas sanas verificadas")}
		}
		return ControlExecResult{Ok: true, Diag: &diag, Verified: ptrOf(false), Message: ptrOf("Estación aún no sana (estado=" + s.inner.engine.GlobalState().String() + "); verificación pospuesta")}
	case proto.ControlCommandSyncPolicy:
		payload, ok := cmd.Payload.(proto.RemotePolicy)
		if !ok {
			return ControlExecResult{Ok: false, Message: ptrOf("invalid payload for SyncPolicy")}
		}
		payload = payload.Normalized()
		s.inner.policy = payload
		s.inner.engine.SetPolicy(payload)
		s.inner.savePolicy()
		return ControlExecResult{Ok: true, Message: ptrOf("policy v" + strconv.FormatUint(uint64(payload.Version), 10) + " synced")}
	case proto.ControlCommandPushNotice:
		payload, ok := cmd.Payload.(proto.PushNoticePayload)
		if !ok {
			return ControlExecResult{Ok: false, Message: ptrOf("invalid payload for PushNotice")}
		}
		notice := s.inner.deliverNotice(payload.NoticeID, payload.IssueID, payload.Title, payload.BodyEs, payload.Kind, payload.GuideSteps, false)
		msg := "notice displayed"
		if notice.DeferredByPeakHours {
			msg = "notice deferred by peak hours"
		}
		return ControlExecResult{Ok: true, Message: ptrOf(msg)}
	case proto.ControlCommandStageUpdate:
		payload, ok := cmd.Payload.(proto.StageUpdatePayload)
		if !ok {
			return ControlExecResult{Ok: false, Message: ptrOf("invalid payload for StageUpdate")}
		}
		if payload.Version == "" || payload.URL == "" || len(payload.Sha256) < 32 || !isHex(payload.Sha256) || len(payload.SignatureEd25519) < 16 {
			return ControlExecResult{Ok: false, Message: ptrOf("invalid update payload: Version, URL, Sha256 (hex>=32), SignatureEd25519 (>=16) required")}
		}
		data, _ := json.MarshalIndent(payload, "", "  ")
		tmp := filepath.Join(s.inner.config.DataDir, "staged_update.json.tmp")
		if err := os.WriteFile(tmp, data, 0o600); err != nil { //nolint:gosec // G304: ruta local controlada
			return ControlExecResult{Ok: false, Message: ptrOf("failed to write staged update: " + err.Error())}
		}
		staged := filepath.Join(s.inner.config.DataDir, "staged_update.json")
		if err := os.Rename(tmp, staged); err != nil {
			return ControlExecResult{Ok: false, Message: ptrOf("failed to stage update: " + err.Error())}
		}
		return ControlExecResult{Ok: true, Message: ptrOf("update staged: " + payload.Version)}
	default:
		return ControlExecResult{Ok: false, Message: ptrOf("unknown control command")}
	}
}

// FlushRingBuffer envía eventos pendientes en orden FIFO.
func (s *CoreService) FlushRingBuffer(ctx context.Context) int {
	s.mu.Lock()
	if s.inner.simulatedOffline || s.inner.engine.GlobalState() == proto.AgentStateOffline {
		s.mu.Unlock()
		return 0
	}
	pending := s.inner.ring.PendingFIFO()
	s.mu.Unlock()

	if len(pending) == 0 || s.worker == nil {
		_ = s.FlushCRMPauses(ctx)
		return 0
	}

	delivered := 0
	hasPendingCommands := false
	for _, ev := range pending {
		select {
		case <-ctx.Done():
			return delivered
		default:
		}
		ack, status, err := s.worker.SendTelemetry(ctx, s.inner.token, ev)
		if err != nil || status < 200 || status >= 300 {
			break
		}
		s.mu.Lock()
		if okMark, markErr := s.inner.ring.MarkDelivered(ev.EventID); markErr == nil && okMark {
			s.inner.lastSyncMs = ptrOf(s.inner.nowMs())
			if ack.Ok && ack.IssueID != nil {
				if s.inner.activeIssue == nil && ev.Incident != nil {
					s.inner.activeIssue = &proto.IssueSummary{
						IssueID: *ack.IssueID, Code: ev.Incident.Code, AppID: ev.Incident.App,
						TitleEs: IncidentTitleEsFor(s.inner.policy, ev.Incident.Code, ev.Incident.App),
						Status:  "open", OpenedAt: ev.Timestamp,
					}
				} else if s.inner.activeIssue != nil {
					s.inner.activeIssue.IssueID = *ack.IssueID
				}
			}
			if ack.PendingCommands != nil && *ack.PendingCommands > 0 {
				hasPendingCommands = true
			}
		}
		s.mu.Unlock()
		delivered++
	}
	if hasPendingCommands {
		_ = s.PollWorkerCommands(ctx)
	}
	_ = s.FlushCRMPauses(ctx)
	return delivered
}

// FlushCRMPauses envía los avisos informativos pendientes al CRM (POST /api/endpoint/conector-pausa).
// Un HTTP 204 (función apagada en el CRM) o 4xx se descarta sin reintento ni incidente.
func (s *CoreService) FlushCRMPauses(ctx context.Context) int {
	if s.crm == nil {
		return 0
	}
	delivered := 0
	for {
		select {
		case <-ctx.Done():
			return delivered
		default:
		}
		s.mu.Lock()
		if s.inner.simulatedOffline || s.inner.engine.GlobalState() == proto.AgentStateOffline || len(s.inner.pendingCRMPauses) == 0 {
			s.mu.Unlock()
			return delivered
		}
		notice := s.inner.pendingCRMPauses[0]
		s.inner.pendingCRMPauses = s.inner.pendingCRMPauses[1:]
		crmToken := s.inner.crmToken
		s.mu.Unlock()

		err := s.crm.SendConnectorPause(ctx, crmToken, notice)
		if err == nil {
			delivered++
			continue
		}
		var statusErr *reporter.HTTPStatusError
		if errors.As(err, &statusErr) && statusErr.StatusCode >= 400 && statusErr.StatusCode < 500 {
			continue
		}
		s.mu.Lock()
		if len(s.inner.pendingCRMPauses) < maxPendingCRMPauses {
			s.inner.pendingCRMPauses = append([]reporter.ConnectorPauseNotice{notice}, s.inner.pendingCRMPauses...)
		}
		s.mu.Unlock()
		return delivered
	}
}

// PollWorkerCommands descarga y ejecuta comandos C6.
func (s *CoreService) PollWorkerCommands(ctx context.Context) int {
	s.mu.Lock()
	if s.inner.simulatedOffline || s.inner.engine.GlobalState() == proto.AgentStateOffline {
		s.mu.Unlock()
		return 0
	}
	token := s.inner.token
	nodeID := s.inner.config.NodeID
	s.mu.Unlock()

	if s.worker == nil {
		return 0
	}

	cmds, err := s.worker.FetchCommands(ctx, token, nodeID)
	if err != nil || len(cmds) == 0 {
		return 0
	}

	executed := 0
	followUpPoll := false
	for _, env := range cmds {
		select {
		case <-ctx.Done():
			return executed
		default:
		}
		res := s.ExecuteControlCommand(env.Command, false)
		if env.Command.Command == proto.ControlCommandVerifyDeploy && res.Verified != nil && *res.Verified {
			followUpPoll = true
		}
		if err := s.worker.ReportCommandResult(ctx, token, nodeID, reporter.CommandResultReport{
			CommandID: env.CommandID,
			Ok:        res.Ok,
			Diag:      res.Diag,
			Verified:  res.Verified,
			Message:   res.Message,
		}); err != nil {
			continue
		}
		executed++
	}
	if followUpPoll {
		executed += s.PollWorkerCommands(ctx)
	}
	return executed
}

// RunPeriodicTick sincroniza quiet hours y promueve notificaciones diferidas.
func (s *CoreService) RunPeriodicTick() {
	s.mu.Lock()
	defer s.mu.Unlock()
	nowMs := s.inner.nowMs()
	nowMono := s.inner.monoMs()
	s.inner.detectWakeOrClockJump(nowMs, nowMono)
	s.inner.checkCalendarRollover(nowMs)
	quiet := s.inner.isQuietNow()
	if quiet != s.inner.engine.IsQuietHoursActive() {
		_ = s.inner.engine.Process(nowMs, proto.Signal{Kind: proto.SignalKindQuietHoursStatus, QuietHoursStatus: &proto.SignalQuietHoursStatus{Active: quiet}})
	}
	s.inner.promoteReadyNotices()
	s.inner.sweepExtCmdsDual(nowMs, nowMono)
}

// StartBackgroundLoop inicia el reloj local rápido (1 s, costo $0) y el pulso a la nube (60 s por defecto + wake inmediato).
func (s *CoreService) StartBackgroundLoop(ctx context.Context) (stop func()) {
	s.mu.Lock()
	localMs := s.inner.config.LocalTickMs
	pollMs := s.inner.config.PollIntervalMs
	wakeCh := s.inner.wakeCloudCh
	s.mu.Unlock()
	if localMs < 50 || localMs > 10_000 {
		localMs = DefaultLocalTickMs
	}
	if pollMs < 50 || pollMs > 300_000 {
		pollMs = DefaultCloudPollMs
	}
	loopCtx, cancel := context.WithCancel(ctx)
	doneCh := make(chan struct{})
	localTicker := time.NewTicker(time.Duration(localMs) * time.Millisecond) //nolint:gosec // G115: localMs acotado a 50..10000
	cloudTicker := time.NewTicker(time.Duration(pollMs) * time.Millisecond)  //nolint:gosec // G115: pollMs acotado a 50..300000
	go func() {
		defer close(doneCh)
		defer localTicker.Stop()
		defer cloudTicker.Stop()
		s.mu.Lock()
		s.inner.recordEvent(s.inner.nowMs(), proto.EventSourceStartupCheck, nil, "Inicio de turno: vigilancia activa")
		s.mu.Unlock()
		_ = s.FlushRingBuffer(loopCtx)
		_ = s.PollWorkerCommands(loopCtx)
		for {
			select {
			case <-localTicker.C:
				s.RunPeriodicTick()
			case <-cloudTicker.C:
				_ = s.FlushRingBuffer(loopCtx)
				_ = s.PollWorkerCommands(loopCtx)
			case <-wakeCh:
				_ = s.FlushRingBuffer(loopCtx)
			case <-loopCtx.Done():
				return
			}
		}
	}()
	return func() {
		cancel()
		<-doneCh
	}
}

func isHex(s string) bool {
	if len(s) == 0 {
		return false
	}
	for _, c := range s {
		isDigit := c >= '0' && c <= '9'
		isLower := c >= 'a' && c <= 'f'
		isUpper := c >= 'A' && c <= 'F'
		if !isDigit && !isLower && !isUpper {
			return false
		}
	}
	return true
}

func ptrOf[T any](v T) *T {
	return &v
}
