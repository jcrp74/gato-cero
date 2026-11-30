package proto

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestSanitizeURLPathStripsHostQueryFragmentAndMasksIDs(t *testing.T) {
	t.Parallel()

	got1 := SanitizeURLPath("https://partner.pedidosya.com/v2/orders/987654321?store_id=12345&token=secret#top")
	if got1 != "/v2/orders/:id" {
		t.Errorf("got %q, want %q", got1, "/v2/orders/:id")
	}

	got2 := SanitizeURLPath("/api/v1/store/550e8400-e29b-41d4-a716-446655440000/menu?email=ana@ejemplo.pe")
	if got2 != "/api/v1/store/:id/menu" {
		t.Errorf("got %q, want %q", got2, "/api/v1/store/:id/menu")
	}

	longPath := "/api/v1/very/deep/nested/route/with/many/segments/orders/active"
	sanitized := SanitizeURLPath(longPath)
	if utf8.RuneCountInString(sanitized) > 40 {
		t.Errorf("expected <= 40 runes, got %d (%q)", utf8.RuneCountInString(sanitized), sanitized)
	}
	if strings.Contains(sanitized, "?") || strings.Contains(sanitized, "#") {
		t.Errorf("unexpected query or fragment in %q", sanitized)
	}
}

func TestSanitizeJSONSkeletonRemovesValuesAndCollapsesArrays(t *testing.T) {
	t.Parallel()

	raw := json.RawMessage(`{
		"orders": [
			{
				"id": "ORD-99887766",
				"customer_name": "María",
				"phone": "+51 987 654 321",
				"dni": "45678901",
				"total": 49.50,
				"paid": true,
				"notes": null
			},
			{
				"id": "ORD-11223344",
				"customer_name": "Renato",
				"total": 120.00
			}
		]
	}`)

	skel := SanitizeJSONSkeleton(raw)
	serialized := string(skel)
	want := `{"orders":[{"customer_name":"string","dni":"string","id":"string","notes":"null","paid":"boolean","phone":"string","total":"number"}]}`
	if serialized != want {
		t.Errorf("skeleton mismatch:\ngot:  %s\nwant: %s", serialized, want)
	}

	for _, forbidden := range []string{"María", "987", "45678901", "49.5", "Renato"} {
		if strings.Contains(serialized, forbidden) {
			t.Errorf("skeleton leaked %q in %s", forbidden, serialized)
		}
	}
}

func TestSanitizeTextRedactsPIIAndTruncates(t *testing.T) {
	t.Parallel()

	raw := "Cliente maria@ejemplo.pe cel +51 987-654-321 DNI 45678901 RUC 20512345678 ver https://rappi.com/order?store_id=999 token: secret123 eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9 texto extra muy largo para verificar truncado limpio a ciento sesenta caracteres exactos"
	clean := SanitizeText(raw)
	if utf8.RuneCountInString(clean) > 160 {
		t.Errorf("expected <= 160 chars, got %d", utf8.RuneCountInString(clean))
	}
	for _, leaked := range []string{"maria@ejemplo.pe", "987", "45678901", "20512345678", "rappi.com", "secret123", "eyJhbGci"} {
		if strings.Contains(clean, leaked) {
			t.Errorf("SanitizeText leaked %q in %q", leaked, clean)
		}
	}
	if !strings.Contains(clean, "[REDACTED]") {
		t.Errorf("expected [REDACTED] in %q", clean)
	}
}

func TestSanitizeTextPreservesNormalSpanishNotes(t *testing.T) {
	t.Parallel()

	raw := "No entran pedidos desde las 2pm en PedidosYa, el botón sale gris."
	clean := SanitizeText(raw)
	if clean != raw {
		t.Errorf("got %q, want %q", clean, raw)
	}
}

