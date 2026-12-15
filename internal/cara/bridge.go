package cara

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"

	"gato-cero-go/internal/core"
	"gato-cero-go/internal/ipc"
	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/store"
	"gato-cero-go/internal/updater"
)

// ControllerConfig groups the startup options for the cara bridge controller.
type ControllerConfig struct {
	PipeName    string
	DataDir     string
	Standalone  bool
	DemoMode    bool
	StartMascot bool
	SkipWizard  bool
	Clock       probes.Clock
}

// Controller is a thread-safe bridge between the Wails UI and gato-core (or a local fallback).
type Controller struct {
	mu         sync.Mutex
	cfg        ControllerConfig
	ipcClient  ipc.Client
	fallback   *core.CoreService
	sound      *SoundEngine
	lastSnap   proto.CoreSnapshot
	lastVisual proto.VisualState
	connected  bool
	seq        uint64
}

// NewController creates a Controller, optionally starting mascot mode and skipping the wizard.
func NewController(cfg ControllerConfig) (*Controller, error) {
	if cfg.Clock == nil {
		cfg.Clock = probes.SystemClock{}
	}
	var client ipc.Client
	if !cfg.Standalone && cfg.PipeName != "" {
		client = ipc.NewClient(cfg.PipeName)
	}
	dataDir := cfg.DataDir
	if dataDir == "" {
		dataDir = store.DefaultDataDir()
	}
	coreCfg := core.Config{
		NodeID:    proto.DefaultNodeID,
		PipeName:  cfg.PipeName,
		DataDir:   dataDir,
		LocalApps: LocalConnectorIDs,
	}
	fb, err := core.OpenWithDeps(coreCfg, cfg.Clock, nil)
	if err != nil {
		return nil, fmt.Errorf("cara: fallback core: %w", err)
	}
	c := &Controller{cfg: cfg, ipcClient: client, fallback: fb, sound: NewSoundEngine(cfg.Clock)}
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandGetSnapshot})
	c.lastSnap = snap
	c.lastVisual = snap.VisualState
	if cfg.StartMascot {
		c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandSetPresenceMode, Payload: proto.PresenceModeDesktopMascot})
	}
	if cfg.SkipWizard {
		p := c.lastSnap.Prefs
		p.WizardCompleted = true
		c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandUpdatePreferences, Payload: p})
	}
	return c, nil
}

// dispatchCara sends a CaraCommand via IPC or falls back to the local core.
func (c *Controller) dispatchCara(cmd proto.CaraCommandPayload) (proto.CoreSnapshot, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	var snap proto.CoreSnapshot
	var ok bool
	if !c.cfg.Standalone && c.ipcClient != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 1200*time.Millisecond)
		defer cancel()
		resp, err := c.ipcClient.Send(ctx, proto.IpcRequestPayload{RequestType: proto.IpcRequestCara, Payload: cmd})
		if err == nil && resp.Response == proto.IpcResponseSnapshot {
			if s, found := resp.Payload.(proto.CoreSnapshot); found {
				snap, ok = s, true
				c.connected = true
			}
		}
	}
	if !ok {
		resp := c.fallback.HandleIPC(proto.IpcRequestPayload{RequestType: proto.IpcRequestCara, Payload: cmd})
		if s, found := resp.Payload.(proto.CoreSnapshot); found {
			snap, ok = s, true
		}
		c.connected = c.cfg.Standalone
	}
	if ok && snap.VisualState != c.lastVisual {
		if snd, play := TransitionSoundFor(c.lastVisual, snap.VisualState, false); play {
			c.sound.Play(snd, snap.Prefs.SoundEnabled && !snap.QuietHoursActive)
		}
		c.lastVisual = snap.VisualState
	}
	c.lastSnap = snap
	return snap, ok
}

// Connected dice si la última consulta llegó al núcleo por IPC (en modo autónomo siempre true).
func (c *Controller) Connected() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected
}

