package proto

import (
	"encoding/json"
	"fmt"
	"strings"
)

// DefaultPipeName is the default Windows Named Pipe path for local IPC between `gato-core` and local clients.
const DefaultPipeName = `\\.\pipe\gato-cero-core`

// DefaultWorkerURL is the default local HTTP endpoint for the demo Cloudflare Worker / Durable Object simulator.
const DefaultWorkerURL = "http://127.0.0.1:8787"

// DefaultNodeID is the default station identifier for the local demo.
const DefaultNodeID = "estacion-demo-1"

// DevAgentVersion marca una compilación local: con ella no corre la actualización automática.
const DevAgentVersion = "0.1.0"

// DefaultAgentVersion es la versión del agente. La Action la fija al compilar con
// -ldflags "-X gato-cero-go/internal/proto.DefaultAgentVersion=0.8.<run_number>".
var DefaultAgentVersion = "0.1.0" // literal: -ldflags -X lo reemplaza

// PresenceMode represents the visual presence mode for `gato-cara`.
type PresenceMode int

// Valores posibles (bloque y siguientes).
const (
	// PresenceModeTrayOnly shows the cat in the system tray only.
	PresenceModeTrayOnly PresenceMode = iota
	// PresenceModeDesktopMascot shows the cat as a desktop mascot.
	PresenceModeDesktopMascot
)

// String devuelve el nombre de cable de PresenceMode.
func (pm PresenceMode) String() string {
	switch pm {
	case PresenceModeTrayOnly:
		return "tray_only"
	case PresenceModeDesktopMascot:
		return "desktop_mascot"
	default:
		return ""
	}
}

// CoatPalette represents the curated cat coat palette.
type CoatPalette int

// Valores posibles (bloque y siguientes).
const (
	// CoatPaletteNaranja represents the orange coat palette.
	CoatPaletteNaranja CoatPalette = iota
	// CoatPaletteTuxedo represents the tuxedo coat palette.
	CoatPaletteTuxedo
	// CoatPaletteSiames represents the siames coat palette.
	CoatPaletteSiames
	// CoatPaletteGris represents the grey coat palette.
	CoatPaletteGris
	// CoatPaletteCalico represents the calico coat palette.
	CoatPaletteCalico
)

// String devuelve el nombre de cable de CoatPalette.
func (cp CoatPalette) String() string {
	switch cp {
	case CoatPaletteNaranja:
		return "naranja"
	case CoatPaletteTuxedo:
		return "tuxedo"
	case CoatPaletteSiames:
		return "siames"
	case CoatPaletteGris:
		return "gris"
	case CoatPaletteCalico:
		return "calico"
	default:
		return ""
	}
}

// CollarColor represents the curated collar accent color.
type CollarColor int

// Valores posibles (bloque y siguientes).
const (
	// CollarColorRojo represents the red collar color.
	CollarColorRojo CollarColor = iota
	// CollarColorAzul represents the blue collar color.
	CollarColorAzul
	// CollarColorVerde represents the green collar color.
	CollarColorVerde
	// CollarColorDorado represents the golden collar color.
	CollarColorDorado
	// CollarColorMorado represents the purple collar color.
	CollarColorMorado
)

// String devuelve el nombre de cable de CollarColor.
func (cc CollarColor) String() string {
	switch cc {
	case CollarColorRojo:
		return "rojo"
	case CollarColorAzul:
		return "azul"
	case CollarColorVerde:
		return "verde"
	case CollarColorDorado:
		return "dorado"
	case CollarColorMorado:
		return "morado"
	default:
		return ""
	}
}

// UITheme represents the UI color theme preference.
type UITheme int

// Valores posibles (bloque y siguientes).
const (
	// UIThemeSystem uses the system's default theme.
	UIThemeSystem UITheme = iota
	// UIThemeLight uses a light theme.
	UIThemeLight
	// UIThemeDark uses a dark theme.
	UIThemeDark
)

// String devuelve el nombre de cable de UITheme.
func (ut UITheme) String() string {
	switch ut {
	case UIThemeSystem:
		return "system"
	case UIThemeLight:
		return "light"
	case UIThemeDark:
		return "dark"
	default:
		return ""
	}
}

// CatHouseShape represents the visual shape of the cat's corner home container.
type CatHouseShape int

// Valores posibles (bloque y siguientes).
const (
	// CatHouseShapeRoundedSquare represents a rounded square house shape.
	CatHouseShapeRoundedSquare CatHouseShape = iota
	// CatHouseShapeCircle represents a circular house shape.
	CatHouseShapeCircle
	// CatHouseShapeInvisible represents an invisible house shape.
	CatHouseShapeInvisible
)

// String devuelve el nombre de cable de CatHouseShape.
func (chs CatHouseShape) String() string {
	switch chs {
	case CatHouseShapeRoundedSquare:
		return "rounded_square"
	case CatHouseShapeCircle:
		return "circle"
	case CatHouseShapeInvisible:
		return "invisible"
	default:
		return ""
	}
}

// CatSize represents the visual size of the 32x32 corner cat sprite.
type CatSize int

