package proto

import (
	"encoding/json"
	"reflect"
	"testing"
)

const heartbeatSeed = `{
	"schema": "gato-heartbeat-v1",
	"ts": 1795361400000,
	"extension_id": "test-extension-id",
	"extension_version": "1.0.0",
	"profile_hint": "default-profile",
	"apps": [{
		"app_id": "pedidosya", "enabled": true, "status": "ok", "last_ok_ts": 1795361400000,
		"tab_open": true, "needs_login": false, "error_code": "", "selector_version": "v1", "detail": ""
	}]
}`

func TestParseHeartbeatAndCommand(t *testing.T) {
	t.Parallel()
	hb, err := ParseHeartbeat([]byte(heartbeatSeed))
	if err != nil {
		t.Fatalf("latido válido rechazado: %v", err)
	}
	if len(hb.Apps) != 1 || hb.Apps[0].AppID != "pedidosya" || hb.Ts != 1795361400000 {
		t.Errorf("latido mal decodificado: %+v", hb)
	}

	// Validar también el formato real ISO-8601 + conectores stub (indriver, alexa) de la extensión MV3.
	dossierSample := `{
		"schema": "gato-heartbeat-v1",
		"ts": "2026-11-26T23:30:00Z",
		"extension_id": "abcdefghijklmnopabcdefghijklmnop",
		"extension_version": "0.1.0",
		"profile_hint": "tienda-principal",
		"apps": [
			{"app_id": "pedidosya", "enabled": true, "status": "ok", "last_ok_ts": "2026-11-26T23:29:52Z", "tab_open": true, "needs_login": false, "error_code": "", "selector_version": "2026.11.26.1", "detail": ""},
			{"app_id": "rappi", "enabled": true, "status": "auth_wall", "last_ok_ts": "2026-11-26T23:10:00Z", "tab_open": true, "needs_login": true, "error_code": "AUTH_SESSION_EXPIRED", "selector_version": "2026.11.26.1", "detail": "Redirect detected to /login"},
			{"app_id": "indriver", "enabled": false, "status": "stub", "last_ok_ts": "", "tab_open": false, "needs_login": false, "error_code": "", "selector_version": "", "detail": "UNTESTED placeholder"},
			{"app_id": "alexa", "enabled": false, "status": "stub", "last_ok_ts": "", "tab_open": false, "needs_login": false, "error_code": "", "selector_version": "", "detail": "UNTESTED placeholder"}
		]
	}`
	hbISO, err := ParseHeartbeat([]byte(dossierSample))
	if err != nil {
		t.Fatalf("latido ISO-8601 del dossier rechazado: %v", err)
	}
	if len(hbISO.Apps) != 4 || hbISO.Ts.Uint64Ms() == 0 || hbISO.Apps[2].LastOkTs != 0 {
		t.Errorf("latido ISO-8601 mal decodificado: %+v", hbISO)
	}
	if _, err := ParseHeartbeat([]byte(`{"schema":"otro","ts":1}`)); err == nil {
		t.Error("se esperaba error con schema distinto")
	}
	if _, err := ParseCommand([]byte(`{"schema":"gato-cmd-v1","cmd_id":"c1","action":"ping","app_id":""}`)); err != nil {
		t.Errorf("comando válido rechazado: %v", err)
	}
	if _, err := ParseCommand([]byte(`{"schema":"gato-cmd-v1","cmd_id":"c2","action":"open_url"}`)); err == nil {
		t.Error("se esperaba error con acción fuera de la lista")
	}
}

func FuzzParseHeartbeat(f *testing.F) {
	f.Add([]byte(heartbeatSeed))
	f.Add([]byte(`{"schema":"gato-heartbeat-v1"}`))
	f.Add([]byte(`{"schema":"gato-heartbeat-v2","ts":1}`))
	f.Add([]byte(`{"schema":"gato-heartbeat-v1","apps":null,"ts":-1}`))
	f.Add([]byte(`not json`))
	f.Add([]byte(``))

	f.Fuzz(func(t *testing.T, data []byte) {
		hb, err := ParseHeartbeat(data)
		if err != nil {
			return
		}
		out, err := json.Marshal(hb)
		if err != nil {
			t.Fatalf("no se pudo re-serializar: %v", err)
		}
		again, err := ParseHeartbeat(out)
		if err != nil {
			t.Fatalf("la re-serialización no se pudo parsear: %v", err)
		}
		if !reflect.DeepEqual(hb, again) {
			t.Fatalf("ida y vuelta distinta:\n%+v\n%+v", hb, again)
		}
	})
}
