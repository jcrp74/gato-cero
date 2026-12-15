package proto

import (
	"encoding/json"
	"strings"
	"unicode"
)

// TimeWindow represents a half-open daily time window [start, end).
// Supports both daytime windows (e.g. 12:00..16:00) and overnight windows (e.g. 22:00..08:00).
type TimeWindow struct {
	StartHour   uint8 `json:"start_hour"`
	StartMinute uint8 `json:"start_minute"`
	EndHour     uint8 `json:"end_hour"`
	EndMinute   uint8 `json:"end_minute"`
}

// NewTimeWindow crea una ventana horaria [inicio, fin) en hora local.
func NewTimeWindow(startHour, startMinute, endHour, endMinute uint8) TimeWindow {
	return TimeWindow{
		StartHour:   startHour,
		StartMinute: startMinute,
		EndHour:     endHour,
		EndMinute:   endMinute,
	}
}

// Contains returns true if (hour, minute) falls within this window.
func (tw TimeWindow) Contains(hour, minute uint8) bool {
	if hour > 23 || minute > 59 {
		return false
	}
	now := uint16(hour)*60 + uint16(minute)
	start := uint16(tw.StartHour)*60 + uint16(tw.StartMinute)
	end := uint16(tw.EndHour)*60 + uint16(tw.EndMinute)

	if start == end {
		return false
	}
	if start < end {
		return now >= start && now < end
	}
	// Cruce de medianoche (p. ej. 22:00 -> 08:00)
	return now >= start || now < end
}

// DefaultPeakWindows returns the default peak hours (12:00-16:00 and 19:00-20:00).
// Cada realm puede reemplazarlas por política (SyncPolicy).
func DefaultPeakWindows() []TimeWindow {
	return []TimeWindow{
		NewTimeWindow(12, 0, 16, 0),
		NewTimeWindow(19, 0, 20, 0),
	}
}

// IsPeakHour returns true when (hour, minute) falls inside any configured peak window.
func IsPeakHour(hour, minute uint8, windows []TimeWindow) bool {
	for _, w := range windows {
		if w.Contains(hour, minute) {
			return true
		}
	}
	return false
}

// IsQuietHour returns true when (hour, minute) falls inside any configured quiet window.
func IsQuietHour(hour, minute uint8, windows []TimeWindow) bool {
	for _, w := range windows {
		if w.Contains(hour, minute) {
			return true
		}
	}
	return false
}

// AppThreshold represents configurable per-app cadence and hunting thresholds.
type AppThreshold struct {
	AppID               string `json:"app_id"`
	ExpectedCadenceSec  uint64 `json:"expected_cadence_sec"`
	HuntingThresholdSec uint64 `json:"hunting_threshold_sec"`
}

// NewAppThreshold crea los umbrales de cadencia y caza de una app.
func NewAppThreshold(appID string, expectedCadenceSec, huntingThresholdSec uint64) AppThreshold {
	return AppThreshold{
		AppID:               appID,
		ExpectedCadenceSec:  expectedCadenceSec,
		HuntingThresholdSec: huntingThresholdSec,
	}
}

// RecoveringThresholdMs returns expected_cadence * 1.5 in exact milliseconds.
func (at AppThreshold) RecoveringThresholdMs() uint64 {
	return at.ExpectedCadenceSec * 1500
}

// HuntingThresholdMs returns hunting_threshold_sec in milliseconds.
func (at AppThreshold) HuntingThresholdMs() uint64 {
	return at.HuntingThresholdSec * 1000
}

// DefaultAppThresholds returns the default per-app thresholds from "03-diseno-ajustado.md".
func DefaultAppThresholds() []AppThreshold {
	return []AppThreshold{
		NewAppThreshold("pedidosya", 75, 180), // 75s cadence, 3 min hunting
		NewAppThreshold("rappi", 200, 900),    // 200s cadence, 15 min hunting
		NewAppThreshold("indrive", 120, 600),  // 120s cadence, 10 min hunting
		NewAppThreshold("alexa", 30, 180),     // 30s cadence, 3 min hunting
	}
}

// RemotePolicy represents the remote policy synced via Control Plane (ControlCommand::SyncPolicy).
// Technical thresholds are centrally governed (zero opt-out by end user).
type RemotePolicy struct {
	Version                 uint64         `json:"version"`
	AppThresholds           []AppThreshold `json:"app_thresholds"`
	PeakHours               []TimeWindow   `json:"peak_hours"`
	OfflineThresholdSec     uint64         `json:"offline_threshold_sec"`
	WorkerStallMs           uint64         `json:"worker_stall_ms"`
	WorkerStallPings        uint32         `json:"worker_stall_pings"`
	CaptureRotConfirmations uint32         `json:"capture_rot_confirmations"`
	HealthyConfirmations    uint32         `json:"healthy_confirmations"`
	TelemetryWindowSec      uint64         `json:"telemetry_window_sec"`
	AllowedExtensionIDs     []string       `json:"allowed_extension_ids"`
	AllowedChromeProfiles   []string       `json:"allowed_chrome_profiles"`
	// Realm describe al CRM del cliente (nombre e insignia). Viene de la configuración del realm en la
	// central; si falta, la PC muestra un nombre genérico. Nunca se escribe un cliente en el código.
	Realm *RealmProfile `json:"realm,omitempty"`
	// Connectors es el catálogo de conectores del realm (orden de UI, nombre e insignia). Vacío = catálogo
	// por defecto de la estación.
	Connectors []ConnectorSpec `json:"connectors,omitempty"`
	// AllowStoreControl habilita en la UI local preguntar por cerrar/reabrir la tienda real.
	// Siempre false por defecto; las mutaciones siguen requiriendo confirmación humana local.
	AllowStoreControl bool `json:"allow_store_control,omitempty"`
}