// Valores posibles (bloque y siguientes).
const (
	// CatSizeSmall represents a small cat size.
	CatSizeSmall CatSize = iota
	// CatSizeMedium represents a medium cat size.
	CatSizeMedium
	// CatSizeLarge represents a large cat size.
	CatSizeLarge
)

// String devuelve el nombre de cable de CatSize.
func (cs CatSize) String() string {
	switch cs {
	case CatSizeSmall:
		return "small"
	case CatSizeMedium:
		return "medium"
	case CatSizeLarge:
		return "large"
	default:
		return ""
	}
}

// PanelMask represents the visual frame/mask style for the Control Panel.
type PanelMask int

// Valores posibles (PanelMaskVanilla y siguientes).
const (
	PanelMaskVanilla PanelMask = iota
	PanelMaskCatEars
	PanelMaskCrystal
)

// String devuelve el nombre de cable de PanelMask.
func (pm PanelMask) String() string {
	switch pm {
	case PanelMaskVanilla:
		return "vanilla"
	case PanelMaskCatEars:
		return "cat_ears"
	case PanelMaskCrystal:
		return "crystal"
	default:
		return ""
	}
}

// UserPreferences represents opt-in user preferences persisted locally.
type UserPreferences struct {
	PresenceMode      PresenceMode  `json:"presence_mode"`
	CatName           string        `json:"cat_name"`
	CoatPalette       CoatPalette   `json:"coat_palette"`
	CollarColor       CollarColor   `json:"collar_color"`
	HouseShape        CatHouseShape `json:"house_shape"`
	CatSize           CatSize       `json:"cat_size"`
	PanelMask         PanelMask     `json:"panel_mask"`
	WizardCompleted   bool          `json:"wizard_completed"`
	Theme             UITheme       `json:"theme"`
	SoundEnabled      bool          `json:"sound_enabled"`
	StoreClosedToday  bool          `json:"store_closed_today"`
	DisabledAppsToday []string      `json:"disabled_apps_today"`
	DisabledAppsDate  string        `json:"disabled_apps_date,omitempty"`
	StoreClosedDate   string        `json:"store_closed_date,omitempty"`
	QuietHours        []TimeWindow  `json:"quiet_hours"`
	PeakHoursRespect  bool          `json:"peak_hours_respect"`
	CornerX           *int          `json:"corner_x,omitempty"`
	CornerY           *int          `json:"corner_y,omitempty"`
}

// DefaultUserPreferences devuelve las preferencias por defecto del usuario.
func DefaultUserPreferences() UserPreferences {
	return UserPreferences{
		PresenceMode:      PresenceModeTrayOnly,
		CatName:           "Mishi",
		CoatPalette:       CoatPaletteNaranja,
		CollarColor:       CollarColorRojo,
		HouseShape:        CatHouseShapeRoundedSquare,
		CatSize:           CatSizeMedium,
		PanelMask:         PanelMaskCatEars,
		WizardCompleted:   false,
		Theme:             UIThemeSystem,
		SoundEnabled:      true,
		StoreClosedToday:  false,
		DisabledAppsToday: []string{},
		QuietHours:        []TimeWindow{NewTimeWindow(22, 30, 10, 0)},
		PeakHoursRespect:  true,
	}
}

// UserReportChip represents quick-report chips shown in `gato-cara`.
type UserReportChip int

// Valores posibles (UserReportChipNoOrders y siguientes).
const (
	UserReportChipNoOrders UserReportChip = iota
	UserReportChipSlow
	UserReportChipScreenChanged
	UserReportChipOther
)

// String devuelve el nombre de cable de UserReportChip.
func (urc UserReportChip) String() string {
	switch urc {
	case UserReportChipNoOrders:
		return "no_orders"
	case UserReportChipSlow:
		return "slow"
	case UserReportChipScreenChanged:
		return "screen_changed"
	case UserReportChipOther:
		return "other"
	default:
		return ""
	}
}

// LabelEs devuelve la etiqueta en español del chip.
func (urc UserReportChip) LabelEs() string {
	switch urc {
	case UserReportChipNoOrders:
		return "No entran pedidos"
	case UserReportChipSlow:
		return "Va lento"
	case UserReportChipScreenChanged:
		return "Cambió la pantalla"
	case UserReportChipOther:
		return "Otra cosa"
	default:
		return ""
	}
}

// DemoScene represents predefined end-to-end demo scenes.
type DemoScene int

// Valores posibles (DemoSceneHealthyReset y siguientes).
const (
	DemoSceneHealthyReset DemoScene = iota
	DemoSceneRecovering
	DemoSceneWorkerStall
	DemoSceneWorkerAsleep
	DemoSceneCaptureRot
	DemoSceneNetworkFlapShort15s
	DemoSceneNetworkFlapLong5m
	DemoSceneAuthWall
	DemoSceneTabOrphaned
	DemoSceneStoreClosed
	DemoSceneUserReport
	DemoSceneDeployVerifiedFish
)

