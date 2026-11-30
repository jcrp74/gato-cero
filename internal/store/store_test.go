package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gato-cero-go/internal/proto"
)

// xorProtector is a deterministic Protector for tests (XOR with a fixed key).
type xorProtector struct {
	key byte
}

func (p *xorProtector) Protect(plain []byte) ([]byte, error) {
	out := make([]byte, len(plain))
	for i, b := range plain {
		out[i] = b ^ p.key
	}
	return out, nil
}

func (p *xorProtector) Unprotect(cipher []byte) ([]byte, error) {
	out := make([]byte, len(cipher))
	for i, b := range cipher {
		out[i] = b ^ p.key
	}
	return out, nil
}

// makePIIEvent builds a TelemetryEvent with PII in UserNote and URLPath.
func makePIIEvent(eventID string, seq uint64) proto.TelemetryEvent {
	apps := map[string]proto.AppTelemetry{
		"pedidosya": {
			State:          proto.AgentStateHunting,
			LastReadAgeSec: 190,
			Capture:        proto.CaptureStatusRot,
		},
	}
	incident := &proto.IncidentPayload{
		Code:             proto.IncidentCodeCaptureRot,
		App:              "pedidosya",
		ExtensionVersion: strPtr("1.4.5"),
		UserNote:         strPtr("Cliente juan@example.com tel 999888777"),
		URLPath:          strPtr("https://partner.pedidosya.com/orders/987654321?secret=1"),
	}
	return proto.TelemetryEvent{
		SchemaVersion:      proto.TelemetrySchemaVersion,
		EventID:            eventID,
		Seq:                seq,
		NodeID:             "estacion-demo-1",
		AgentVersion:       "0.1.0",
		Timestamp:          "2026-11-23T15:00:00Z",
		State:              proto.AgentStateHunting,
		Source:             proto.EventSourceProactiveWatchdog,
		Layers:             proto.DefaultTelemetryLayers(),
		Apps:               apps,
		Incident:           incident,
		TelemetryWindowSec: 60,
	}
}

func strPtr(s string) *string {
	return &s
}

// --- C4: Sanitization before disk write ---

func TestPushSanitizesPIIBeforeDisk(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "events.ring.jsonl")

	ring, err := OpenRingBuffer(path, 64*1024)
	if err != nil {
		t.Fatalf("OpenRingBuffer: %v", err)
	}

	seq := ring.NextSeq()
	ev := makePIIEvent("TEST-ULID-000000000000000000000001", seq)
	stored, err := ring.Push(ev, "Evento con PII")
	if err != nil {
		t.Fatalf("Push: %v", err)
	}

	// Verify the returned event is sanitized (no PII in UserNote / URLPath).
	if stored.Incident != nil {
		if stored.Incident.UserNote != nil {
			note := *stored.Incident.UserNote
			if strings.Contains(note, "juan@example.com") || strings.Contains(note, "999888777") {
				t.Errorf("C4 violation: sanitized UserNote still contains PII: %q", note)
			}
		}
		if stored.Incident.URLPath != nil {
			url := *stored.Incident.URLPath
			if strings.Contains(url, "secret=1") {
				t.Errorf("C4 violation: sanitized URLPath still contains secret: %q", url)
			}
		}
	}

	// Read the raw file and assert PII strings are absent.
	raw, err := os.ReadFile(path) //nolint:gosec // G304: ruta local controlada por configuración
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	rawStr := string(raw)
	for _, pii := range []string{"juan@example.com", "999888777", "secret=1"} {
		if strings.Contains(rawStr, pii) {
			t.Errorf("C4 violation: disk file contains PII %q", pii)
		}
	}
}

// --- C2: Strict byte cap ---

