package core

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/reporter"
)

const (
	// minSaneEpochMs corresponde a 2025-01-01T00:00:00Z; debajo de esto la pila CMOS está agotada o el reloj corrupto.
	minSaneEpochMs uint64 = 1_735_689_600_000
	// wakeJumpThresholdMs detecta suspensión/hibernación cuando pared y monótono divergen > 15 s.
	wakeJumpThresholdMs uint64 = 15_000
	// clockBackJumpToleranceMs tolera ajustes NTP menores de 5 s sin disparar alarma.
	clockBackJumpToleranceMs uint64 = 5_000
	// storeCmdTTLMs es el TTL duro máximo (25 s) para mutaciones de tienda real.
	storeCmdTTLMs uint64 = 25_000
	// storeCmdWaitMs es el límite (18 s) antes de declarar unverified_error por silencio de la extensión.
	storeCmdWaitMs uint64 = 18_000
	// maxExtCmds acota la cola en memoria para evitar crecimiento sin límite.
	maxExtCmds = 16
	// maxPortCapabilities acota puertos Chrome recordados en memoria.
	maxPortCapabilities = 8
	// maxPendingCRMPauses acota la cola en memoria de avisos al CRM.
	maxPendingCRMPauses = 8
	// portCapabilityTTLMs descarta capacidades de puertos que no laten en 3 minutos.
	portCapabilityTTLMs uint64 = 180_000
)

// storeChannelState mantiene el estado explícito de control de tienda por canal (máx. 2 entradas: rappi, pedidosya).
type storeChannelState struct {
	Status        string // "", "idle", "in_flight", "verified_closed", "verified_open", "unverified_error", "stale_after_wake"
	VerifiedState string // "", "open", "closed", "unknown"
	ReopensAt     string
	Detail        string
	ErrorCode     string
	UpdatedWallMs uint64
	Stale         bool
	InFlightCmdID string
}

// portCapability registra qué canales tiene listos cada instancia de puerto Chrome (ventana de conectores vs principal).
type portCapability struct {
	OriginKey      string
	ReadyApps      map[string]bool
	LastSeenMonoMs uint64
}

func isControllableStoreApp(appID string) bool {
	return appID == "rappi" || appID == "pedidosya"
}

func isStoreControlAction(action string) bool {
	return action == proto.CommandActionCloseStore ||
		action == proto.CommandActionOpenStore ||
		action == proto.CommandActionReadStoreStatus
}

func isStoreMutationAction(action string) bool {
	return action == proto.CommandActionCloseStore || action == proto.CommandActionOpenStore
}

func isCRMConnector(appID string) bool {
	switch appID {
	case "rappi", "pedidosya", "indrive", "alexa", "yape":
		return true
	default:
		return false
	}
}

func parseUntilHM(dur string) (int, int, bool) {
	if !strings.HasPrefix(dur, "until:") {
		return 0, 0, false
	}
	parts := strings.Split(strings.TrimPrefix(dur, "until:"), ":")
	if len(parts) != 2 || len(parts[0]) != 2 || len(parts[1]) != 2 {
		return 0, 0, false
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return 0, 0, false
	}
	return h, m, true
}

func isValidStoreDuration(dur string) bool {
	switch dur {
	case "", "rest_of_day", "60m", "120m":
		return true
	default:
		_, _, ok := parseUntilHM(dur)
		return ok
	}
}

func storeDurationLabelEs(params *proto.CommandParams) string {
	dur := ""
	if params != nil {
		dur = strings.TrimSpace(params.Duration)
	}
	switch dur {
	case "", "rest_of_day":
		return "por el resto del día"
	case "60m":
		return "por 1 hora"
	case "120m":
		return "por 2 horas"
	default:
		if h, m, ok := parseUntilHM(dur); ok {
			return fmt.Sprintf("hasta las %02d:%02d", h, m)
		}
		return "por el resto del día"
	}
}

func storeActorLabel(policy proto.RemotePolicy) string {
	name := strings.TrimSpace(policy.CRMName())
	if name == "" || name == proto.GenericCRMName {
		return "La tienda"
	}
	return name
}

var limaZone = time.FixedZone("America/Lima", -5*3600)

