// Package cara contiene la lógica desacoplada y verificable de gato-cara:
// modelos planos aptos para enlaces Wails v3 (#6587), eventos de pulso < 4 KB
// con destinatario explícito (#6608, #6619), renderizador PNG de bandeja 32x32,
// motor de sonido orgánico con cooldowns anti-fatiga y puente IPC / standalone.
package cara

import (
	"strings"

	"gato-cero-go/internal/proto"
)

// Dimensiones exactas y límites de eventos exigidos por WAILS_V3_RULES.md.
const (
	CornerWidth        = 112
	CornerHeight       = 108
	CardWidth          = 408
	CardHeight         = 644
	MaxPulseEventBytes = 3500
	TargetCorner       = "corner"
	TargetCard         = "card"
	EventNamePulse     = "gato:pulse"
)

// LocalConnectorIDs es el catálogo por defecto de conectores de estación (orden de UI) cuando el
// realm no manda su propio catálogo en la política.
var LocalConnectorIDs = []string{"pedidosya", "rappi", "indrive", "alexa"}

// CatSound identifica los tres sonidos orgánicos del compañero felino.
type CatSound int

// Variantes de sonido orgánico.
const (
	SoundPurr CatSound = iota
	SoundMeow
	SoundChatter
)

// String devuelve el identificador corto del sonido.
func (s CatSound) String() string {
	switch s {
	case SoundPurr:
		return "purr"
	case SoundMeow:
		return "meow"
	case SoundChatter:
		return "chatter"
	default:
		return ""
	}
}

// PulseEvent es el evento ligero (< 4 KB, #6619) emitido a las ventanas con filtro #6608.
type PulseEvent struct {
	Target       string `json:"target"`
	Seq          uint64 `json:"seq"`
	VisualState  string `json:"visual_state"`
	HeadlineEs   string `json:"headline_es"`
	BubbleText   string `json:"bubble_text"`
	Connected    bool   `json:"connected"`
	HasNotice    bool   `json:"has_notice"`
	NeedsHuman   bool   `json:"needs_human"`
	PresenceMode string `json:"presence_mode"`
	Toast        string `json:"toast"`
}

// SystemRow representa una fila de sistema en la pestaña Inicio (CRM del realm + conectores).
// La insignia viene de la política del realm; vacía = el frontend usa la insignia genérica del conector.
type SystemRow struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	StateCode          string `json:"state_code"`
	PillText           string `json:"pill_text"`
	DetailText         string `json:"detail_text"`
	DisabledToday      bool   `json:"disabled_today"`
	CanTogglePause     bool   `json:"can_toggle_pause"`
	NeedsHuman         bool   `json:"needs_human"`
	BadgeLabel         string `json:"badge_label,omitempty"`
	BadgeBg            string `json:"badge_bg,omitempty"`
	BadgeFg            string `json:"badge_fg,omitempty"`
	StoreControlReady  bool   `json:"store_control_ready,omitempty"`
	StoreActionStatus  string `json:"store_action_status,omitempty"`
	StoreActionDetail  string `json:"store_action_detail,omitempty"`
	StoreVerifiedState string `json:"store_verified_state,omitempty"`
	StoreReopensAt     string `json:"store_reopens_at,omitempty"`
	StoreStateStale    bool   `json:"store_state_stale,omitempty"`
}

// SentRow representa un evento sanitizado en la pestaña Enviado.
type SentRow struct {
	EventID     string `json:"event_id"`
	Timestamp   string `json:"timestamp"`
	Summary     string `json:"summary"`
	Delivered   bool   `json:"delivered"`
	JSONPreview string `json:"json_preview"`
}

// FishHistoryRow representa un pescado/solución entregado en los últimos 30 días.
type FishHistoryRow struct {
	NoticeID    string `json:"notice_id"`
	IssueID     uint64 `json:"issue_id"`
	Title       string `json:"title"`
	BodyEs      string `json:"body_es"`
	DeliveredAt string `json:"delivered_at"`
	Feedback    string `json:"feedback"` // "pending" | "helpful" | "still_broken"
	RatedAt     string `json:"rated_at"`
}

// SimTabRow representa una pestaña simulada en la pestaña Demo.
type SimTabRow struct {
	AppID    string `json:"app_id"`
	Title    string `json:"title"`
	Focused  bool   `json:"focused"`
	AuthWall bool   `json:"auth_wall"`
}

