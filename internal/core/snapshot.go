package core

import (
	"os"
	"sort"
	"strconv"
	"strings"

	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
)

// Snapshot returns a current CoreSnapshot.
func (s *CoreService) Snapshot() proto.CoreSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inner.buildSnapshot()
}

// Diag returns a technical NodeDiagSnapshot.
func (s *CoreService) Diag() proto.NodeDiagSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.inner.buildDiag()
}

func (ci *coreInner) buildSnapshot() proto.CoreSnapshot {
	nowMs := ci.nowMs()
	globalState := ci.engine.GlobalState()
	peakActive := ci.isPeakNow()

	isSnoozed := ci.snoozeUntilMs != nil && nowMs < *ci.snoozeUntilMs
	fishVisible := ci.activeNotice != nil && !ci.activeNotice.DeferredByPeakHours

	var visualState proto.VisualState
	switch {
	case globalState == proto.AgentStateOffline:
		visualState = proto.VisualStateOffline
	case globalState == proto.AgentStateNeedsYou:
		if isSnoozed {
			visualState = proto.VisualStateProwling
		} else {
			visualState = proto.VisualStateNeedsYou
		}
	case ci.prefs.StoreClosedToday || ci.isQuietNow():
		visualState = proto.VisualStateStoreClosed
	case fishVisible && (globalState == proto.AgentStateAllClear || globalState == proto.AgentStateProwling):
		visualState = proto.VisualStateFish
	default:
		visualState = visualFromAgent(globalState)
	}

	huntingOrigin := ci.huntingOrigin
	if globalState == proto.AgentStateHunting && huntingOrigin == "" {
		huntingOrigin = proto.HuntingOriginLocalAlert
	} else if globalState != proto.AgentStateHunting {
		huntingOrigin = proto.HuntingOriginNone
	}

	appIDs := make([]string, 0, len(ci.engine.Apps()))
	for id := range ci.engine.Apps() {
		appIDs = append(appIDs, id)
	}
	sort.Strings(appIDs)

	nowMono := ci.monoMs()
	apps := make([]proto.AppView, 0, len(appIDs))
	for _, id := range appIDs {
		st := ci.engine.Apps()[id]
		ageSec := coreSaturatingSub(nowMs, st.LastReadMs) / 1000
		var tabID *uint32
		for i := range ci.simTabs {
			if strings.EqualFold(ci.simTabs[i].AppID, id) {
				t := ci.simTabs[i].TabID
				tabID = &t
				break
			}
		}
		av := proto.AppView{
			AppID:             id,
			DisplayName:       AppDisplayNameFor(ci.policy, id),
			State:             st.State,
			LastReadAgeSec:    ageSec,
			Capture:           st.Capture,
			DisabledToday:     st.DisabledToday,
			PortalStoreClosed: st.PortalStoreClosed,
			TabID:             tabID,
			StatusEs:          FormatAppStatusEs(st.State, ageSec, st.DisabledToday, st.PortalStoreClosed, ci.prefs.StoreClosedToday),
			StoreControlReady: ci.isStoreControlReadyFor(id, nowMono),
		}
		if ss, ok := ci.storeStates[id]; ok && ss != nil {
			av.StoreActionStatus = ss.Status
			av.StoreActionDetail = ss.Detail
			av.StoreVerifiedState = ss.VerifiedState
			av.StoreReopensAt = ss.ReopensAt
			av.StoreStateStale = ss.Stale
		}
		apps = append(apps, av)
	}

	headlineEs, detailEs := ci.buildHumanCopy(globalState, fishVisible, isSnoozed, appIDs)

	var lastSyncAgeSec *uint64
	if ci.lastSyncMs != nil {
		v := coreSaturatingSub(nowMs, *ci.lastSyncMs) / 1000
		lastSyncAgeSec = &v
	}

	return proto.CoreSnapshot{
		Realm:                  ci.policy.Realm,
		Connectors:             ci.policy.Connectors,
		NodeID:                 ci.config.NodeID,
		AgentVersion:           proto.DefaultAgentVersion,
		GlobalState:            globalState,
		VisualState:            visualState,
		HeadlineEs:             headlineEs,
		DetailEs:               detailEs,
		Apps:                   apps,
		Layers:                 ci.engine.Layers(),
		QueuedEvents:           ci.ring.PendingCount(),
		LastSyncAgeSec:         lastSyncAgeSec,
		PortalNavigationsCount: PortalNavigationsCount,
		ActiveNotice:           ci.activeNotice,
		ActiveIssue:            ci.activeIssue,
		RecentSent:             ci.ring.RecentSent(30),
		Prefs:                  ci.prefs,
		PeakHoursActive:        peakActive,
		QuietHoursActive:       ci.isQuietNow(),
		DeferredNoticesCount:   ci.deferredNoticesCount(),
		CorePid:                uint32(os.Getpid()), //nolint:gosec // G115: pid cabe en uint32
		UptimeSec:              coreSaturatingSub(nowMs, ci.startMs) / 1000,
		SimTabs:                ci.simTabs,
		LastFocusToast:         ci.lastFocusToast,
		HuntingOrigin:          huntingOrigin,
		FishHistory:            ci.fishHistory,
		PendingFishReminder:    ci.pendingFishReminder(),
		PendingUpdateVersion:   ci.pendingUpdateVersion(),
		AllowStoreControl:      ci.storeControlAllowed(),
		ClockWarning:           ci.clockWarning,
	}
}