func crmHastaMsForDuration(nowWallMs uint64, params *proto.CommandParams) *int64 {
	if nowWallMs > uint64(math.MaxInt64) {
		return nil
	}
	nowI64 := int64(nowWallMs) //nolint:gosec // G115: acotado a MaxInt64
	dur := ""
	if params != nil {
		dur = strings.TrimSpace(params.Duration)
	}
	switch dur {
	case "", "rest_of_day":
		return nil // El CRM calcula el fin del día de Lima (23:59:59.999) y redacta «por el resto del día».
	case "60m":
		v := nowI64 + 60*60_000
		return &v
	case "120m":
		v := nowI64 + 120*60_000
		return &v
	default:
		if h, m, ok := parseUntilHM(dur); ok {
			t := time.UnixMilli(nowI64).In(limaZone)
			target := time.Date(t.Year(), t.Month(), t.Day(), h, m, 0, 0, limaZone).UnixMilli()
			if target > nowI64 && target-nowI64 <= 36*3600_000 {
				return &target
			}
		}
		return nil
	}
}

func (ci *coreInner) wakeCloudSync() {
	select {
	case ci.wakeCloudCh <- struct{}{}:
	default:
	}
}

func (ci *coreInner) enqueueCRMPause(notice reporter.ConnectorPauseNotice) {
	if !ci.storeControlAllowed() || !isCRMConnector(notice.Conector) {
		return
	}
	if len(ci.pendingCRMPauses) >= maxPendingCRMPauses {
		ci.pendingCRMPauses = ci.pendingCRMPauses[1:]
	}
	ci.pendingCRMPauses = append(ci.pendingCRMPauses, notice)
	ci.wakeCloudSync()
}

func (ci *coreInner) anyStoreClosed() bool {
	if ci.prefs.StoreClosedToday {
		return true
	}
	for _, st := range ci.storeStates {
		if st != nil && st.VerifiedState == "closed" {
			return true
		}
	}
	return false
}

func (ci *coreInner) syncPortalStoreStateFromHeartbeat(appID string, closed bool, nowWallMs uint64) {
	if ci.portalClosedDates == nil {
		ci.portalClosedDates = make(map[string]string, 2)
	}
	if closed {
		if nowWallMs >= minSaneEpochMs {
			ci.portalClosedDates[appID] = ci.localDateYMD(nowWallMs)
		}
	} else {
		delete(ci.portalClosedDates, appID)
	}
	if !isControllableStoreApp(appID) {
		return
	}
	st := ci.ensureStoreState(appID)
	if st == nil || st.Status == "in_flight" {
		return
	}
	appName := AppDisplayNameFor(ci.policy, appID)
	if closed {
		if st.Status == "idle" {
			st.Status = "verified_closed"
			st.VerifiedState = "closed"
			st.UpdatedWallMs = nowWallMs
			st.Detail = appName + " confirmó: tienda cerrada"
		}
	} else if st.Status == "verified_closed" || st.VerifiedState == "closed" {
		st.Status = "verified_open"
		st.VerifiedState = "open"
		st.ReopensAt = ""
		st.UpdatedWallMs = nowWallMs
		st.Detail = appName + " confirmó: tienda abierta ✓"
	}
}

func (ci *coreInner) monoMs() uint64 {
	return probes.MonoMs(ci.clock) + ci.clockOffsetMs
}

func (ci *coreInner) localDateYMD(wallMs uint64) string {
	if cc, ok := ci.clock.(probes.CalendarClock); ok {
		if ymd := cc.LocalDateYMD(); ymd != "" {
			return ymd
		}
	}
	return time.UnixMilli(int64(wallMs)).In(time.Local).Format("2006-01-02") //nolint:gosec // G115: epoch acotado
}

func (ci *coreInner) storeControlAllowed() bool {
	return ci.policy.AllowStoreControl || ci.config.AllowStoreControlDemo
}

func (ci *coreInner) ensureStoreState(appID string) *storeChannelState {
	if !isControllableStoreApp(appID) {
		return nil
	}
	if ci.storeStates == nil {
		ci.storeStates = make(map[string]*storeChannelState, 2)
	}
	st, ok := ci.storeStates[appID]
	if !ok {
		st = &storeChannelState{Status: "idle"}
		ci.storeStates[appID] = st
	}
	return st
}