// Sync performs a full snapshot refresh and returns the ViewModel.
func (c *Controller) Sync() ViewModel {
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandGetSnapshot})
	return c.ack(snap).View
}

// GetViewModel returns the current cached ViewModel without a new IPC round-trip.
func (c *Controller) GetViewModel() ViewModel {
	c.mu.Lock()
	snap, connected, demo := c.lastSnap, c.connected, c.cfg.DemoMode
	c.mu.Unlock()
	return BuildViewModel(snap, connected, demo)
}

// BuildPulseEvents produces corner and card pulse events with bounded size.
func (c *Controller) BuildPulseEvents() (PulseEvent, PulseEvent) {
	c.mu.Lock()
	c.seq++
	seq, snap, connected := c.seq, c.lastSnap, c.connected
	c.mu.Unlock()
	toast := ""
	if snap.LastFocusToast != nil {
		toast = *snap.LastFocusToast
	}
	base := PulseEvent{
		Seq: seq, VisualState: snap.VisualState.String(), HeadlineEs: snap.HeadlineEs,
		BubbleText: BubbleForState(snap.VisualState), Connected: connected,
		HasNotice: snap.ActiveNotice != nil, NeedsHuman: snap.GlobalState == proto.AgentStateNeedsHuman,
		PresenceMode: snap.Prefs.PresenceMode.String(), Toast: toast,
	}
	corner, card := base, base
	corner.Target = TargetCorner
	card.Target = TargetCard
	corner = truncatePulse(corner)
	card = truncatePulse(card)
	return corner, card
}

func truncatePulse(pe PulseEvent) PulseEvent {
	b, _ := json.Marshal(pe)
	if len(b) < MaxPulseEventBytes {
		return pe
	}
	over := len(b) - MaxPulseEventBytes + 10
	if n := len(pe.HeadlineEs) - over; n > 0 && n < len(pe.HeadlineEs) {
		pe.HeadlineEs = pe.HeadlineEs[:n]
	}
	b, _ = json.Marshal(pe)
	if len(b) < MaxPulseEventBytes {
		return pe
	}
	over = len(b) - MaxPulseEventBytes + 10
	if n := len(pe.Toast) - over; n > 0 && n < len(pe.Toast) {
		pe.Toast = pe.Toast[:n]
	}
	return pe
}

// TrayIconPNG renders the 32x32 tray icon for the current visual state.
func (c *Controller) TrayIconPNG() []byte {
	c.mu.Lock()
	snap := c.lastSnap
	c.mu.Unlock()
	return RenderTrayPNG(snap.VisualState, snap.Prefs.CoatPalette, snap.Prefs.CollarColor)
}

// SoundEngine exposes the internal sound engine for external control.
func (c *Controller) SoundEngine() *SoundEngine { return c.sound }

// FocusExistingTab requests focus on an existing browser tab.
func (c *Controller) FocusExistingTab(appID string) ActionAck {
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandFocusExistingTab, Payload: proto.CaraFocusExistingTabPayload{AppID: appID}})
	return c.ack(snap)
}

// SnoozeNeedsHuman snoozes the needs-human alert for 60 seconds.
func (c *Controller) SnoozeNeedsHuman() ActionAck {
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandSnoozeNeedsHuman, Payload: proto.SnoozeNeedsHumanPayload{DurationSec: 60}})
	return c.ack(snap)
}

// ToggleStoreClosed sets or clears the "store closed today" flag.
func (c *Controller) ToggleStoreClosed(closed bool) ActionAck {
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandToggleStoreClosedToday, Payload: closed})
	return c.ack(snap)
}

// ToggleAppDisabled enables or disables a connector for today.
func (c *Controller) ToggleAppDisabled(appID string, disabled bool) ActionAck {
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandToggleAppDisabledToday, Payload: proto.ToggleAppDisabledTodayPayload{AppID: appID, Disabled: disabled}})
	return c.ack(snap)
}