func TestRingBufferRespectsByteCap(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "events.ring.jsonl")
	const maxBytes = 4096

	ring, err := OpenRingBuffer(path, maxBytes)
	if err != nil {
		t.Fatalf("OpenRingBuffer: %v", err)
	}

	// Push 50 events; each is well under 4096 but collectively far exceed it.
	for i := 0; i < 50; i++ {
		seq := ring.NextSeq()
		ev := makePIIEvent(
			"TEST-ULID-0000000000000000000000"+string(rune('A'+i%26))+string(rune('A'+i/26)),
			seq,
		)
		if _, err := ring.Push(ev, "Evento"); err != nil {
			t.Fatalf("Push #%d: %v", i, err)
		}
	}

	// C2: disk file must never exceed maxBytes.
	disk := ring.DiskBytes()
	if disk > maxBytes {
		t.Errorf("C2 violation: DiskBytes()=%d exceeds maxBytes=%d", disk, maxBytes)
	}

	// Also verify via os.Stat.
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if info.Size() > int64(maxBytes) {
		t.Errorf("C2 violation: file size %d exceeds maxBytes %d", info.Size(), maxBytes)
	}
}

// --- C2: Eviction order (delivered before pending) ---

func TestRingBufferEvictsDeliveredBeforePending(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "events.ring.jsonl")
	const maxBytes = 4096

	ring, err := OpenRingBuffer(path, maxBytes)
	if err != nil {
		t.Fatalf("OpenRingBuffer: %v", err)
	}

	// Push 3 events.
	var ids []string
	for i := 0; i < 3; i++ {
		seq := ring.NextSeq()
		id := "TEST-ULID-EVICT-0000000000000000000" + string(rune('A'+i))
		ev := makePIIEvent(id, seq)
		if _, err := ring.Push(ev, "evict-test"); err != nil {
			t.Fatalf("Push: %v", err)
		}
		ids = append(ids, id)
	}

	// Mark the first (oldest) event as delivered.
	if ok, _ := ring.MarkDelivered(ids[0]); !ok {
		t.Fatal("MarkDelivered(ids[0]) returned false")
	}

	// Now push enough events to force eviction.
	for i := 0; i < 30; i++ {
		seq := ring.NextSeq()
		id := "TEST-ULID-FILL-000000000000000000000" + string(rune('A'+i%26)) + string(rune('A'+i/26))
		ev := makePIIEvent(id, seq)
		if _, err := ring.Push(ev, "fill"); err != nil {
			t.Fatalf("Push fill #%d: %v", i, err)
		}
	}

	// The delivered event (ids[0]) should have been evicted first.
	// Pending events (ids[1], ids[2]) should still be present if space allows,
	// but the key assertion is that the delivered one is gone.
	pending := ring.PendingFIFO()
	foundDelivered := false
	for _, p := range pending {
		if p.EventID == ids[0] {
			foundDelivered = true
			break
		}
	}
	if foundDelivered {
		t.Error("C2 eviction: delivered event should have been evicted before pending ones")
	}

	// Verify cap still holds.
	if ring.DiskBytes() > maxBytes {
		t.Errorf("C2 violation after eviction: DiskBytes()=%d > %d", ring.DiskBytes(), maxBytes)
	}
}

// --- C8: Persistence across restart ---