func TestFuzzStylePIILeakCheck(t *testing.T) {
	t.Parallel()

	emails := []string{"a@b.pe", "maria.ejemplo+1@empresa.com", "test_user@sub.domain.org"}
	phones := []string{"987654321", "+51 987 654 321", "(01) 445-6789", "01-4456789"}
	docs := []string{"45678901", "20512345678", "10456789012"}
	urls := []string{
		"https://partner.pedidosya.com/orders/12345678?store_id=55555",
		"http://localhost:8080/api?token=abc123456789",
		"www.rappi.com/store/999999",
	}
	secrets := []string{
		"ghp_1234567890abcdef1234567890abcdef",
		"eyJhbGciOiJIUzI1NiJ9.payload.sig",
		"store_id=88776655",
	}

	for _, e := range emails {
		res := SanitizeText("escribir a " + e + " urgente")
		if strings.Contains(res, e) {
			t.Errorf("leaked email %q: %s", e, res)
		}
	}
	for _, p := range phones {
		res := SanitizeText("llamar al " + p + " por favor")
		if strings.Contains(res, "987") || strings.Contains(res, "445") {
			t.Errorf("leaked phone %q: %s", p, res)
		}
	}
	for _, d := range docs {
		res := SanitizeText("factura " + d + " cliente")
		if strings.Contains(res, d) {
			t.Errorf("leaked doc %q: %s", d, res)
		}
	}
	for _, u := range urls {
		res := SanitizeText("abierto en " + u + " hoy")
		if strings.Contains(res, "store_id") || strings.Contains(res, "rappi.com") || strings.Contains(res, "pedidosya.com") {
			t.Errorf("leaked url %q: %s", u, res)
		}
		path := SanitizeURLPath(u)
		if strings.Contains(path, "store_id") || strings.Contains(path, "token") || strings.Contains(path, "12345678") || strings.Contains(path, "999999") {
			t.Errorf("leaked url path %q: %s", u, path)
		}
	}
	for _, s := range secrets {
		res := SanitizeText("falló con " + s)
		if strings.Contains(res, s) {
			t.Errorf("leaked secret %q: %s", s, res)
		}
	}
}

func TestSanitizeEventAppliesWhitelistAcrossAllFields(t *testing.T) {
	t.Parallel()

	extVer := "1.4.5!bad/chars"
	note := "Llamar a +51 987 654 321 o escribir a maria@ejemplo.pe"
	rawURL := "https://partner.pedidosya.com/v2/orders/987654321?token=secreto"
	rawShape := json.RawMessage(`{"customer":"María","total":42.5}`)

	ev := TelemetryEvent{
		SchemaVersion: "0.0-dirty",
		EventID:       "01JDX000000000000000000001",
		Seq:           7,
		NodeID:        "estacion ejemplo #1 / caja!",
		AgentVersion:  "0.1.0+dirty$token",
		Timestamp:     "2026-11-27T12:00:00Z",
		State:         AgentStateHunting,
		Source:        EventSourceUserReport,
		Layers:        DefaultTelemetryLayers(),
		Apps:          map[string]AppTelemetry{},
		Incident: &IncidentPayload{
			Code:             IncidentCodeUserReport,
			App:              "PedidosYa!@#",
			ExtensionVersion: &extVer,
			UserNote:         &note,
			URLPath:          &rawURL,
			CaptureShape:     &rawShape,
		},
		TelemetryWindowSec: 60,
	}

	clean := SanitizeEvent(ev)
	if clean.SchemaVersion != TelemetrySchemaVersion {
		t.Errorf("SchemaVersion = %q, want %q", clean.SchemaVersion, TelemetrySchemaVersion)
	}
	if clean.NodeID != "estacionejemplo1caja" {
		t.Errorf("NodeID = %q, want %q", clean.NodeID, "estacionejemplo1caja")
	}
	if clean.AgentVersion != "0.1.0dirtytoken" {
		t.Errorf("AgentVersion = %q, want %q", clean.AgentVersion, "0.1.0dirtytoken")
	}
	if clean.Incident == nil {
		t.Fatal("expected Incident != nil")
	}
	if clean.Incident.App != "pedidosya" {
		t.Errorf("Incident.App = %q, want %q", clean.Incident.App, "pedidosya")
	}
	if clean.Incident.ExtensionVersion == nil || *clean.Incident.ExtensionVersion != "1.4.5badchars" {
		t.Errorf("Incident.ExtensionVersion = %v, want %q", clean.Incident.ExtensionVersion, "1.4.5badchars")
	}
	if clean.Incident.UserNote == nil || strings.Contains(*clean.Incident.UserNote, "987") || strings.Contains(*clean.Incident.UserNote, "maria@ejemplo.pe") {
		t.Errorf("Incident.UserNote leaked PII: %v", clean.Incident.UserNote)
	}
	if clean.Incident.URLPath == nil || *clean.Incident.URLPath != "/v2/orders/:id" {
		t.Errorf("Incident.URLPath = %v, want /v2/orders/:id", clean.Incident.URLPath)
	}
	if clean.Incident.CaptureShape == nil || string(*clean.Incident.CaptureShape) != `{"customer":"string","total":"number"}` {
		t.Errorf("Incident.CaptureShape = %s", string(*clean.Incident.CaptureShape))
	}

	emptyID := SanitizeEvent(TelemetryEvent{NodeID: "///", AgentVersion: "   "})
	if emptyID.NodeID != "unknown" || emptyID.AgentVersion != "unknown" {
		t.Errorf("expected unknown fallback, got NodeID=%q AgentVersion=%q", emptyID.NodeID, emptyID.AgentVersion)
	}
}