// String devuelve el nombre de cable de DemoScene.
func (ds DemoScene) String() string {
	switch ds {
	case DemoSceneHealthyReset:
		return "healthy_reset"
	case DemoSceneRecovering:
		return "recovering"
	case DemoSceneWorkerStall:
		return "worker_stall"
	case DemoSceneWorkerAsleep:
		return "worker_asleep"
	case DemoSceneCaptureRot:
		return "capture_rot"
	case DemoSceneNetworkFlapShort15s:
		return "network_flap_short_15s"
	case DemoSceneNetworkFlapLong5m:
		return "network_flap_long_5m"
	case DemoSceneAuthWall:
		return "auth_wall"
	case DemoSceneTabOrphaned:
		return "tab_orphaned"
	case DemoSceneStoreClosed:
		return "store_closed"
	case DemoSceneUserReport:
		return "user_report"
	case DemoSceneDeployVerifiedFish:
		return "deploy_verified_fish"
	default:
		return ""
	}
}

// AppView represents per-app view rendered in `gato-cara`.
type AppView struct {
	AppID              string        `json:"app_id"`
	DisplayName        string        `json:"display_name"`
	State              AgentState    `json:"state"`
	LastReadAgeSec     uint64        `json:"last_read_age_sec"`
	Capture            CaptureStatus `json:"capture"`
	DisabledToday      bool          `json:"disabled_today"`
	PortalStoreClosed  bool          `json:"portal_store_closed"`
	TabID              *uint32       `json:"tab_id,omitempty"`
	StatusEs           string        `json:"status_es"`
	StoreControlReady  bool          `json:"store_control_ready,omitempty"`
	StoreActionStatus  string        `json:"store_action_status,omitempty"`
	StoreActionDetail  string        `json:"store_action_detail,omitempty"`
	StoreVerifiedState string        `json:"store_verified_state,omitempty"`
	StoreReopensAt     string        `json:"store_reopens_at,omitempty"`
	StoreStateStale    bool          `json:"store_state_stale,omitempty"`
}

// FishNotice represents human-friendly notice delivered after `VerifyDeploy`.
type FishNotice struct {
	NoticeID            string     `json:"notice_id"`
	IssueID             *uint64    `json:"issue_id,omitempty"`
	Title               string     `json:"title"`
	BodyEs              string     `json:"body_es"`
	Kind                NoticeKind `json:"kind"`
	GuideSteps          []string   `json:"guide_steps"`
	CreatedAt           string     `json:"created_at"`
	DeferredByPeakHours bool       `json:"deferred_by_peak_hours"`
	// LinkURL es un enlace opcional (p. ej. «Qué cambió»); la cara solo lo abre con clic de la persona.
	LinkURL string `json:"link_url,omitempty"`
}

// FishHistoryItem persiste un aviso/solución entregado para calificación diferida (TTL 30 días).
type FishHistoryItem struct {
	NoticeID     string  `json:"notice_id"`
	IssueID      *uint64 `json:"issue_id,omitempty"`
	Title        string  `json:"title"`
	BodyEs       string  `json:"body_es"`
	DeliveredAt  string  `json:"delivered_at"`
	DeliveredMs  uint64  `json:"delivered_ms"`
	Feedback     string  `json:"feedback"` // "pending" | "helpful" | "still_broken"
	RatedAt      string  `json:"rated_at,omitempty"`
	RemindedOnce bool    `json:"reminded_once"`
}

// IssueSummary represents a summary of the currently tracked GitHub Issue.
type IssueSummary struct {
	IssueID  uint64       `json:"issue_id"`
	Code     IncidentCode `json:"code"`
	AppID    string       `json:"app_id"`
	TitleEs  string       `json:"title_es"`
	Status   string       `json:"status"`
	OpenedAt string       `json:"opened_at"`
}

// SentHistoryItem represents a read-only transparency item shown in "Qué ha enviado el gato".
type SentHistoryItem struct {
	EventID       string          `json:"event_id"`
	Seq           uint64          `json:"seq"`
	Timestamp     string          `json:"timestamp"`
	SummaryEs     string          `json:"summary_es"`
	Delivered     bool            `json:"delivered"`
	SanitizedJSON json.RawMessage `json:"sanitized_json"`
}

// SimTab represents a simulated portal tab tracked for C3 focus verification.
type SimTab struct {
	TabID    uint32 `json:"tab_id"`
	AppID    string `json:"app_id"`
	Title    string `json:"title"`
	URLPath  string `json:"url_path"`
	Focused  bool   `json:"focused"`
	AuthWall bool   `json:"auth_wall"`
}