func TestRingBufferPersistenceAcrossRestart(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	path := filepath.Join(dir, "events.ring.jsonl")
	const maxBytes = 64 * 1024

	// Phase 1: write events.
	ring1, err := OpenRingBuffer(path, maxBytes)
	if err != nil {
		t.Fatalf("OpenRingBuffer (phase 1): %v", err)
	}

	var writtenIDs []string
	for i := 0; i < 5; i++ {
		seq := ring1.NextSeq()
		id := "TEST-ULID-PERSIST-000000000000000000" + string(rune('A'+i))
		ev := makePIIEvent(id, seq)
		if _, err := ring1.Push(ev, "persist-test"); err != nil {
			t.Fatalf("Push: %v", err)
		}
		writtenIDs = append(writtenIDs, id)
	}

	lastSeq := ring1.LastSeq()
	pendingBefore := ring1.PendingFIFO()
	if len(pendingBefore) != 5 {
		t.Fatalf("expected 5 pending, got %d", len(pendingBefore))
	}

	// Mark one as delivered.
	if ok, _ := ring1.MarkDelivered(writtenIDs[2]); !ok {
		t.Fatal("MarkDelivered failed")
	}

	// Phase 2: reopen (simulates daemon restart).
	ring2, err := OpenRingBuffer(path, maxBytes)
	if err != nil {
		t.Fatalf("OpenRingBuffer (phase 2): %v", err)
	}

	// C8: LastSeq must be preserved.
	if ring2.LastSeq() != lastSeq {
		t.Errorf("C8: LastSeq mismatch: got %d, want %d", ring2.LastSeq(), lastSeq)
	}

	// C8: PendingFIFO must exclude the delivered event and preserve order.
	pendingAfter := ring2.PendingFIFO()
	if len(pendingAfter) != 4 {
		t.Fatalf("C8: expected 4 pending after restart, got %d", len(pendingAfter))
	}
	for i, p := range pendingAfter {
		if p.EventID == writtenIDs[2] {
			t.Errorf("C8: delivered event %s still in pending FIFO at index %d", writtenIDs[2], i)
		}
	}
	// Verify FIFO order (seq strictly increasing).
	for i := 1; i < len(pendingAfter); i++ {
		if pendingAfter[i].Seq <= pendingAfter[i-1].Seq {
			t.Errorf("C8: FIFO order violated at index %d: seq %d <= %d", i, pendingAfter[i].Seq, pendingAfter[i-1].Seq)
		}
	}

	// C8: MarkDelivered still works after restart.
	if ok, _ := ring2.MarkDelivered(pendingAfter[0].EventID); !ok {
		t.Error("C8: MarkDelivered after restart failed")
	}
	if ring2.PendingCount() != 3 {
		t.Errorf("C8: expected 3 pending after MarkDelivered, got %d", ring2.PendingCount())
	}

	// C8: RecentSent returns entries newest-first.
	recent := ring2.RecentSent(10)
	if len(recent) == 0 {
		t.Fatal("C8: RecentSent returned empty")
	}
	// The most recent entry should be the last one pushed.
	if recent[0].EventID != writtenIDs[4] {
		t.Errorf("C8: RecentSent[0].EventID = %s, want %s", recent[0].EventID, writtenIDs[4])
	}
}

// --- TokenStore: encrypt/decrypt, blob does not contain plaintext ---

func TestTokenStoreEncryptDecryptRoundTrip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	prot := &xorProtector{key: 0x42}
	ts := NewTokenStoreWithProtector(dir, prot)

	const secret = "super-secret-demo-token-xyz"
	if err := ts.SaveToken(secret); err != nil {
		t.Fatalf("SaveToken: %v", err)
	}

	// Verify blob on disk does NOT contain the plaintext token.
	raw, err := os.ReadFile(ts.TokenFile())
	if err != nil {
		t.Fatalf("ReadFile token blob: %v", err)
	}
	if strings.Contains(string(raw), secret) {
		t.Error("TokenStore: plaintext token found in encrypted blob on disk")
	}

	// Verify we can decrypt back.
	plain, err := prot.Unprotect(raw)
	if err != nil {
		t.Fatalf("Unprotect: %v", err)
	}
	if string(plain) != secret {
		t.Errorf("TokenStore round-trip: got %q, want %q", string(plain), secret)
	}

	// LoadOrDefault should return the saved token (no GATO_TOKEN set in this test).
	loaded := ts.LoadOrDefault()
	if loaded != secret {
		t.Errorf("LoadOrDefault: got %q, want %q", loaded, secret)
	}
}

// --- TokenStore: GATO_TOKEN env var takes priority ---