// portOriginKey construye una clave estable por puerto Chrome (distingue ventana de conectores del Chrome principal).
func portOriginKey(extID, profile, portInstanceID string) string {
	if strings.TrimSpace(portInstanceID) != "" {
		return extID + "|" + profile + "|" + strings.TrimSpace(portInstanceID)
	}
	return extID + "|" + profile
}

func (ci *coreInner) recordPortHeartbeat(msg proto.NmMessage, nowMonoMs uint64) {
	if msg.Heartbeat == nil {
		return
	}
	if ci.portCaps == nil {
		ci.portCaps = make(map[string]*portCapability, 4)
	}
	// Podar puertos expirados antes de insertar.
	for k, pc := range ci.portCaps {
		if coreSaturatingSub(nowMonoMs, pc.LastSeenMonoMs) > portCapabilityTTLMs {
			delete(ci.portCaps, k)
		}
	}
	key := portOriginKey(msg.ExtensionID, msg.ChromeProfile, msg.PortInstanceID)
	if _, exists := ci.portCaps[key]; !exists && len(ci.portCaps) >= maxPortCapabilities {
		oldestKey := ""
		var oldestMono uint64
		for k, pc := range ci.portCaps {
			if oldestKey == "" || pc.LastSeenMonoMs < oldestMono {
				oldestKey = k
				oldestMono = pc.LastSeenMonoMs
			}
		}
		if oldestKey != "" {
			delete(ci.portCaps, oldestKey)
		}
	}
	ready := make(map[string]bool, len(msg.Heartbeat.StoreControlReadyApps))
	for _, a := range msg.Heartbeat.StoreControlReadyApps {
		norm := CanonicalAppID(a)
		if isControllableStoreApp(norm) {
			ready[norm] = true
		}
	}
	ci.portCaps[key] = &portCapability{
		OriginKey:      key,
		ReadyApps:      ready,
		LastSeenMonoMs: nowMonoMs,
	}
}

func (ci *coreInner) findReadyPortOrigin(appID string, nowMonoMs uint64) (string, bool) {
	if len(ci.portCaps) == 0 {
		return "", false
	}
	bestKey := ""
	var bestMono uint64
	for k, pc := range ci.portCaps {
		if coreSaturatingSub(nowMonoMs, pc.LastSeenMonoMs) > portCapabilityTTLMs {
			continue
		}
		if pc.ReadyApps[appID] && (bestKey == "" || pc.LastSeenMonoMs >= bestMono) {
			bestKey = k
			bestMono = pc.LastSeenMonoMs
		}
	}
	return bestKey, bestKey != ""
}

func (ci *coreInner) isStoreControlReadyFor(appID string, nowMonoMs uint64) bool {
	if !isControllableStoreApp(appID) || !ci.storeControlAllowed() {
		return false
	}
	_, ok := ci.findReadyPortOrigin(appID, nowMonoMs)
	return ok
}