// CoreSnapshot represents a rich read-only snapshot served by `gato-core` to `gato-cara`.
type CoreSnapshot struct {
	NodeID                 string            `json:"node_id"`
	AgentVersion           string            `json:"agent_version"`
	GlobalState            AgentState        `json:"global_state"`
	VisualState            VisualState       `json:"visual_state"`
	HeadlineEs             string            `json:"headline_es"`
	DetailEs               string            `json:"detail_es"`
	Apps                   []AppView         `json:"apps"`
	Layers                 TelemetryLayers   `json:"layers"`
	QueuedEvents           int               `json:"queued_events"`
	LastSyncAgeSec         *uint64           `json:"last_sync_age_sec,omitempty"`
	PortalNavigationsCount uint64            `json:"portal_navigations_count"`
	ActiveNotice           *FishNotice       `json:"active_notice,omitempty"`
	ActiveIssue            *IssueSummary     `json:"active_issue,omitempty"`
	RecentSent             []SentHistoryItem `json:"recent_sent"`
	Prefs                  UserPreferences   `json:"prefs"`
	PeakHoursActive        bool              `json:"peak_hours_active"`
	QuietHoursActive       bool              `json:"quiet_hours_active"`
	DeferredNoticesCount   int               `json:"deferred_notices_count"`
	CorePid                uint32            `json:"core_pid"`
	UptimeSec              uint64            `json:"uptime_sec"`
	SimTabs                []SimTab          `json:"sim_tabs"`
	LastFocusToast         *string           `json:"last_focus_toast,omitempty"`
	HuntingOrigin          string            `json:"hunting_origin,omitempty"`
	FishHistory            []FishHistoryItem `json:"fish_history,omitempty"`
	PendingFishReminder    *FishHistoryItem  `json:"pending_fish_reminder,omitempty"`
	// PendingUpdateVersion: versión nueva ya bajada y verificada que espera el horario 00:00-10:00 o 1 clic.
	PendingUpdateVersion string `json:"pending_update_version,omitempty"`
	// Realm y Connectors vienen de la política del realm (SyncPolicy); vacíos = genérico.
	Realm             *RealmProfile   `json:"realm,omitempty"`
	Connectors        []ConnectorSpec `json:"connectors,omitempty"`
	AllowStoreControl bool            `json:"allow_store_control,omitempty"`
	ClockWarning      string          `json:"clock_warning,omitempty"`
}

// NodeDiagSnapshot represents a technical diagnostic snapshot served to `gatoctl diag`.
type NodeDiagSnapshot struct {
	NodeID                 string                  `json:"node_id"`
	AgentVersion           string                  `json:"agent_version"`
	Timestamp              string                  `json:"timestamp"`
	GlobalState            AgentState              `json:"global_state"`
	Layers                 TelemetryLayers         `json:"layers"`
	Apps                   map[string]AppTelemetry `json:"apps"`
	QueuedEvents           int                     `json:"queued_events"`
	LastSeq                uint64                  `json:"last_seq"`
	PortalNavigationsCount uint64                  `json:"portal_navigations_count"`
	PeakHoursActive        bool                    `json:"peak_hours_active"`
	QuietHoursActive       bool                    `json:"quiet_hours_active"`
	StoreClosedToday       bool                    `json:"store_closed_today"`
	ActiveIncident         *IncidentPayload        `json:"active_incident,omitempty"`
	CorePid                uint32                  `json:"core_pid"`
	UptimeSec              uint64                  `json:"uptime_sec"`
	// Host son los datos de la PC (28/11); nil en versiones anteriores.
	Host *HostInfo `json:"host,omitempty"`
}

// HostInfo describe la PC donde vive Gato Cero, para soporte. Nunca lleva el nombre del equipo ni del usuario de Windows.
type HostInfo struct {
	OS             string `json:"os"`
	Arch           string `json:"arch"`
	CPUs           int    `json:"cpus"`
	MemTotalMB     uint64 `json:"mem_total_mb"`
	MemFreeMB      uint64 `json:"mem_free_mb"`
	MemLoadPct     uint32 `json:"mem_load_pct"`
	DiskTotalMB    uint64 `json:"disk_total_mb"`
	DiskFreeMB     uint64 `json:"disk_free_mb"`
	OSUptimeSec    uint64 `json:"os_uptime_sec"`
	ChromeVersion  string `json:"chrome_version"`
	ChromeRunning  bool   `json:"chrome_running"`
	NetworkOnline  bool   `json:"network_online"`
	DefaultPrinter string `json:"default_printer"`
}

// CaraCommand represents commands sent from `gato-cara` UI to `gato-core`.
type CaraCommand int

// Valores posibles (CaraCommandGetSnapshot y siguientes).
const (
	CaraCommandGetSnapshot CaraCommand = iota
	CaraCommandFocusExistingTab
	CaraCommandSnoozeNeedsHuman
	CaraCommandSubmitUserReport
	CaraCommandSetPresenceMode
	CaraCommandUpdatePreferences
	CaraCommandToggleStoreClosedToday
	CaraCommandToggleAppDisabledToday
	CaraCommandFeedbackFish
	CaraCommandDismissNotice
	CaraCommandTriggerDemoScene
	// CaraCommandInstallPendingUpdate instala la actualización pendiente (1 clic de la persona).
	CaraCommandInstallPendingUpdate
	// CaraCommandSetPortalStoreState solicita cerrar/reabrir/consultar una tienda real tras confirmación local.
	CaraCommandSetPortalStoreState
)