// ViewModel contiene el estado completo, plano y serializable (#6587) para la UI.
type ViewModel struct {
	NodeLabel     string `json:"node_label"`
	AgentVersion  string `json:"agent_version"`
	CatName       string `json:"cat_name"`
	GlobalState   string `json:"global_state"`
	VisualState   string `json:"visual_state"`
	HuntingOrigin string `json:"hunting_origin"`
	// HuntingReported: la central ya confirmó el reporte de la falla (issue asignado). HuntingSince: inicio (ISO 8601).
	// Con eso el globo «¡Veo algo!» dura solo mientras se recopilan y envían los datos.
	HuntingReported       bool             `json:"hunting_reported"`
	HuntingSince          string           `json:"hunting_since"`
	HeadlineEs            string           `json:"headline_es"`
	DetailEs              string           `json:"detail_es"`
	BubbleText            string           `json:"bubble_text"`
	FooterSummaryEs       string           `json:"footer_summary_es"`
	ToastText             string           `json:"toast_text"`
	ConnectedToCore       bool             `json:"connected_to_core"`
	CorePID               uint32           `json:"core_pid"`
	QueuedEvents          int              `json:"queued_events"`
	PortalNavigations     uint64           `json:"portal_navigations"`
	StoreClosedToday      bool             `json:"store_closed_today"`
	PausedConnectorsCount int              `json:"paused_connectors_count"`
	NeedsHuman            bool             `json:"needs_human"`
	FocusAppID            string           `json:"focus_app_id"`
	FocusAppName          string           `json:"focus_app_name"`
	HasActiveNotice       bool             `json:"has_active_notice"`
	NoticeID              string           `json:"notice_id"`
	NoticeIssueID         uint64           `json:"notice_issue_id"`
	NoticeTitle           string           `json:"notice_title"`
	NoticeBody            string           `json:"notice_body"`
	NoticeGuideSteps      []string         `json:"notice_guide_steps"`
	NoticeLinkURL         string           `json:"notice_link_url"`
	PendingUpdateVersion  string           `json:"pending_update_version"`
	PendingReminderID     string           `json:"pending_reminder_id"`
	PendingReminderTitle  string           `json:"pending_reminder_title"`
	PendingReminderBody   string           `json:"pending_reminder_body"`
	PresenceMode          string           `json:"presence_mode"`
	Coat                  string           `json:"coat"`
	Collar                string           `json:"collar"`
	HouseShape            string           `json:"house_shape"`
	CatSize               string           `json:"cat_size"`
	PanelMask             string           `json:"panel_mask"`
	Theme                 string           `json:"theme"`
	SoundEnabled          bool             `json:"sound_enabled"`
	WizardCompleted       bool             `json:"wizard_completed"`
	PeakHoursActive       bool             `json:"peak_hours_active"`
	QuietHoursActive      bool             `json:"quiet_hours_active"`
	DeferredNoticesCount  int              `json:"deferred_notices_count"`
	PeakHoursRespect      bool             `json:"peak_hours_respect"`
	HasCustomCorner       bool             `json:"has_custom_corner"`
	CornerX               int              `json:"corner_x"`
	CornerY               int              `json:"corner_y"`
	DemoMode              bool             `json:"demo_mode"`
	AllowStoreControl     bool             `json:"allow_store_control,omitempty"`
	ClockWarning          string           `json:"clock_warning,omitempty"`
	Systems               []SystemRow      `json:"systems"`
	RecentEvents          []SentRow        `json:"recent_events"`
	FishHistory           []FishHistoryRow `json:"fish_history"`
	SimTabs               []SimTabRow      `json:"sim_tabs"`
}

// ReportInput agrupa los datos del formulario de reporte manual (1-2 toques).
type ReportInput struct {
	AppID           string `json:"app_id"`
	Chip            string `json:"chip"`
	Note            string `json:"note"`
	SimulateOffline bool   `json:"simulate_offline"`
}

// StyleInput agrupa las preferencias visuales editables desde Ajustes.
type StyleInput struct {
	CatName          string `json:"cat_name"`
	PresenceMode     string `json:"presence_mode"`
	Coat             string `json:"coat"`
	Collar           string `json:"collar"`
	HouseShape       string `json:"house_shape"`
	CatSize          string `json:"cat_size"`
	PanelMask        string `json:"panel_mask"`
	Theme            string `json:"theme"`
	SoundEnabled     bool   `json:"sound_enabled"`
	PeakHoursRespect bool   `json:"peak_hours_respect"`
	CornerX          *int   `json:"corner_x,omitempty"`
	CornerY          *int   `json:"corner_y,omitempty"`
}