// detectWakeOrClockJump detecta suspensión/hibernación o fallos del reloj CMOS.
// Si ocurre, aborta mutaciones de tienda en vuelo y marca el estado verificado previo como obsoleto.
func (ci *coreInner) detectWakeOrClockJump(nowWallMs, nowMonoMs uint64) {
	if nowWallMs < minSaneEpochMs {
		ci.clockWarning = "CLOCK_UNSAFE_CMOS"
	} else {
		ci.clockWarning = ""
	}

	if !ci.hasLastClockSample {
		ci.lastTickWallMs = nowWallMs
		ci.lastTickMonoMs = nowMonoMs
		ci.hasLastClockSample = true
		return
	}

	wallBackJump := nowWallMs+clockBackJumpToleranceMs < ci.lastTickWallMs
	wallDelta := coreSaturatingSub(nowWallMs, ci.lastTickWallMs)
	monoDelta := coreSaturatingSub(nowMonoMs, ci.lastTickMonoMs)
	var drift uint64
	if wallDelta >= monoDelta {
		drift = wallDelta - monoDelta
	} else {
		drift = monoDelta - wallDelta
	}
	wakeJump := drift > wakeJumpThresholdMs

	ci.lastTickWallMs = nowWallMs
	ci.lastTickMonoMs = nowMonoMs

	if !wallBackJump && !wakeJump {
		return
	}

	aborted := 0
	for id, c := range ci.extCmds {
		if isStoreMutationAction(c.cmd.Action) {
			delete(ci.extCmds, id)
			aborted++
			if st := ci.ensureStoreState(c.cmd.AppID); st != nil && st.InFlightCmdID == id {
				st.InFlightCmdID = ""
				st.Status = "unverified_error"
				st.ErrorCode = "ABORTED_WAKE_OR_CLOCK_JUMP"
				st.Detail = "Operación cancelada por suspensión o cambio de hora; revisa el portal."
				st.Stale = true
				st.UpdatedWallMs = nowWallMs
			}
		}
	}
	markedStale := 0
	for _, st := range ci.storeStates {
		if st.VerifiedState != "" && st.Status != "unverified_error" {
			st.Stale = true
			st.Status = "stale_after_wake"
			st.Detail = "La PC estuvo suspendida o cambió la hora: confirma el estado real en el portal."
			markedStale++
		}
	}
	if aborted > 0 || markedStale > 0 {
		ci.recordEvent(nowWallMs, proto.EventSourceProactiveWatchdog, nil,
			fmt.Sprintf("Salto de reloj/suspensión detectado (abortadas=%d, obsoletas=%d)", aborted, markedStale))
	}
}

// checkCalendarRollover limpia los silencios locales "solo por hoy" al cambiar el día calendario,
// sin tocar nunca ningún portal externo.
func (ci *coreInner) checkCalendarRollover(nowWallMs uint64) {
	if nowWallMs < minSaneEpochMs {
		return
	}
	today := ci.localDateYMD(nowWallMs)
	changed := false
	if len(ci.prefs.DisabledAppsToday) > 0 && ci.prefs.DisabledAppsDate != "" && ci.prefs.DisabledAppsDate != today {
		ci.prefs.DisabledAppsToday = []string{}
		ci.prefs.DisabledAppsDate = today
		for id := range ci.engine.Apps() {
			_ = ci.engine.Process(nowWallMs, proto.Signal{
				Kind:             proto.SignalKindAppDisabledToday,
				AppDisabledToday: &proto.SignalAppDisabledToday{AppID: id, Disabled: false},
			})
		}
		ci.recordEvent(nowWallMs, proto.EventSourceProactiveWatchdog, nil, "Silencio de conectores expirado por cambio de día")
		changed = true
	}
	if ci.prefs.StoreClosedToday && ci.prefs.StoreClosedDate != "" && ci.prefs.StoreClosedDate != today {
		ci.prefs.StoreClosedToday = false
		ci.prefs.StoreClosedDate = today
		ci.lastNegativeControlNote = nil
		_ = ci.engine.Process(nowWallMs, proto.Signal{
			Kind:             proto.SignalKindStoreClosedToday,
			StoreClosedToday: &proto.SignalStoreClosedToday{Closed: false},
		})
		ci.recordEvent(nowWallMs, proto.EventSourceProactiveWatchdog, nil, "Bandera local 'Tienda cerrada hoy' expirada por cambio de día")
		changed = true
	}
	expiredApps := make([]string, 0, 2)
	seenExp := make(map[string]bool, 2)
	for id, st := range ci.storeStates {
		if st == nil || st.UpdatedWallMs < minSaneEpochMs {
			continue
		}
		if ci.localDateYMD(st.UpdatedWallMs) != today &&
			(st.VerifiedState == "closed" || st.Status == "verified_closed" || st.Status == "unverified_error" || st.Status == "stale_after_wake") {
			seenExp[id] = true
			expiredApps = append(expiredApps, id)
		}
	}
	for id, closedDate := range ci.portalClosedDates {
		if closedDate != "" && closedDate != today && !seenExp[id] {
			seenExp[id] = true
			expiredApps = append(expiredApps, id)
		}
	}
	for _, id := range expiredApps {
		delete(ci.portalClosedDates, id)
		if st := ci.storeStates[id]; st != nil {
			st.Status = "idle"
			st.VerifiedState = ""
			st.ReopensAt = ""
			st.Detail = ""
			st.ErrorCode = ""
			st.Stale = false
			st.UpdatedWallMs = nowWallMs
		}
		_ = ci.engine.Process(nowWallMs, proto.Signal{
			Kind:              proto.SignalKindPortalStoreClosed,
			PortalStoreClosed: &proto.SignalPortalStoreClosed{AppID: id, Closed: false},
		})
		ci.lastNegativeControlNote = nil
		ci.recordEvent(nowWallMs, proto.EventSourceProactiveWatchdog, nil,
			"Cierre diario en portal expirado por cambio de día: "+AppDisplayNameFor(ci.policy, id)+" vuelve a abierto")
	}
	if changed {
		ci.savePrefs()
	}
}