// String devuelve el nombre de cable de CaraCommand.
func (cc CaraCommand) String() string {
	switch cc {
	case CaraCommandGetSnapshot:
		return "get_snapshot"
	case CaraCommandFocusExistingTab:
		return "focus_existing_tab"
	case CaraCommandSnoozeNeedsHuman:
		return "snooze_needs_human"
	case CaraCommandSubmitUserReport:
		return "submit_user_report"
	case CaraCommandSetPresenceMode:
		return "set_presence_mode"
	case CaraCommandUpdatePreferences:
		return "update_preferences"
	case CaraCommandToggleStoreClosedToday:
		return "toggle_store_closed_today"
	case CaraCommandToggleAppDisabledToday:
		return "toggle_app_disabled_today"
	case CaraCommandFeedbackFish:
		return "feedback_fish"
	case CaraCommandDismissNotice:
		return "dismiss_notice"
	case CaraCommandTriggerDemoScene:
		return "trigger_demo_scene"
	case CaraCommandInstallPendingUpdate:
		return "install_pending_update"
	case CaraCommandSetPortalStoreState:
		return "set_portal_store_state"
	default:
		return ""
	}
}

// SetPortalStoreStatePayload solicita una acción explícita sobre la tienda real en un conector.
type SetPortalStoreStatePayload struct {
	AppID             string `json:"app_id"`
	Action            string `json:"action"`
	Duration          string `json:"duration,omitempty"`
	HumanConfirmed    bool   `json:"human_confirmed"`
	ConfirmationNonce string `json:"confirmation_nonce,omitempty"`
}

// CaraFocusExistingTabPayload represents the payload for FocusExistingTab command.
type CaraFocusExistingTabPayload struct {
	AppID string `json:"app_id"`
}

// SnoozeNeedsHumanPayload represents the payload for SnoozeNeedsHuman command.
type SnoozeNeedsHumanPayload struct {
	DurationSec uint64 `json:"duration_sec"`
}

// SubmitUserReportPayload represents the payload for SubmitUserReport command.
type SubmitUserReportPayload struct {
	Chip            UserReportChip `json:"chip"`
	AppID           string         `json:"app_id"`
	Note            *string        `json:"note,omitempty"`
	SimulateOffline bool           `json:"simulate_offline"`
}

// SetPresenceModePayload represents the payload for SetPresenceMode command (legacy wrapper; wire format uses PresenceMode directly).
type SetPresenceModePayload struct {
	PresenceMode PresenceMode `json:"presence_mode"`
}

// UpdatePreferencesPayload represents the payload for UpdatePreferences command (legacy wrapper; wire format uses UserPreferences directly).
type UpdatePreferencesPayload struct {
	UserPreferences UserPreferences `json:"user_preferences"`
}

// ToggleStoreClosedTodayPayload represents the payload for ToggleStoreClosedToday command (legacy wrapper; wire format uses bool directly).
type ToggleStoreClosedTodayPayload struct {
	StoreClosedToday bool `json:"store_closed_today"`
}

// ToggleAppDisabledTodayPayload represents the payload for ToggleAppDisabledToday command.
type ToggleAppDisabledTodayPayload struct {
	AppID    string `json:"app_id"`
	Disabled bool   `json:"disabled"`
}

// FeedbackFishPayload represents the payload for FeedbackFish command.
type FeedbackFishPayload struct {
	NoticeID string  `json:"notice_id"`
	IssueID  *uint64 `json:"issue_id,omitempty"`
	Helpful  bool    `json:"helpful"`
	Comment  *string `json:"comment,omitempty"`
}

// DismissNoticePayload represents the payload for DismissNotice command.
type DismissNoticePayload struct {
	NoticeID string `json:"notice_id"`
}

// TriggerDemoScenePayload represents the payload for TriggerDemoScene command (legacy wrapper; wire format uses DemoScene directly).
type TriggerDemoScenePayload struct {
	DemoScene DemoScene `json:"demo_scene"`
}

// CaraCommandPayload represents the tagged envelope `{"action": ..., "payload": ...}` for `CaraCommand`.
type CaraCommandPayload struct {
	Action  CaraCommand
	Payload any
}

// SimCommandPayload represents the tagged envelope `{"sim": ..., "payload": ...}` for `SimCommand`.
type SimCommandPayload struct {
	Command SimCommand
	Payload any
}

// NmPayloadEnvelope represents the tagged envelope `{"event": ..., "payload": ...}` for `NmPayload`.
type NmPayloadEnvelope struct {
	Event   NmPayload
	Payload any
}

// SimCommand represents commands sent by `gato-sim` to inject Track 1 scenarios.
type SimCommand int

// Valores posibles (SimCommandRunScene y siguientes).
const (
	SimCommandRunScene SimCommand = iota
	SimCommandInjectSignal
	SimCommandAdvanceClock
	SimCommandSimulateDeploy
	SimCommandForceOfflineQueueTest
	SimCommandReset
)

// String devuelve el nombre de cable de SimCommand.
func (sc SimCommand) String() string {
	switch sc {
	case SimCommandRunScene:
		return "run_scene"
	case SimCommandInjectSignal:
		return "inject_signal"
	case SimCommandAdvanceClock:
		return "advance_clock"
	case SimCommandSimulateDeploy:
		return "simulate_deploy"
	case SimCommandForceOfflineQueueTest:
		return "force_offline_queue_test"
	case SimCommandReset:
		return "reset"
	default:
		return ""
	}
}

