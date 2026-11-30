package proto

import (
	"encoding/json"
	"errors"
	"fmt"
)

// textEnum agrupa los enums de proto: enteros con nombre de cable vía String().
// String() devuelve "" para valores fuera de rango; los valores válidos son contiguos desde 0.
type textEnum interface {
	~int
	String() string
}

func enumText[T textEnum](v T) ([]byte, error) {
	s := v.String()
	if s == "" {
		return nil, fmt.Errorf("proto: valor de enum inválido %d", int(v))
	}
	return []byte(s), nil
}

func enumParse[T textEnum](dst *T, b []byte) error {
	s := string(b)
	for i := 0; i < 256; i++ {
		v := T(i)
		name := v.String()
		if name == "" {
			break
		}
		if name == s {
			*dst = v
			return nil
		}
	}
	return fmt.Errorf("proto: valor de enum desconocido %q", s)
}

// decodeAs decodifica el contenido de una variante etiquetada al tipo concreto T.
func decodeAs[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 || string(raw) == "null" {
		return v, errors.New("proto: falta payload")
	}
	err := json.Unmarshal(raw, &v)
	return v, err
}

// Serialización de enums como cadena (serde rename_all), igual que el oráculo Rust.

// MarshalText implementa encoding.TextMarshaler.
func (s AgentState) MarshalText() ([]byte, error) { return enumText(s) }

// UnmarshalText implementa encoding.TextUnmarshaler aceptando v2 y alias legados v1.
func (s *AgentState) UnmarshalText(b []byte) error {
	switch string(b) {
	case "HEALTHY":
		*s = AgentStateAllClear
		return nil
	case "RECOVERING":
		*s = AgentStateProwling
		return nil
	case "NEEDS_HUMAN":
		*s = AgentStateNeedsYou
		return nil
	}
	return enumParse(s, b)
}

// MarshalText implementa encoding.TextMarshaler.
func (s VisualState) MarshalText() ([]byte, error) { return enumText(s) }

// UnmarshalText implementa encoding.TextUnmarshaler aceptando v2 y alias legados v1.
func (s *VisualState) UnmarshalText(b []byte) error {
	switch string(b) {
	case "HEALTHY":
		*s = VisualStateAllClear
		return nil
	case "RECOVERING":
		*s = VisualStateProwling
		return nil
	case "NEEDS_HUMAN":
		*s = VisualStateNeedsYou
		return nil
	}
	return enumParse(s, b)
}

// MarshalText implementa encoding.TextMarshaler.
func (s CaptureStatus) MarshalText() ([]byte, error) { return enumText(s) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (s *CaptureStatus) UnmarshalText(b []byte) error { return enumParse(s, b) }

// MarshalText implementa encoding.TextMarshaler.
func (c IncidentCode) MarshalText() ([]byte, error) { return enumText(c) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (c *IncidentCode) UnmarshalText(b []byte) error { return enumParse(c, b) }

// MarshalText implementa encoding.TextMarshaler.
func (s EventSource) MarshalText() ([]byte, error) { return enumText(s) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (s *EventSource) UnmarshalText(b []byte) error { return enumParse(s, b) }

// MarshalText implementa encoding.TextMarshaler.
func (r NegativeControlReason) MarshalText() ([]byte, error) { return enumText(r) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (r *NegativeControlReason) UnmarshalText(b []byte) error { return enumParse(r, b) }

// MarshalText implementa encoding.TextMarshaler.
func (nk NoticeKind) MarshalText() ([]byte, error) { return enumText(nk) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (nk *NoticeKind) UnmarshalText(b []byte) error { return enumParse(nk, b) }

// MarshalText implementa encoding.TextMarshaler.
func (pm PresenceMode) MarshalText() ([]byte, error) { return enumText(pm) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (pm *PresenceMode) UnmarshalText(b []byte) error { return enumParse(pm, b) }

// MarshalText implementa encoding.TextMarshaler.
func (cp CoatPalette) MarshalText() ([]byte, error) { return enumText(cp) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (cp *CoatPalette) UnmarshalText(b []byte) error { return enumParse(cp, b) }

// MarshalText implementa encoding.TextMarshaler.
func (cc CollarColor) MarshalText() ([]byte, error) { return enumText(cc) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (cc *CollarColor) UnmarshalText(b []byte) error { return enumParse(cc, b) }

// MarshalText implementa encoding.TextMarshaler.
func (ut UITheme) MarshalText() ([]byte, error) { return enumText(ut) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (ut *UITheme) UnmarshalText(b []byte) error { return enumParse(ut, b) }

// MarshalText implementa encoding.TextMarshaler.
func (chs CatHouseShape) MarshalText() ([]byte, error) { return enumText(chs) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (chs *CatHouseShape) UnmarshalText(b []byte) error { return enumParse(chs, b) }

// MarshalText implementa encoding.TextMarshaler.
func (cs CatSize) MarshalText() ([]byte, error) { return enumText(cs) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (cs *CatSize) UnmarshalText(b []byte) error { return enumParse(cs, b) }

// MarshalText implementa encoding.TextMarshaler.
func (pm PanelMask) MarshalText() ([]byte, error) { return enumText(pm) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (pm *PanelMask) UnmarshalText(b []byte) error { return enumParse(pm, b) }

// MarshalText implementa encoding.TextMarshaler.
func (urc UserReportChip) MarshalText() ([]byte, error) { return enumText(urc) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (urc *UserReportChip) UnmarshalText(b []byte) error { return enumParse(urc, b) }

// MarshalText implementa encoding.TextMarshaler.
func (ds DemoScene) MarshalText() ([]byte, error) { return enumText(ds) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (ds *DemoScene) UnmarshalText(b []byte) error { return enumParse(ds, b) }

// MarshalText implementa encoding.TextMarshaler.
func (ir IpcRequest) MarshalText() ([]byte, error) { return enumText(ir) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (ir *IpcRequest) UnmarshalText(b []byte) error { return enumParse(ir, b) }

// MarshalText implementa encoding.TextMarshaler.
func (ir IpcResponse) MarshalText() ([]byte, error) { return enumText(ir) }

// UnmarshalText implementa encoding.TextUnmarshaler.
func (ir *IpcResponse) UnmarshalText(b []byte) error { return enumParse(ir, b) }