func (ci *coreInner) enqueueStoreControl(p proto.SetPortalStoreStatePayload, nowWallMs, nowMonoMs uint64) {
	norm := CanonicalAppID(p.AppID)
	appName := AppDisplayNameFor(ci.policy, norm)
	st := ci.ensureStoreState(norm)
	if st == nil {
		ci.lastFocusToast = ptrOf("Este conector no admite control de tienda.")
		return
	}
	if !ci.storeControlAllowed() {
		st.Status = "unverified_error"
		st.ErrorCode = "STORE_CONTROL_DISABLED"
		st.Detail = "El control de tienda está apagado en la política."
		ci.lastFocusToast = ptrOf(st.Detail)
		return
	}
	if !isStoreControlAction(p.Action) {
		st.Status = "unverified_error"
		st.ErrorCode = "UNSUPPORTED_ACTION"
		st.Detail = "Acción no soportada."
		ci.lastFocusToast = ptrOf(st.Detail)
		return
	}
	if isStoreMutationAction(p.Action) {
		if !p.HumanConfirmed {
			st.Status = "unverified_error"
			st.ErrorCode = "HUMAN_CONFIRMATION_REQUIRED"
			st.Detail = "Falta confirmación explícita de la persona."
			ci.lastFocusToast = ptrOf(st.Detail)
			return
		}
		if nowWallMs < minSaneEpochMs {
			ci.clockWarning = "CLOCK_UNSAFE_CMOS"
			st.Status = "unverified_error"
			st.ErrorCode = "CLOCK_UNSAFE_CMOS"
			st.Detail = "La fecha del equipo está desajustada; revisa el reloj o actúa directo en " + appName + "."
			ci.lastFocusToast = ptrOf(st.Detail)
			return
		}
	}
	if st.Status == "in_flight" && st.InFlightCmdID != "" {
		if _, alive := ci.extCmds[st.InFlightCmdID]; alive {
			ci.lastFocusToast = ptrOf("Ya estoy confirmando una orden anterior con " + appName + "…")
			return
		}
	}
	targetOrigin, ready := ci.findReadyPortOrigin(norm, nowMonoMs)
	if !ready {
		st.Status = "unverified_error"
		st.ErrorCode = "NO_READY_CONNECTOR_WINDOW"
		st.Detail = "No encontré una pestaña lista de " + appName + " en la ventana de conectores."
		st.UpdatedWallMs = nowWallMs
		ci.lastFocusToast = ptrOf(st.Detail)
		ci.recordEvent(nowWallMs, proto.EventSourceUserReport, nil,
			fmt.Sprintf("Control tienda %s (%s) rechazado: sin ventana lista", p.Action, norm))
		return
	}

	if ci.extCmds == nil {
		ci.extCmds = make(map[string]*extCmd, 4)
	}
	if len(ci.extCmds) >= maxExtCmds {
		ci.sweepExtCmdsDual(nowWallMs, nowMonoMs)
		if len(ci.extCmds) >= maxExtCmds {
			st.Status = "unverified_error"
			st.ErrorCode = "CMD_QUEUE_FULL"
			st.Detail = "Cola de órdenes ocupada; espera unos segundos."
			ci.lastFocusToast = ptrOf(st.Detail)
			return
		}
	}

	cmdID := "cmd-" + ci.ulid.Generate(nowWallMs)
	nonce := strings.TrimSpace(p.ConfirmationNonce)
	if nonce == "" {
		nonce = "cf-" + ci.ulid.Generate(nowWallMs)
	}
	duration := strings.TrimSpace(p.Duration)
	if duration == "" && p.Action == proto.CommandActionCloseStore {
		duration = "rest_of_day"
	}
	if p.Action == proto.CommandActionCloseStore && !isValidStoreDuration(duration) {
		st.Status = "unverified_error"
		st.ErrorCode = "INVALID_DURATION"
		st.Detail = "Duración no permitida para cierre de tienda."
		ci.lastFocusToast = ptrOf(st.Detail)
		return
	}
	human := p.HumanConfirmed
	cmd := proto.CommandV1{
		Schema:            proto.CommandSchemaV1,
		CmdID:             cmdID,
		Action:            p.Action,
		AppID:             norm,
		TriggeredByHuman:  &human,
		ConfirmationNonce: nonce,
		SentAtMs:          nowWallMs,
		ExpiresAtMs:       nowWallMs + storeCmdTTLMs,
		TTLMs:             storeCmdTTLMs,
		Params:            &proto.CommandParams{Duration: duration, Reason: "operator_pause"},
	}
	ci.extCmds[cmdID] = &extCmd{
		cmd:             cmd,
		enqueuedMs:      nowWallMs,
		enqueuedMonoMs:  nowMonoMs,
		targetOriginKey: targetOrigin,
	}
	st.Status = "in_flight"
	st.ErrorCode = ""
	st.InFlightCmdID = cmdID
	st.UpdatedWallMs = nowWallMs
	switch p.Action {
	case proto.CommandActionCloseStore:
		st.Detail = "Cerrando tienda en " + appName + "…"
	case proto.CommandActionOpenStore:
		st.Detail = "Reabriendo tienda en " + appName + "…"
	default:
		st.Detail = "Consultando estado en " + appName + "…"
	}
	ci.lastFocusToast = ptrOf(st.Detail)
	ci.recordEvent(nowWallMs, proto.EventSourceUserReport, nil,
		fmt.Sprintf("Solicitud local %s en %s (cmd=%s, dur=%s)", p.Action, norm, cmdID, duration))
}