// RunScenePayload represents the payload for RunScene command.
type RunScenePayload struct {
	DemoScene DemoScene `json:"demo_scene"`
}

// InjectSignalPayload represents the payload for InjectSignal command.
type InjectSignalPayload struct {
	AdvanceMs uint64 `json:"advance_ms"`
	Signal    Signal `json:"signal"`
}

// AdvanceClockPayload represents the payload for AdvanceClock command.
type AdvanceClockPayload struct {
	Ms uint64 `json:"ms"`
}

// SimulateDeployPayload represents the payload for SimulateDeploy command.
type SimulateDeployPayload struct {
	IssueID         uint64   `json:"issue_id"`
	SummaryEs       string   `json:"summary_es"`
	GuideSteps      []string `json:"guide_steps,omitempty"`
	IgnorePeakHours bool     `json:"ignore_peak_hours"`
}

// ForceOfflineQueueTestPayload represents the payload for ForceOfflineQueueTest command.
type ForceOfflineQueueTestPayload struct {
	DurationSec        uint64 `json:"duration_sec"`
	EventsDuringOutage uint32 `json:"events_during_outage"`
}

// NmPayload represents the payload carried by Chrome Native Messaging.
type NmPayload int

// Valores posibles (NmPayloadHeartbeat y siguientes).
const (
	NmPayloadHeartbeat NmPayload = iota
	NmPayloadAppRead
	NmPayloadCaptureRot
	NmPayloadAuthWall
	NmPayloadTabOrphaned
	NmPayloadPortalStoreClosed
	NmPayloadCommandResult
	// NmPayloadTakeCommands: gato-nm-host (con puerto persistente abierto) toma las órdenes
	// gato-cmd-v1 pendientes para la extensión. Sin payload; se entregan una sola vez.
	NmPayloadTakeCommands
)

// String devuelve el nombre de cable de NmPayload.
func (np NmPayload) String() string {
	switch np {
	case NmPayloadHeartbeat:
		return "heartbeat"
	case NmPayloadAppRead:
		return "app_read"
	case NmPayloadCaptureRot:
		return "capture_rot"
	case NmPayloadAuthWall:
		return "auth_wall"
	case NmPayloadTabOrphaned:
		return "tab_orphaned"
	case NmPayloadPortalStoreClosed:
		return "portal_store_closed"
	case NmPayloadCommandResult:
		return "command_result"
	case NmPayloadTakeCommands:
		return "take_commands"
	default:
		return ""
	}
}

// HeartbeatPayload represents the payload for Heartbeat command.
type HeartbeatPayload struct {
	ChromeRunning         bool     `json:"chrome_running"`
	ExtensionVersion      string   `json:"extension_version"`
	PingMs                *uint32  `json:"ping_ms,omitempty"`
	WorkerAsleep          bool     `json:"worker_asleep"`
	StoreControlReadyApps []string `json:"store_control_ready_apps,omitempty"`
	OpenTabApps           []string `json:"open_tab_apps,omitempty"`
}

// AppReadPayload represents the payload for AppRead command.
type AppReadPayload struct {
	AppID            string           `json:"app_id"`
	URLPath          *string          `json:"url_path,omitempty"`
	CaptureShape     *json.RawMessage `json:"capture_shape,omitempty"`
	ExtensionVersion string           `json:"extension_version"`
}

// CaptureRotPayload represents the payload for CaptureRot command.
type CaptureRotPayload struct {
	AppID            string          `json:"app_id"`
	URLPath          string          `json:"url_path"`
	CaptureShape     json.RawMessage `json:"capture_shape"`
	ExtensionVersion string          `json:"extension_version"`
}

// AuthWallPayload represents the payload for AuthWall command.
type AuthWallPayload struct {
	AppID            string  `json:"app_id"`
	HTTPStatus       *uint16 `json:"http_status,omitempty"`
	URLPath          string  `json:"url_path"`
	ExtensionVersion string  `json:"extension_version"`
}

// TabOrphanedPayload represents the payload for TabOrphaned command.
type TabOrphanedPayload struct {
	AppID            string `json:"app_id"`
	ExtensionVersion string `json:"extension_version"`
}

// PortalStoreClosedPayload represents the payload for PortalStoreClosed command.
type PortalStoreClosedPayload struct {
	AppID  string `json:"app_id"`
	Closed bool   `json:"closed"`
}

// CommandResultPayload represents the payload for CommandResult command.
// CmdID es opcional (vacío = resultado sin orden asociada, formato anterior): enlaza el
// resultado con el cmd_id del CommandV1 que la extensión ejecutó.
type CommandResultPayload struct {
	CmdID              string  `json:"cmd_id,omitempty"`
	Ok                 bool    `json:"ok"`
	Detail             *string `json:"detail,omitempty"`
	StoreState         string  `json:"store_state,omitempty"`
	VerifiedFromPortal bool    `json:"verified_from_portal,omitempty"`
	ReopensAt          string  `json:"reopens_at,omitempty"`
	ErrorCode          string  `json:"error_code,omitempty"`
	LatencyMs          uint64  `json:"latency_ms,omitempty"`
}