func (ci *coreInner) buildHumanCopy(globalState proto.AgentState, fishVisible, isSnoozed bool, appIDs []string) (string, string) {
	switch globalState {
	case proto.AgentStateOffline:
		return "Sin conexión a internet", "Durmiendo sin conexión. Guardando avisos en esta PC hasta que vuelva la red."
	case proto.AgentStateNeedsYou:
		needing := "PedidosYa"
		for _, id := range appIDs {
			if ci.engine.Apps()[id].State == proto.AgentStateNeedsYou {
				needing = AppDisplayNameFor(ci.policy, id)
				break
			}
		}
		if isSnoozed {
			return needing + " espera tu inicio de sesión", "Aviso pospuesto brevemente. Toca «Vamos a " + needing + "!» cuando puedas."
		}
		return "¡Vamos a " + needing + "!", needing + " pidió iniciar sesión. Solo enfoco tu pestaña; yo no toco nada."
	case proto.AgentStateHunting:
		return "Error encontrado · Cazando solución", "Detectamos un servicio afectado y recopilamos datos técnicos para desarrollo."
	case proto.AgentStateProwling:
		return "Atento · Vigilando en silencio", "Comprobando latidos en segundo plano sin interrumpir tu turno."
	}
	if ci.prefs.StoreClosedToday {
		return "Tienda cerrada hoy", "Durmiendo y ronroneando. Cero alertas mientras la tienda está cerrada."
	}
	if fishVisible && ci.activeNotice != nil {
		return "Te traje algo", ci.activeNotice.Title + " — " + ci.activeNotice.BodyEs
	}
	if ci.lastNegativeControlNote != nil {
		return "Todos los latidos saludables", *ci.lastNegativeControlNote
	}
	names := make([]string, 0, len(appIDs))
	for _, id := range appIDs {
		names = append(names, AppDisplayNameFor(ci.policy, id))
	}
	return "Todos los latidos saludables", joinSpanishList(names) + " leyendo normal."
}

// collectHost se puede cambiar en pruebas; por defecto lee la PC de verdad (probes.CollectHost).
var collectHost = probes.CollectHost