func (ci *coreInner) applyStoreCommandResult(c *extCmd, cr proto.CommandResultPayload, nowWallMs uint64) {
	norm := CanonicalAppID(c.cmd.AppID)
	appName := AppDisplayNameFor(ci.policy, norm)
	st := ci.ensureStoreState(norm)
	if st == nil {
		return
	}
	st.InFlightCmdID = ""
	st.UpdatedWallMs = nowWallMs
	st.Stale = false

	ok := cr.Ok
	errCode := strings.TrimSpace(cr.ErrorCode)
	storeState := strings.ToLower(strings.TrimSpace(cr.StoreState))

	// Defensa en profundidad: nunca aceptar éxito si el portal no lo verificó o el estado no coincide.
	if ok {
		if !cr.VerifiedFromPortal {
			ok = false
			errCode = "VERIFY_MISMATCH"
		} else if c.cmd.Action == proto.CommandActionCloseStore && storeState != "closed" {
			ok = false
			errCode = "VERIFY_MISMATCH"
		} else if c.cmd.Action == proto.CommandActionOpenStore && storeState != "open" {
			ok = false
			errCode = "VERIFY_MISMATCH"
		}
	}

	eventSummary := fmt.Sprintf("Resultado %s en %s: ok=%v state=%s verified=%v err=%s", c.cmd.Action, norm, ok, storeState, cr.VerifiedFromPortal, errCode)
	if ok {
		st.ErrorCode = ""
		st.ReopensAt = strings.TrimSpace(cr.ReopensAt)
		if ci.portalClosedDates == nil {
			ci.portalClosedDates = make(map[string]string, 2)
		}
		actorLabel := storeActorLabel(ci.policy)
		switch storeState {
		case "closed":
			durLabel := storeDurationLabelEs(c.cmd.Params)
			noticeText := fmt.Sprintf("%s ha decidido cerrar su %s %s", actorLabel, appName, durLabel)
			st.Status = "verified_closed"
			st.VerifiedState = "closed"
			st.Detail = appName + " confirmó: tienda cerrada " + durLabel + " ✓"
			if nowWallMs >= minSaneEpochMs {
				ci.portalClosedDates[norm] = ci.localDateYMD(nowWallMs)
			}
			_ = ci.engine.Process(nowWallMs, proto.Signal{
				Kind:              proto.SignalKindPortalStoreClosed,
				PortalStoreClosed: &proto.SignalPortalStoreClosed{AppID: norm, Closed: true},
			})
			if c.cmd.Action == proto.CommandActionCloseStore {
				ci.lastNegativeControlNote = ptrOf(noticeText + " (no es una falla).")
				eventSummary = noticeText + " (no es una falla)"
				ci.enqueueCRMPause(reporter.ConnectorPauseNotice{
					Conector:      norm,
					Pausado:       true,
					HastaMs:       crmHastaMsForDuration(nowWallMs, c.cmd.Params),
					TiendaCerrada: true,
					Por:           "gato",
					Quien:         ci.config.NodeID,
				})
				ci.wakeCloudSync()
			} else {
				eventSummary = fmt.Sprintf("Estado verificado de %s: cerrada (no es una falla)", appName)
			}
		case "open":
			delete(ci.portalClosedDates, norm)
			st.Status = "verified_open"
			st.VerifiedState = "open"
			st.ReopensAt = ""
			st.Detail = appName + " confirmó: tienda abierta ✓"
			_ = ci.engine.Process(nowWallMs, proto.Signal{
				Kind:              proto.SignalKindPortalStoreClosed,
				PortalStoreClosed: &proto.SignalPortalStoreClosed{AppID: norm, Closed: false},
			})
			if c.cmd.Action == proto.CommandActionOpenStore {
				ci.unpauseAppOnStoreReopen(norm, nowWallMs)
				if !ci.anyStoreClosed() {
					ci.lastNegativeControlNote = nil
				}
				eventSummary = fmt.Sprintf("%s ha decidido reabrir su %s (no es una falla)", actorLabel, appName)
				ci.enqueueCRMPause(reporter.ConnectorPauseNotice{
					Conector:        norm,
					Pausado:         false,
					TiendaReabierta: true,
					Por:             "gato",
					Quien:           ci.config.NodeID,
				})
				ci.wakeCloudSync()
			} else {
				eventSummary = fmt.Sprintf("Estado verificado de %s: abierta", appName)
			}
		default:
			st.Status = "unverified_error"
			st.VerifiedState = "unknown"
			st.ErrorCode = "UNKNOWN_PORTAL_STATE"
			st.Detail = "No se pudo determinar el estado de " + appName + "."
		}
	} else {
		st.Status = "unverified_error"
		if errCode == "" {
			errCode = "PORTAL_ACTION_FAILED"
		}
		st.ErrorCode = errCode
		detail := ""
		if cr.Detail != nil {
			detail = strings.TrimSpace(*cr.Detail)
		}
		if detail == "" {
			detail = "No pude confirmar el cambio en " + appName + " (" + errCode + "). Revisa el portal."
		}
		st.Detail = detail
	}

	ci.lastFocusToast = ptrOf(st.Detail)
	ci.recordEvent(nowWallMs, proto.EventSourceUserReport, nil, eventSummary)
}

func (ci *coreInner) unpauseAppOnStoreReopen(norm string, nowWallMs uint64) {
	kept := make([]string, 0, len(ci.prefs.DisabledAppsToday))
	removed := false
	for _, a := range ci.prefs.DisabledAppsToday {
		if a == norm {
			removed = true
			continue
		}
		kept = append(kept, a)
	}
	if !removed {
		return
	}
	ci.prefs.DisabledAppsToday = kept
	ci.savePrefs()
	_ = ci.engine.Process(nowWallMs, proto.Signal{
		Kind:             proto.SignalKindAppDisabledToday,
		AppDisabledToday: &proto.SignalAppDisabledToday{AppID: norm, Disabled: false},
	})
}