// NmMessage represents the envelope sent by `gato-nm-host` with C9 origin metadata.
type NmMessage struct {
	ExtensionID    string    `json:"extension_id"`
	ChromeProfile  string    `json:"chrome_profile"`
	PortInstanceID string    `json:"port_instance_id,omitempty"`
	Payload        NmPayload `json:"payload"`
	// Payload fields
	Heartbeat         *HeartbeatPayload         `json:"heartbeat,omitempty"`
	AppRead           *AppReadPayload           `json:"app_read,omitempty"`
	CaptureRot        *CaptureRotPayload        `json:"capture_rot,omitempty"`
	AuthWall          *AuthWallPayload          `json:"auth_wall,omitempty"`
	TabOrphaned       *TabOrphanedPayload       `json:"tab_orphaned,omitempty"`
	PortalStoreClosed *PortalStoreClosedPayload `json:"portal_store_closed,omitempty"`
	CommandResult     *CommandResultPayload     `json:"command_result,omitempty"`
}

// ValidateOrigin validates `extension_id` and `chrome_profile` against `RemotePolicy` allowlists.
func (nm *NmMessage) ValidateOrigin(policy *RemotePolicy) error {
	if strings.TrimSpace(nm.ExtensionID) == "" {
		return UnauthorizedExtension(nm.ExtensionID)
	}
	if strings.TrimSpace(nm.ChromeProfile) == "" {
		return UnauthorizedProfile(nm.ChromeProfile)
	}
	if len(policy.AllowedExtensionIDs) > 0 {
		found := false
		for _, id := range policy.AllowedExtensionIDs {
			if id == nm.ExtensionID {
				found = true
				break
			}
		}
		if !found {
			return UnauthorizedExtension(nm.ExtensionID)
		}
	}
	if len(policy.AllowedChromeProfiles) > 0 {
		found := false
		for _, profile := range policy.AllowedChromeProfiles {
			if profile == nm.ChromeProfile {
				found = true
				break
			}
		}
		if !found {
			return UnauthorizedProfile(nm.ChromeProfile)
		}
	}
	return nil
}

// IpcRequest represents the unified IPC request envelope accepted by `gato-core`.
type IpcRequest int

// Valores posibles (IpcRequestCara y siguientes).
const (
	IpcRequestCara IpcRequest = iota
	IpcRequestNm
	IpcRequestSim
	IpcRequestAdmin
)

// String devuelve el nombre de cable de IpcRequest.
func (ir IpcRequest) String() string {
	switch ir {
	case IpcRequestCara:
		return "cara"
	case IpcRequestNm:
		return "nm"
	case IpcRequestSim:
		return "sim"
	case IpcRequestAdmin:
		return "admin"
	default:
		return ""
	}
}

// IpcRequestPayload represents the payload for an IpcRequest.
type IpcRequestPayload struct {
	RequestType IpcRequest
	Payload     interface{}
}

// IpcResponse represents the unified IPC response envelope returned by `gato-core`.
type IpcResponse int

// Valores posibles (IpcResponseOk y siguientes).
const (
	IpcResponseOk IpcResponse = iota
	IpcResponseSnapshot
	IpcResponseDiag
	IpcResponseAck
	IpcResponseError
	// IpcResponseCommands responde a NmPayloadTakeCommands con las órdenes gato-cmd-v1 pendientes.
	IpcResponseCommands
)

// String devuelve el nombre de cable de IpcResponse.
func (ir IpcResponse) String() string {
	switch ir {
	case IpcResponseOk:
		return "ok"
	case IpcResponseSnapshot:
		return "snapshot"
	case IpcResponseDiag:
		return "diag"
	case IpcResponseAck:
		return "ack"
	case IpcResponseError:
		return "error"
	case IpcResponseCommands:
		return "commands"
	default:
		return ""
	}
}

// IpcResponsePayload represents the payload for an IpcResponse.
type IpcResponsePayload struct {
	Response IpcResponse
	Payload  interface{}
}

// MarshalJSON implements custom JSON marshaling for CaraCommand.
func (cc CaraCommand) MarshalJSON() ([]byte, error) {
	switch cc {
	case CaraCommandGetSnapshot:
		return json.Marshal("get_snapshot")
	case CaraCommandFocusExistingTab:
		return json.Marshal("focus_existing_tab")
	case CaraCommandSnoozeNeedsHuman:
		return json.Marshal("snooze_needs_human")
	case CaraCommandSubmitUserReport:
		return json.Marshal("submit_user_report")
	case CaraCommandSetPresenceMode:
		return json.Marshal("set_presence_mode")
	case CaraCommandUpdatePreferences:
		return json.Marshal("update_preferences")
	case CaraCommandToggleStoreClosedToday:
		return json.Marshal("toggle_store_closed_today")
	case CaraCommandToggleAppDisabledToday:
		return json.Marshal("toggle_app_disabled_today")
	case CaraCommandFeedbackFish:
		return json.Marshal("feedback_fish")
	case CaraCommandDismissNotice:
		return json.Marshal("dismiss_notice")
	case CaraCommandTriggerDemoScene:
		return json.Marshal("trigger_demo_scene")
	case CaraCommandInstallPendingUpdate:
		return json.Marshal("install_pending_update")
	case CaraCommandSetPortalStoreState:
		return json.Marshal("set_portal_store_state")
	default:
		return nil, fmt.Errorf("unknown cara command: %d", cc)
	}
}