// SetPortalStoreState solicita cerrar/reabrir/consultar la tienda real tras confirmación local explícita.
func (c *Controller) SetPortalStoreState(appID, action, duration string, humanConfirmed bool) ActionAck {
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{
		Action: proto.CaraCommandSetPortalStoreState,
		Payload: proto.SetPortalStoreStatePayload{
			AppID:          appID,
			Action:         action,
			Duration:       duration,
			HumanConfirmed: humanConfirmed,
		},
	})
	return c.ack(snap)
}

// SubmitReport sends a user report and plays the meow sound.
func (c *Controller) SubmitReport(in ReportInput) ActionAck {
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandSubmitUserReport, Payload: proto.SubmitUserReportPayload{
		Chip: ChipFromSlug(in.Chip), AppID: in.AppID, Note: strPtr(in.Note), SimulateOffline: in.SimulateOffline,
	}})
	c.sound.PlayImmediate(SoundMeow, snap.Prefs.SoundEnabled)
	return c.ack(snap)
}

// PreviewReportJSON builds a sanitized JSON preview of a report without sending it.
func (c *Controller) PreviewReportJSON(in ReportInput) string {
	preview := map[string]string{
		"app_id": in.AppID, "chip": ChipFromSlug(in.Chip).String(),
		"note": proto.SanitizeText(in.Note), "source": "user_report", "preview": "true",
	}
	b, _ := json.MarshalIndent(preview, "", "  ")
	return string(b)
}

// FeedbackFish submits feedback on a delivered fish notice.
func (c *Controller) FeedbackFish(noticeID string, issueID uint64, helpful bool, comment string) ActionAck {
	var ip *uint64
	if issueID > 0 {
		ip = &issueID
	}
	var cp *string
	if strings.TrimSpace(comment) != "" {
		cp = &comment
	}
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandFeedbackFish, Payload: proto.FeedbackFishPayload{
		NoticeID: noticeID, IssueID: ip, Helpful: helpful, Comment: cp,
	}})
	return c.ack(snap)
}

// DismissNotice clears the active fish notice.
func (c *Controller) DismissNotice(noticeID string) ActionAck {
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandDismissNotice, Payload: proto.DismissNoticePayload{NoticeID: noticeID}})
	return c.ack(snap)
}

// OpenNoticeLink abre en el navegador el enlace del aviso activo (solo por clic de la persona, C3).
// El enlace sale del aviso que entregó gato-core, no del frontend, y pasa por la lista blanca.
func (c *Controller) OpenNoticeLink(noticeID string) ActionAck {
	c.mu.Lock()
	snap := c.lastSnap
	c.mu.Unlock()
	n := snap.ActiveNotice
	if n == nil || n.NoticeID != noticeID || !strings.HasPrefix(n.LinkURL, updater.AllowedChangelogPrefix) {
		ack := c.ack(snap)
		ack.Ok, ack.Message = false, "Este aviso no tiene un enlace permitido."
		return ack
	}
	ack := c.ack(snap)
	if err := openURL(n.LinkURL); err != nil {
		ack.Ok, ack.Message = false, "No se pudo abrir el navegador."
	}
	return ack
}

// InstallPendingUpdate instala la actualización pendiente (1 clic de la persona).
func (c *Controller) InstallPendingUpdate() ActionAck {
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandInstallPendingUpdate})
	return c.ack(snap)
}