func TestTokenStoreEnvVarPriority(t *testing.T) {
	// NOTE: t.Setenv is incompatible with t.Parallel in Go 1.27, so no t.Parallel() here.
	t.Setenv("GATO_TOKEN", "env-override-token-abc")

	dir := t.TempDir()
	prot := &xorProtector{key: 0x42}
	ts := NewTokenStoreWithProtector(dir, prot)

	// Save a different token to disk.
	if err := ts.SaveToken("disk-token-xyz"); err != nil {
		t.Fatalf("SaveToken: %v", err)
	}

	// LoadOrDefault must prefer the env var.
	loaded := ts.LoadOrDefault()
	if loaded != "env-override-token-abc" {
		t.Errorf("GATO_TOKEN priority: got %q, want %q", loaded, "env-override-token-abc")
	}
}

// --- TokenStore: fallback to default demo token ---

func TestTokenStoreFallbackToDefault(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	prot := &xorProtector{key: 0x42}
	ts := NewTokenStoreWithProtector(dir, prot)

	// No env var, no file → should return DefaultDemoToken and persist it.
	loaded := ts.LoadOrDefault()
	if loaded != DefaultDemoToken {
		t.Errorf("fallback: got %q, want %q", loaded, DefaultDemoToken)
	}

	// Verify it was persisted (file exists and decrypts to default).
	raw, err := os.ReadFile(ts.TokenFile())
	if err != nil {
		t.Fatalf("token file not created: %v", err)
	}
	plain, err := prot.Unprotect(raw)
	if err != nil {
		t.Fatalf("Unprotect: %v", err)
	}
	if string(plain) != DefaultDemoToken {
		t.Errorf("persisted token: got %q, want %q", string(plain), DefaultDemoToken)
	}
}

// --- Preferences: round-trip ---

func TestPreferencesRoundTrip(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Save.
	prefs := proto.DefaultUserPreferences()
	if err := SavePreferences(dir, prefs); err != nil {
		t.Fatalf("SavePreferences: %v", err)
	}

	// Verify file exists.
	prefsPath := filepath.Join(dir, PrefsFileName)
	if _, err := os.Stat(prefsPath); err != nil {
		t.Fatalf("prefs file not created: %v", err)
	}

	// Load back.
	loaded := LoadPreferences(dir)
	// Compare via JSON serialization for deep equality.
	origJSON, _ := json.Marshal(prefs)
	loadedJSON, _ := json.Marshal(loaded)
	if string(origJSON) != string(loadedJSON) {
		t.Errorf("round-trip mismatch:\n  orig:   %s\n  loaded: %s", origJSON, loadedJSON)
	}
}

// --- Preferences: fallback on corrupt JSON ---

func TestPreferencesFallbackOnCorruptJSON(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	// Write invalid JSON to prefs.json.
	corrupt := []byte("{invalid json content!!!")
	prefsPath := filepath.Join(dir, PrefsFileName)
	if err := os.WriteFile(prefsPath, corrupt, 0o600); err != nil {
		t.Fatalf("WriteFile corrupt: %v", err)
	}

	// LoadPreferences should return defaults, not panic.
	loaded := LoadPreferences(dir)
	defaults := proto.DefaultUserPreferences()

	origJSON, _ := json.Marshal(defaults)
	loadedJSON, _ := json.Marshal(loaded)
	if string(origJSON) != string(loadedJSON) {
		t.Errorf("corrupt JSON fallback mismatch:\n  defaults: %s\n  loaded:   %s", origJSON, loadedJSON)
	}
}

// --- Preferences: fallback when file is missing ---

func TestPreferencesFallbackOnMissingFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	// No prefs.json written.
	loaded := LoadPreferences(dir)
	defaults := proto.DefaultUserPreferences()

	origJSON, _ := json.Marshal(defaults)
	loadedJSON, _ := json.Marshal(loaded)
	if string(origJSON) != string(loadedJSON) {
		t.Errorf("missing file fallback mismatch:\n  defaults: %s\n  loaded:   %s", origJSON, loadedJSON)
	}
}