// UnmarshalJSON implements custom JSON unmarshaling for CaraCommand.
func (cc *CaraCommand) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	switch s {
	case "get_snapshot":
		*cc = CaraCommandGetSnapshot
	case "focus_existing_tab":
		*cc = CaraCommandFocusExistingTab
	case "snooze_needs_human":
		*cc = CaraCommandSnoozeNeedsHuman
	case "submit_user_report":
		*cc = CaraCommandSubmitUserReport
	case "set_presence_mode":
		*cc = CaraCommandSetPresenceMode
	case "update_preferences":
		*cc = CaraCommandUpdatePreferences
	case "toggle_store_closed_today":
		*cc = CaraCommandToggleStoreClosedToday
	case "toggle_app_disabled_today":
		*cc = CaraCommandToggleAppDisabledToday
	case "feedback_fish":
		*cc = CaraCommandFeedbackFish
	case "dismiss_notice":
		*cc = CaraCommandDismissNotice
	case "trigger_demo_scene":
		*cc = CaraCommandTriggerDemoScene
	case "install_pending_update":
		*cc = CaraCommandInstallPendingUpdate
	case "set_portal_store_state":
		*cc = CaraCommandSetPortalStoreState
	default:
		return fmt.Errorf("unknown cara command: %s", s)
	}

	return nil
}

// MarshalJSON implements custom JSON marshaling for SimCommand.
func (sc SimCommand) MarshalJSON() ([]byte, error) {
	switch sc {
	case SimCommandRunScene:
		return json.Marshal("run_scene")
	case SimCommandInjectSignal:
		return json.Marshal("inject_signal")
	case SimCommandAdvanceClock:
		return json.Marshal("advance_clock")
	case SimCommandSimulateDeploy:
		return json.Marshal("simulate_deploy")
	case SimCommandForceOfflineQueueTest:
		return json.Marshal("force_offline_queue_test")
	case SimCommandReset:
		return json.Marshal("reset")
	default:
		return nil, fmt.Errorf("unknown sim command: %d", sc)
	}
}

// UnmarshalJSON implements custom JSON unmarshaling for SimCommand.
func (sc *SimCommand) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	switch s {
	case "run_scene":
		*sc = SimCommandRunScene
	case "inject_signal":
		*sc = SimCommandInjectSignal
	case "advance_clock":
		*sc = SimCommandAdvanceClock
	case "simulate_deploy":
		*sc = SimCommandSimulateDeploy
	case "force_offline_queue_test":
		*sc = SimCommandForceOfflineQueueTest
	case "reset":
		*sc = SimCommandReset
	default:
		return fmt.Errorf("unknown sim command: %s", s)
	}

	return nil
}

// MarshalJSON implements custom JSON marshaling for NmPayload.
func (np NmPayload) MarshalJSON() ([]byte, error) {
	switch np {
	case NmPayloadHeartbeat:
		return json.Marshal("heartbeat")
	case NmPayloadAppRead:
		return json.Marshal("app_read")
	case NmPayloadCaptureRot:
		return json.Marshal("capture_rot")
	case NmPayloadAuthWall:
		return json.Marshal("auth_wall")
	case NmPayloadTabOrphaned:
		return json.Marshal("tab_orphaned")
	case NmPayloadPortalStoreClosed:
		return json.Marshal("portal_store_closed")
	case NmPayloadCommandResult:
		return json.Marshal("command_result")
	case NmPayloadTakeCommands:
		return json.Marshal("take_commands")
	default:
		return nil, fmt.Errorf("unknown nm payload: %d", np)
	}
}

// UnmarshalJSON implements custom JSON unmarshaling for NmPayload.
func (np *NmPayload) UnmarshalJSON(data []byte) error {
	var s string
	if err := json.Unmarshal(data, &s); err != nil {
		return err
	}

	switch s {
	case "heartbeat":
		*np = NmPayloadHeartbeat
	case "app_read":
		*np = NmPayloadAppRead
	case "capture_rot":
		*np = NmPayloadCaptureRot
	case "auth_wall":
		*np = NmPayloadAuthWall
	case "tab_orphaned":
		*np = NmPayloadTabOrphaned
	case "portal_store_closed":
		*np = NmPayloadPortalStoreClosed
	case "command_result":
		*np = NmPayloadCommandResult
	case "take_commands":
		*np = NmPayloadTakeCommands
	default:
		return fmt.Errorf("unknown nm payload: %s", s)
	}

	return nil
}