// UpdateStyle applies visual style preferences.
func (c *Controller) UpdateStyle(in StyleInput) ActionAck {
	p := c.lastSnap.Prefs
	p.CatName = in.CatName
	p.PresenceMode = presenceFromSlug(in.PresenceMode)
	p.CoatPalette = CoatFromSlug(in.Coat)
	p.CollarColor = CollarFromSlug(in.Collar)
	p.HouseShape = HouseShapeFromSlug(in.HouseShape)
	p.CatSize = CatSizeFromSlug(in.CatSize)
	p.PanelMask = PanelMaskFromSlug(in.PanelMask)
	p.Theme = ThemeFromSlug(in.Theme)
	p.SoundEnabled = in.SoundEnabled
	p.PeakHoursRespect = in.PeakHoursRespect
	if in.CornerX != nil && in.CornerY != nil {
		x, y := *in.CornerX, *in.CornerY
		p.CornerX, p.CornerY = &x, &y
	}
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandUpdatePreferences, Payload: p})
	return c.ack(snap)
}

// SaveCornerPosition persists the custom screen coordinates of the draggable #corner mascot.
func (c *Controller) SaveCornerPosition(x, y int) ActionAck {
	p := c.lastSnap.Prefs
	cx, cy := x, y
	p.CornerX = &cx
	p.CornerY = &cy
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandUpdatePreferences, Payload: p})
	return c.ack(snap)
}

// ResetCornerPosition clears custom corner coordinates so #corner returns to default bottom-right.
func (c *Controller) ResetCornerPosition() ActionAck {
	p := c.lastSnap.Prefs
	p.CornerX = nil
	p.CornerY = nil
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandUpdatePreferences, Payload: p})
	return c.ack(snap)
}

// ReopenWizard resets WizardCompleted so the 3-step onboarding wizard can be repeated.
func (c *Controller) ReopenWizard() ActionAck {
	p := c.lastSnap.Prefs
	p.WizardCompleted = false
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandUpdatePreferences, Payload: p})
	return c.ack(snap)
}

// CompleteWizard finalizes the onboarding wizard.
func (c *Controller) CompleteWizard(in WizardInput) ActionAck {
	p := c.lastSnap.Prefs
	p.CatName = in.CatName
	p.CoatPalette = CoatFromSlug(in.Coat)
	p.CollarColor = CollarFromSlug(in.Collar)
	p.HouseShape = HouseShapeFromSlug(in.HouseShape)
	p.CatSize = CatSizeFromSlug(in.CatSize)
	p.WizardCompleted = true
	if in.MascotActive {
		p.PresenceMode = proto.PresenceModeDesktopMascot
	} else {
		p.PresenceMode = proto.PresenceModeTrayOnly
	}
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandUpdatePreferences, Payload: p})
	return c.ack(snap)
}

// TriggerDemoScene runs a predefined demo scenario.
func (c *Controller) TriggerDemoScene(slug string) ActionAck {
	scene, ok := DemoSceneFromSlug(slug)
	if !ok {
		return ActionAck{Ok: false, Message: "unknown demo scene: " + slug}
	}
	snap, _ := c.dispatchCara(proto.CaraCommandPayload{Action: proto.CaraCommandTriggerDemoScene, Payload: scene})
	return c.ack(snap)
}

func (c *Controller) ack(snap proto.CoreSnapshot) ActionAck {
	c.mu.Lock()
	connected, demo := c.connected, c.cfg.DemoMode
	c.mu.Unlock()
	return ActionAck{Ok: true, Message: "ok", View: BuildViewModel(snap, connected, demo)}
}