// Badge es la insignia de color de un CRM o conector (etiqueta de 1 a 3 caracteres).
type Badge struct {
	Label string `json:"label"`
	Bg    string `json:"bg,omitempty"`
	Fg    string `json:"fg,omitempty"`
}

// RealmProfile es la parte visible del realm en la estación: nombre del CRM e insignia.
type RealmProfile struct {
	ID    string `json:"id,omitempty"`
	Name  string `json:"name,omitempty"`
	Badge *Badge `json:"badge,omitempty"`
}

// ConnectorSpec describe un conector del catálogo del realm (paquete 1 de ARQUITECTURA_V2_REALMS).
type ConnectorSpec struct {
	ID          string `json:"id"`
	DisplayName string `json:"display_name,omitempty"`
	Badge       *Badge `json:"badge,omitempty"`
}

// GenericCRMName es el nombre neutro del CRM cuando el realm no trae uno.
const GenericCRMName = "CRM"

// GenericBadgeBg es el color neutro de insignia cuando el realm no trae uno.
const GenericBadgeBg = "#64748b"

// CRMName devuelve el nombre del CRM del realm o el genérico.
func (rp RemotePolicy) CRMName() string {
	if rp.Realm != nil {
		if n := strings.TrimSpace(rp.Realm.Name); n != "" {
			return n
		}
	}
	return GenericCRMName
}

// CRMBadge devuelve la insignia del CRM: la del realm, o iniciales del nombre en color neutro.
func (rp RemotePolicy) CRMBadge() Badge {
	if rp.Realm != nil && rp.Realm.Badge != nil && strings.TrimSpace(rp.Realm.Badge.Label) != "" {
		return completeBadge(*rp.Realm.Badge)
	}
	if rp.CRMName() == GenericCRMName {
		return Badge{Label: GenericCRMName, Bg: GenericBadgeBg, Fg: "#ffffff"}
	}
	return Badge{Label: BadgeInitials(rp.CRMName()), Bg: GenericBadgeBg, Fg: "#ffffff"}
}

// Connector busca un conector del catálogo del realm por id (sin distinguir mayúsculas).
func (rp RemotePolicy) Connector(appID string) (ConnectorSpec, bool) {
	id := strings.ToLower(strings.TrimSpace(appID))
	for _, c := range rp.Connectors {
		if strings.ToLower(strings.TrimSpace(c.ID)) == id && id != "" {
			return c, true
		}
	}
	return ConnectorSpec{}, false
}

