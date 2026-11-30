package proto

import (
	"encoding/json"
	"testing"
)

func TestRealmPolicyGenericWithoutRealm(t *testing.T) {
	t.Parallel()
	p := DefaultRemotePolicy()
	if got := p.CRMName(); got != GenericCRMName {
		t.Fatalf("CRMName = %q, want %q", got, GenericCRMName)
	}
	if b := p.CRMBadge(); b.Label != GenericCRMName || b.Bg != GenericBadgeBg {
		t.Fatalf("CRMBadge = %+v", b)
	}
	ids := p.ConnectorIDs([]string{"pedidosya", "rappi"})
	if len(ids) != 2 || ids[0] != "pedidosya" {
		t.Fatalf("ConnectorIDs fallback = %v", ids)
	}
}

func TestRealmPolicyRoundTripAndNormalize(t *testing.T) {
	t.Parallel()
	// Lo que manda la central: solo versión, realm y catálogo (sin umbrales).
	raw := `{"version":2,"realm":{"id":"ejemplo","name":"Restaurante Ejemplo","badge":{"label":"RE","bg":"#0f766e"}},` +
		`"connectors":[{"id":"Rappi","display_name":"Rappi Aliados"},{"id":"pedidosya"},{"id":"rappi"}]}`
	var p RemotePolicy
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if p.Realm == nil || p.Realm.Name != "Restaurante Ejemplo" || len(p.Connectors) != 3 {
		t.Fatalf("realm/connectors perdidos: %+v", p)
	}
	n := p.Normalized()
	d := DefaultRemotePolicy()
	if n.OfflineThresholdSec != d.OfflineThresholdSec || len(n.AppThresholds) != len(d.AppThresholds) || len(n.PeakHours) != len(d.PeakHours) {
		t.Fatalf("Normalized no rellenó valores por defecto: %+v", n)
	}
	if n.Version != 2 || n.CRMName() != "Restaurante Ejemplo" {
		t.Fatalf("Normalized cambió datos del realm: %+v", n)
	}
	if b := n.CRMBadge(); b.Label != "RE" || b.Bg != "#0f766e" || b.Fg != "#ffffff" {
		t.Fatalf("CRMBadge = %+v", b)
	}
	if ids := n.ConnectorIDs(nil); len(ids) != 2 || ids[0] != "rappi" || ids[1] != "pedidosya" {
		t.Fatalf("ConnectorIDs = %v", ids)
	}
	if c, ok := n.Connector("RAPPI"); !ok || c.DisplayName != "Rappi Aliados" {
		t.Fatalf("Connector = %+v %v", c, ok)
	}
	// Una lista vacía explícita se respeta (no se rellena).
	var q RemotePolicy
	_ = json.Unmarshal([]byte(`{"peak_hours":[]}`), &q)
	if got := q.Normalized().PeakHours; got == nil || len(got) != 0 {
		t.Fatalf("peak_hours vacío explícito debe quedar vacío, got %v", got)
	}
	out, _ := json.Marshal(n)
	var back RemotePolicy
	if err := json.Unmarshal(out, &back); err != nil || back.Realm == nil || back.Realm.Badge == nil || back.Realm.Badge.Label != "RE" {
		t.Fatalf("ida y vuelta JSON: %v %+v", err, back)
	}
}

func TestBadgeInitials(t *testing.T) {
	t.Parallel()
	cases := map[string]string{"Restaurante Ejemplo": "RE", "Pizzería": "PI", "": "?", "a": "A", "Mi Gran Local": "MG"}
	for in, want := range cases {
		if got := BadgeInitials(in); got != want {
			t.Errorf("BadgeInitials(%q) = %q, want %q", in, got, want)
		}
	}
}