// BuildViewModel converts a CoreSnapshot into the flat ViewModel for the UI.
func BuildViewModel(snap proto.CoreSnapshot, connected, demoMode bool) ViewModel {
	focusID := "pedidosya"
	for i := range snap.Apps {
		if snap.Apps[i].State == proto.AgentStateNeedsHuman {
			focusID = snap.Apps[i].AppID
			break
		}
	}
	vm := ViewModel{
		NodeLabel: prettyNodeLabel(snap), AgentVersion: snap.AgentVersion,
		CatName: snap.Prefs.CatName, GlobalState: snap.GlobalState.String(),
		VisualState: snap.VisualState.String(), HuntingOrigin: snap.HuntingOrigin,
		HeadlineEs: snap.HeadlineEs,
		DetailEs:   snap.DetailEs, BubbleText: BubbleForState(snap.VisualState),
		FooterSummaryEs: footerSummaryEs(snap), ToastText: derefStr(snap.LastFocusToast),
		ConnectedToCore: connected, CorePID: snap.CorePid, QueuedEvents: snap.QueuedEvents,
		PortalNavigations: snap.PortalNavigationsCount, StoreClosedToday: snap.Prefs.StoreClosedToday,
		PausedConnectorsCount: countPaused(snap), NeedsHuman: snap.GlobalState == proto.AgentStateNeedsYou,
		FocusAppID: focusID, FocusAppName: core.AppDisplayNameFor(snapPolicy(snap), focusID),
		HasActiveNotice: snap.ActiveNotice != nil && !snap.ActiveNotice.DeferredByPeakHours,
		PresenceMode:    snap.Prefs.PresenceMode.String(),
		Coat:            snap.Prefs.CoatPalette.String(), Collar: snap.Prefs.CollarColor.String(),
		HouseShape: snap.Prefs.HouseShape.String(), CatSize: snap.Prefs.CatSize.String(),
		PanelMask: snap.Prefs.PanelMask.String(), Theme: snap.Prefs.Theme.String(),
		SoundEnabled: snap.Prefs.SoundEnabled, WizardCompleted: snap.Prefs.WizardCompleted,
		PeakHoursActive: snap.PeakHoursActive, QuietHoursActive: snap.QuietHoursActive,
		DeferredNoticesCount: snap.DeferredNoticesCount, PeakHoursRespect: snap.Prefs.PeakHoursRespect,
		DemoMode:          demoMode,
		AllowStoreControl: snap.AllowStoreControl,
		ClockWarning:      snap.ClockWarning,
	}
	if snap.Prefs.CornerX != nil && snap.Prefs.CornerY != nil {
		vm.HasCustomCorner = true
		vm.CornerX = *snap.Prefs.CornerX
		vm.CornerY = *snap.Prefs.CornerY
	}
	vm.PendingUpdateVersion = snap.PendingUpdateVersion
	if snap.ActiveNotice != nil {
		vm.NoticeID = snap.ActiveNotice.NoticeID
		if snap.ActiveNotice.IssueID != nil {
			vm.NoticeIssueID = *snap.ActiveNotice.IssueID
		}
		vm.NoticeTitle = snap.ActiveNotice.Title
		vm.NoticeBody = snap.ActiveNotice.BodyEs
		vm.NoticeGuideSteps = snap.ActiveNotice.GuideSteps
		vm.NoticeLinkURL = snap.ActiveNotice.LinkURL
	}
	if snap.PendingFishReminder != nil {
		vm.PendingReminderID = snap.PendingFishReminder.NoticeID
		vm.PendingReminderTitle = snap.PendingFishReminder.Title
		vm.PendingReminderBody = snap.PendingFishReminder.BodyEs
	}
	if snap.ActiveIssue != nil {
		vm.HuntingReported = snap.ActiveIssue.IssueID > 0
		vm.HuntingSince = snap.ActiveIssue.OpenedAt
	}
	vm.Systems = buildSystems(snap)
	vm.RecentEvents = buildSentRows(snap)
	vm.FishHistory = buildFishHistoryRows(snap)
	vm.SimTabs = buildSimTabRows(snap)
	return vm
}