// ConnectorIDs devuelve los ids del catálogo del realm en orden, o fallback si el realm no trae catálogo.
func (rp RemotePolicy) ConnectorIDs(fallback []string) []string {
	if len(rp.Connectors) == 0 {
		return append([]string(nil), fallback...)
	}
	out := make([]string, 0, len(rp.Connectors))
	seen := map[string]bool{}
	for _, c := range rp.Connectors {
		id := strings.ToLower(strings.TrimSpace(c.ID))
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// BadgeInitials arma una etiqueta de insignia de hasta 2 letras a partir de un nombre.
// Toma la primera letra de las dos primeras palabras ("Restaurante Ejemplo" -> "RE"); con una sola palabra, sus dos primeras letras.
func BadgeInitials(name string) string {
	words := strings.Fields(name)
	var picked []rune
	for _, w := range words {
		r := []rune(w)
		if len(r) == 0 {
			continue
		}
		picked = append(picked, unicode.ToUpper(r[0]))
	}
	if len(picked) == 0 {
		return "?"
	}
	if len(picked) == 1 {
		r := []rune(strings.TrimSpace(name))
		if len(r) >= 2 {
			return strings.ToUpper(string(r[:2]))
		}
		return string(picked)
	}
	return string(picked[:2])
}

func completeBadge(b Badge) Badge {
	b.Label = strings.TrimSpace(b.Label)
	if r := []rune(b.Label); len(r) > 3 {
		b.Label = string(r[:3])
	}
	if strings.TrimSpace(b.Bg) == "" {
		b.Bg = GenericBadgeBg
	}
	if strings.TrimSpace(b.Fg) == "" {
		b.Fg = "#ffffff"
	}
	return b
}

// Normalized rellena con los valores por defecto los campos que la política recibida no trae
// (p. ej. una central que solo manda realm y conectores). Listas nil = ausentes; listas vacías se respetan.
func (rp RemotePolicy) Normalized() RemotePolicy {
	d := DefaultRemotePolicy()
	if rp.AppThresholds == nil {
		rp.AppThresholds = d.AppThresholds
	}
	if rp.PeakHours == nil {
		rp.PeakHours = d.PeakHours
	}
	if rp.OfflineThresholdSec == 0 {
		rp.OfflineThresholdSec = d.OfflineThresholdSec
	}
	if rp.WorkerStallMs == 0 {
		rp.WorkerStallMs = d.WorkerStallMs
	}
	if rp.WorkerStallPings == 0 {
		rp.WorkerStallPings = d.WorkerStallPings
	}
	if rp.CaptureRotConfirmations == 0 {
		rp.CaptureRotConfirmations = d.CaptureRotConfirmations
	}
	if rp.HealthyConfirmations == 0 {
		rp.HealthyConfirmations = d.HealthyConfirmations
	}
	if rp.TelemetryWindowSec == 0 {
		rp.TelemetryWindowSec = d.TelemetryWindowSec
	}
	if rp.AllowedExtensionIDs == nil {
		rp.AllowedExtensionIDs = d.AllowedExtensionIDs
	}
	if rp.AllowedChromeProfiles == nil {
		rp.AllowedChromeProfiles = d.AllowedChromeProfiles
	}
	return rp
}

// DefaultRemotePolicy devuelve la política remota por defecto.
func DefaultRemotePolicy() RemotePolicy {
	return RemotePolicy{
		Version:                 1,
		AppThresholds:           DefaultAppThresholds(),
		PeakHours:               DefaultPeakWindows(),
		OfflineThresholdSec:     20,
		WorkerStallMs:           10000,
		WorkerStallPings:        3,
		CaptureRotConfirmations: 2,
		HealthyConfirmations:    2,
		TelemetryWindowSec:      60,
		AllowedExtensionIDs:     []string{},
		AllowedChromeProfiles:   []string{},
	}
}

// ThresholdFor looks up configured thresholds for app_id, falling back to a conservative default.
func (rp RemotePolicy) ThresholdFor(appID string) AppThreshold {
	for _, t := range rp.AppThresholds {
		if t.AppID == appID {
			return t
		}
	}
	return NewAppThreshold(appID, 120, 300)
}

// OfflineThresholdMs returns offline_threshold_sec in milliseconds.
func (rp RemotePolicy) OfflineThresholdMs() uint64 {
	return rp.OfflineThresholdSec * 1000
}

// MarshalJSON implements custom JSON marshaling for TimeWindow.
func (tw TimeWindow) MarshalJSON() ([]byte, error) {
	type Alias TimeWindow
	alias := Alias(tw)
	return json.Marshal(alias)
}

// UnmarshalJSON implements custom JSON unmarshaling for TimeWindow.
func (tw *TimeWindow) UnmarshalJSON(data []byte) error {
	type Alias TimeWindow
	var alias Alias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	tw.StartHour = alias.StartHour
	tw.StartMinute = alias.StartMinute
	tw.EndHour = alias.EndHour
	tw.EndMinute = alias.EndMinute
	return nil
}

// MarshalJSON implements custom JSON marshaling for AppThreshold.
func (at AppThreshold) MarshalJSON() ([]byte, error) {
	type Alias AppThreshold
	alias := Alias(at)
	return json.Marshal(alias)
}

// UnmarshalJSON implements custom JSON unmarshaling for AppThreshold.
func (at *AppThreshold) UnmarshalJSON(data []byte) error {
	type Alias AppThreshold
	var alias Alias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	at.AppID = alias.AppID
	at.ExpectedCadenceSec = alias.ExpectedCadenceSec
	at.HuntingThresholdSec = alias.HuntingThresholdSec
	return nil
}

// MarshalJSON implements custom JSON marshaling for RemotePolicy.
func (rp RemotePolicy) MarshalJSON() ([]byte, error) {
	type Alias RemotePolicy
	alias := Alias(rp)
	return json.Marshal(alias)
}

// UnmarshalJSON implements custom JSON unmarshaling for RemotePolicy.
func (rp *RemotePolicy) UnmarshalJSON(data []byte) error {
	type Alias RemotePolicy
	var alias Alias
	if err := json.Unmarshal(data, &alias); err != nil {
		return err
	}
	rp.Version = alias.Version
	rp.AppThresholds = alias.AppThresholds
	rp.PeakHours = alias.PeakHours
	rp.OfflineThresholdSec = alias.OfflineThresholdSec
	rp.WorkerStallMs = alias.WorkerStallMs
	rp.WorkerStallPings = alias.WorkerStallPings
	rp.CaptureRotConfirmations = alias.CaptureRotConfirmations
	rp.HealthyConfirmations = alias.HealthyConfirmations
	rp.TelemetryWindowSec = alias.TelemetryWindowSec
	rp.AllowedExtensionIDs = alias.AllowedExtensionIDs
	rp.AllowedChromeProfiles = alias.AllowedChromeProfiles
	rp.Realm = alias.Realm
	rp.Connectors = alias.Connectors
	rp.AllowStoreControl = alias.AllowStoreControl
	return nil
}