func (ci *coreInner) buildDiag() proto.NodeDiagSnapshot {
	nowMs := ci.nowMs()
	apps := make(map[string]proto.AppTelemetry)
	var activeIncident *proto.IncidentPayload

	appIDs := make([]string, 0, len(ci.engine.Apps()))
	for id := range ci.engine.Apps() {
		appIDs = append(appIDs, id)
	}
	sort.Strings(appIDs)

	for _, id := range appIDs {
		st := ci.engine.Apps()[id]
		apps[id] = proto.AppTelemetry{
			State:          st.State,
			LastReadAgeSec: coreSaturatingSub(nowMs, st.LastReadMs) / 1000,
			Capture:        st.Capture,
		}
		if activeIncident == nil && st.ActiveIncident != nil {
			inc := st.ActiveIncident
			activeIncident = &proto.IncidentPayload{
				Code:             inc.Code,
				App:              inc.AppID,
				ExtensionVersion: inc.ExtensionVersion,
				UserNote:         inc.UserNote,
				URLPath:          inc.URLPath,
				CaptureShape:     inc.CaptureShape,
			}
		}
	}

	return proto.NodeDiagSnapshot{
		NodeID:                 ci.config.NodeID,
		AgentVersion:           proto.DefaultAgentVersion,
		Timestamp:              proto.FormatUTCISO8601(nowMs),
		GlobalState:            ci.engine.GlobalState(),
		Layers:                 ci.engine.Layers(),
		Apps:                   apps,
		QueuedEvents:           ci.ring.PendingCount(),
		LastSeq:                ci.ring.LastSeq(),
		PortalNavigationsCount: PortalNavigationsCount,
		PeakHoursActive:        ci.isPeakNow(),
		QuietHoursActive:       ci.isQuietNow(),
		StoreClosedToday:       ci.prefs.StoreClosedToday,
		ActiveIncident:         activeIncident,
		CorePid:                uint32(os.Getpid()), //nolint:gosec // G115: pid cabe en uint32
		UptimeSec:              coreSaturatingSub(nowMs, ci.startMs) / 1000,
		Host:                   hostPtr(collectHost()),
	}
}

func hostPtr(h proto.HostInfo) *proto.HostInfo { return &h }

// FormatAppStatusEs formatea el texto de estado en español de cualquier conector con el mismo criterio.
func FormatAppStatusEs(state proto.AgentState, ageSec uint64, disabledToday, portalClosed, storeClosed bool) string {
	if storeClosed {
		return "Tienda cerrada hoy"
	}
	if disabledToday {
		return "Desactivada por hoy"
	}
	if portalClosed {
		return "Cerrada en el portal"
	}
	ageLabel := "hace " + strconv.FormatUint(ageSec, 10) + " s"
	if ageSec >= 60 {
		ageLabel = "hace " + strconv.FormatUint(ageSec/60, 10) + " min"
	}
	switch state {
	case proto.AgentStateHealthy:
		return "Leyendo normal (" + ageLabel + ")"
	case proto.AgentStateRecovering:
		return "Verificando lectura (" + ageLabel + ")"
	case proto.AgentStateHunting:
		return "Revisando incidencia (" + ageLabel + ")"
	case proto.AgentStateNeedsHuman:
		return "Pide iniciar sesión"
	case proto.AgentStateOffline:
		return "Esperando internet"
	}
	return ""
}

func joinSpanishList(items []string) string {
	switch len(items) {
	case 0:
		return ""
	case 1:
		return items[0]
	case 2:
		return items[0] + " y " + items[1]
	default:
		head := strings.Join(items[:len(items)-1], ", ")
		last := items[len(items)-1]
		conj := "y"
		if strings.HasPrefix(strings.ToLower(last), "i") {
			conj = "e"
		}
		return head + " " + conj + " " + last
	}
}

func visualFromAgent(s proto.AgentState) proto.VisualState {
	switch s {
	case proto.AgentStateHealthy:
		return proto.VisualStateHealthy
	case proto.AgentStateRecovering:
		return proto.VisualStateRecovering
	case proto.AgentStateHunting:
		return proto.VisualStateHunting
	case proto.AgentStateNeedsHuman:
		return proto.VisualStateNeedsHuman
	case proto.AgentStateOffline:
		return proto.VisualStateOffline
	default:
		return proto.VisualStateHealthy
	}
}

func coreSaturatingSub(a, b uint64) uint64 {
	if a < b {
		return 0
	}
	return a - b
}