func buildSystems(snap proto.CoreSnapshot) []SystemRow {
	rows := make([]SystemRow, 0, 5)
	ts := proto.AgentStateHealthy
	if !snap.Layers.OsOnline {
		ts = proto.AgentStateOffline
	}
	tpill, tdetail := "Activo", "CRM conectado"
	if ts == proto.AgentStateOffline {
		tpill, tdetail = "Sin conexión", "Sin conexión"
	} else if snap.Prefs.StoreClosedToday {
		tpill = "Cerrada hoy"
	}
	pol := snapPolicy(snap)
	crmBadge := pol.CRMBadge()
	rows = append(rows, SystemRow{ID: "crm", Name: pol.CRMName(), StateCode: ts.String(), PillText: tpill, DetailText: tdetail,
		BadgeLabel: crmBadge.Label, BadgeBg: crmBadge.Bg, BadgeFg: crmBadge.Fg})
	for _, id := range pol.ConnectorIDs(LocalConnectorIDs) {
		first := len(rows)
		canonID := core.CanonicalAppID(id)
		var app *proto.AppView
		for i := range snap.Apps {
			if core.CanonicalAppID(snap.Apps[i].AppID) == canonID {
				app = &snap.Apps[i]
				break
			}
		}
		pd := false
		for _, d := range snap.Prefs.DisabledAppsToday {
			if core.CanonicalAppID(d) == canonID {
				pd = true
				break
			}
		}
		if app != nil {
			dis := app.DisabledToday || pd
			detail := strings.TrimSpace(app.StatusEs)
			if detail == "" {
				detail = core.FormatAppStatusEs(app.State, app.LastReadAgeSec, dis, app.PortalStoreClosed, snap.Prefs.StoreClosedToday)
			}
			if dis && !app.DisabledToday {
				detail = "Pausada hoy"
			}
			name := strings.TrimSpace(app.DisplayName)
			if name == "" {
				name = core.AppDisplayNameFor(pol, id)
			}
			rows = append(rows, SystemRow{ID: id, Name: name, StateCode: app.State.String(),
				PillText: appPillEs(app.State, dis, snap.Prefs.StoreClosedToday), DetailText: detail,
				DisabledToday: dis, CanTogglePause: true, NeedsHuman: app.State == proto.AgentStateNeedsHuman,
				StoreControlReady: app.StoreControlReady, StoreActionStatus: app.StoreActionStatus,
				StoreActionDetail: app.StoreActionDetail, StoreVerifiedState: app.StoreVerifiedState,
				StoreReopensAt: app.StoreReopensAt, StoreStateStale: app.StoreStateStale})
		} else {
			st := proto.AgentStateHealthy
			if !snap.Layers.OsOnline {
				st = proto.AgentStateOffline
			}
			detail := "Sin incidentes"
			if pd {
				detail = "Pausada hoy"
			} else if st == proto.AgentStateOffline {
				detail = "Sin conexión"
			} else if snap.Prefs.StoreClosedToday {
				detail = "Tienda cerrada hoy"
			}
			rows = append(rows, SystemRow{ID: id, Name: core.AppDisplayNameFor(pol, id), StateCode: st.String(),
				PillText: appPillEs(st, pd, snap.Prefs.StoreClosedToday), DetailText: detail,
				DisabledToday: pd, CanTogglePause: true})
		}
		if c, ok := pol.Connector(id); ok && len(rows) > first {
			if strings.TrimSpace(c.DisplayName) != "" {
				rows[first].Name = strings.TrimSpace(c.DisplayName)
			}
			if c.Badge != nil && strings.TrimSpace(c.Badge.Label) != "" {
				rows[first].BadgeLabel, rows[first].BadgeBg, rows[first].BadgeFg = c.Badge.Label, c.Badge.Bg, c.Badge.Fg
			}
		}
	}
	return rows
}

// snapPolicy reconstruye la parte de la política del realm que viaja en el snapshot.
func snapPolicy(snap proto.CoreSnapshot) proto.RemotePolicy {
	return proto.RemotePolicy{Realm: snap.Realm, Connectors: snap.Connectors}
}

func buildSentRows(snap proto.CoreSnapshot) []SentRow {
	rows := make([]SentRow, 0, len(snap.RecentSent))
	for _, ev := range snap.RecentSent {
		preview, _ := json.MarshalIndent(ev.SanitizedJSON, "", "  ")
		rows = append(rows, SentRow{EventID: ev.EventID, Timestamp: ev.Timestamp, Summary: ev.SummaryEs, Delivered: ev.Delivered, JSONPreview: string(preview)})
	}
	return rows
}