// WizardInput agrupa las elecciones del asistente inicial Opt-in.
type WizardInput struct {
	CatName      string `json:"cat_name"`
	Coat         string `json:"coat"`
	Collar       string `json:"collar"`
	HouseShape   string `json:"house_shape"`
	CatSize      string `json:"cat_size"`
	MascotActive bool   `json:"mascot_active"`
}

// ActionAck es la respuesta uniforme y simple (#6587) de los métodos mutadores de CaraService.
type ActionAck struct {
	Ok      bool      `json:"ok"`
	Message string    `json:"message"`
	View    ViewModel `json:"view"`
}

// CoatFromSlug convierte un slug de pelaje a proto.CoatPalette.
func CoatFromSlug(slug string) proto.CoatPalette {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "tuxedo", "negro":
		return proto.CoatPaletteTuxedo
	case "siames":
		return proto.CoatPaletteSiames
	case "gris":
		return proto.CoatPaletteGris
	case "calico", "vaquita":
		return proto.CoatPaletteCalico
	default:
		return proto.CoatPaletteNaranja
	}
}

// CollarFromSlug convierte un slug de collar a proto.CollarColor.
func CollarFromSlug(slug string) proto.CollarColor {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "azul":
		return proto.CollarColorAzul
	case "verde":
		return proto.CollarColorVerde
	case "dorado":
		return proto.CollarColorDorado
	case "morado":
		return proto.CollarColorMorado
	default:
		return proto.CollarColorRojo
	}
}

// HouseShapeFromSlug convierte un slug de casita a proto.CatHouseShape.
func HouseShapeFromSlug(slug string) proto.CatHouseShape {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "circle":
		return proto.CatHouseShapeCircle
	case "invisible":
		return proto.CatHouseShapeInvisible
	default:
		return proto.CatHouseShapeRoundedSquare
	}
}

// CatSizeFromSlug convierte un slug de tamaño a proto.CatSize.
func CatSizeFromSlug(slug string) proto.CatSize {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "small":
		return proto.CatSizeSmall
	case "large":
		return proto.CatSizeLarge
	default:
		return proto.CatSizeMedium
	}
}

// PanelMaskFromSlug convierte un slug de máscara a proto.PanelMask.
func PanelMaskFromSlug(slug string) proto.PanelMask {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "vanilla":
		return proto.PanelMaskVanilla
	case "crystal":
		return proto.PanelMaskCrystal
	default:
		return proto.PanelMaskCatEars
	}
}

// ThemeFromSlug convierte un slug de tema a proto.UITheme.
func ThemeFromSlug(slug string) proto.UITheme {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "light":
		return proto.UIThemeLight
	case "dark":
		return proto.UIThemeDark
	default:
		return proto.UIThemeSystem
	}
}

// ChipFromSlug convierte un slug de chip rápido a proto.UserReportChip.
func ChipFromSlug(slug string) proto.UserReportChip {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "slow":
		return proto.UserReportChipSlow
	case "screen_changed":
		return proto.UserReportChipScreenChanged
	case "other":
		return proto.UserReportChipOther
	default:
		return proto.UserReportChipNoOrders
	}
}

// DemoSceneFromSlug convierte un slug de escena a proto.DemoScene.
func DemoSceneFromSlug(slug string) (proto.DemoScene, bool) {
	switch strings.ToLower(strings.TrimSpace(slug)) {
	case "healthy_reset":
		return proto.DemoSceneHealthyReset, true
	case "recovering":
		return proto.DemoSceneRecovering, true
	case "worker_stall":
		return proto.DemoSceneWorkerStall, true
	case "worker_asleep":
		return proto.DemoSceneWorkerAsleep, true
	case "capture_rot":
		return proto.DemoSceneCaptureRot, true
	case "network_flap_short_15s":
		return proto.DemoSceneNetworkFlapShort15s, true
	case "network_flap_long_5m":
		return proto.DemoSceneNetworkFlapLong5m, true
	case "auth_wall":
		return proto.DemoSceneAuthWall, true
	case "tab_orphaned":
		return proto.DemoSceneTabOrphaned, true
	case "store_closed":
		return proto.DemoSceneStoreClosed, true
	case "user_report":
		return proto.DemoSceneUserReport, true
	case "deploy_verified_fish":
		return proto.DemoSceneDeployVerifiedFish, true
	default:
		return proto.DemoSceneHealthyReset, false
	}
}