func buildFishHistoryRows(snap proto.CoreSnapshot) []FishHistoryRow {
	rows := make([]FishHistoryRow, 0, len(snap.FishHistory))
	for _, it := range snap.FishHistory {
		var iid uint64
		if it.IssueID != nil {
			iid = *it.IssueID
		}
		rows = append(rows, FishHistoryRow{
			NoticeID:    it.NoticeID,
			IssueID:     iid,
			Title:       it.Title,
			BodyEs:      it.BodyEs,
			DeliveredAt: it.DeliveredAt,
			Feedback:    it.Feedback,
			RatedAt:     it.RatedAt,
		})
	}
	return rows
}

func buildSimTabRows(snap proto.CoreSnapshot) []SimTabRow {
	rows := make([]SimTabRow, 0, len(snap.SimTabs))
	for _, t := range snap.SimTabs {
		rows = append(rows, SimTabRow{AppID: t.AppID, Title: t.Title, Focused: t.Focused, AuthWall: t.AuthWall})
	}
	return rows
}

func footerSummaryEs(snap proto.CoreSnapshot) string {
	if snap.ActiveIssue != nil {
		st := "Soporte lo está viendo"
		switch snap.ActiveIssue.Status {
		case "closed":
			st = "Resuelto ✓"
		case "reopened":
			st = "Reabierto para soporte"
		case "queued":
			st = "Guardado en esta PC"
		case "verified_deployed":
			st = "Arreglo verificado"
		}
		return fmt.Sprintf("Último aviso: #%d · %s", snap.ActiveIssue.IssueID, st)
	}
	if snap.LastSyncAgeSec != nil {
		age := *snap.LastSyncAgeSec
		if age >= 60 {
			return fmt.Sprintf("Al día · revisado hace %d min", age/60)
		}
		return fmt.Sprintf("Al día · revisado hace %d s", age)
	}
	return "Sin reportes recientes"
}

func appPillEs(state proto.AgentState, disabled, storeClosed bool) string {
	if disabled {
		return "Pausada hoy"
	}
	if storeClosed && state == proto.AgentStateAllClear {
		return "Cerrada hoy"
	}
	switch state {
	case proto.AgentStateAllClear:
		return "ALL CLEAR"
	case proto.AgentStateProwling:
		return "Atento"
	case proto.AgentStateHunting:
		return "Cazando"
	case proto.AgentStateNeedsYou:
		return "NEEDS YOU"
	case proto.AgentStateOffline:
		return "Sin red"
	}
	return ""
}

// prettyNodeLabel muestra el nombre del realm (de la política); sin realm, el id de la estación.
func prettyNodeLabel(snap proto.CoreSnapshot) string {
	if snap.Realm != nil {
		if n := strings.TrimSpace(snap.Realm.Name); n != "" {
			return n
		}
	}
	return snap.NodeID
}

func countPaused(snap proto.CoreSnapshot) int {
	n := 0
	for _, id := range snapPolicy(snap).ConnectorIDs(LocalConnectorIDs) {
		if containsStr(snap.Prefs.DisabledAppsToday, id) {
			n++
			continue
		}
		for i := range snap.Apps {
			if snap.Apps[i].AppID == id && snap.Apps[i].DisabledToday {
				n++
				break
			}
		}
	}
	return n
}

func containsStr(list []string, target string) bool {
	for _, s := range list {
		if s == target {
			return true
		}
	}
	return false
}

func presenceFromSlug(slug string) proto.PresenceMode {
	if strings.EqualFold(strings.TrimSpace(slug), "desktop_mascot") {
		return proto.PresenceModeDesktopMascot
	}
	return proto.PresenceModeTrayOnly
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func derefStr(p *string) string {
	if p != nil {
		return *p
	}
	return ""
}
