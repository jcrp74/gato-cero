package cara

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
)

func TestRenderTrayPNGAllStatesAndPalettes(t *testing.T) {
	t.Parallel()
	states := []proto.VisualState{
		proto.VisualStateHealthy,
		proto.VisualStateRecovering,
		proto.VisualStateHunting,
		proto.VisualStateNeedsHuman,
		proto.VisualStateOffline,
		proto.VisualStateFish,
	}
	coats := []proto.CoatPalette{
		proto.CoatPaletteNaranja,
		proto.CoatPaletteTuxedo,
		proto.CoatPaletteSiames,
		proto.CoatPaletteGris,
		proto.CoatPaletteCalico,
	}
	collars := []proto.CollarColor{
		proto.CollarColorRojo,
		proto.CollarColorAzul,
		proto.CollarColorVerde,
		proto.CollarColorDorado,
		proto.CollarColorMorado,
	}
	for _, st := range states {
		st := st // capture range variable
		for _, ct := range coats {
			ct := ct // capture range variable
			for _, cl := range collars {
				cl := cl // capture range variable
				b := RenderTrayPNG(st, ct, cl)
				img, err := png.Decode(bytes.NewReader(b))
				if err != nil {
					t.Errorf("png.Decode failed for state=%s coat=%s collar=%s: %v", st, ct, cl, err)
					continue
				}
				// Verify dimensions
				bb := img.Bounds()
				if bb.Dx() != 32 || bb.Dy() != 32 {
					t.Errorf("unexpected size for state=%s coat=%s collar=%s: got %dx%d, want 32x32", st, ct, cl, bb.Dx(), bb.Dy())
					continue
				}
				// Count non-transparent pixels
				n := 0
				for y := bb.Min.Y; y < bb.Max.Y; y++ {
					for x := bb.Min.X; x < bb.Max.X; x++ {
						_, _, _, a := img.At(x, y).RGBA()
						if a > 0 {
							n++
						}
					}
				}
				if n < 250 {
					t.Errorf("too few opaque pixels for state=%s coat=%s collar=%s: got %d, want >= 250", st, ct, cl, n)
				}
			}
		}
	}
}

func TestSoundEngineTransitionsAndCooldowns(t *testing.T) {
	t.Parallel()
	// Test TransitionSoundFor
	if snd, ok := TransitionSoundFor(proto.VisualStateHealthy, proto.VisualStateHunting, false); !ok || snd != SoundChatter {
		t.Errorf("TransitionSoundFor(Healthy->Hunting) = (%v, %v), want (SoundChatter, true)", snd, ok)
	}
	if snd, ok := TransitionSoundFor(proto.VisualStateHealthy, proto.VisualStateNeedsHuman, false); !ok || snd != SoundMeow {
		t.Errorf("TransitionSoundFor(Healthy->NeedsHuman) = (%v, %v), want (SoundMeow, true)", snd, ok)
	}
	if snd, ok := TransitionSoundFor(proto.VisualStateHunting, proto.VisualStateHealthy, false); !ok || snd != SoundPurr {
		t.Errorf("TransitionSoundFor(Hunting->Healthy) = (%v, %v), want (SoundPurr, true)", snd, ok)
	}
	if snd, ok := TransitionSoundFor(proto.VisualStateHealthy, proto.VisualStateFish, false); !ok || snd != SoundPurr {
		t.Errorf("TransitionSoundFor(Healthy->Fish) = (%v, %v), want (SoundPurr, true)", snd, ok)
	}
	// Test SoundEngine cooldowns
	clk := probes.NewFakeClock(1000, 10, 0)
	eng := NewSoundEngine(clk)
	// Play purr at t=1000
	if !eng.Play(SoundPurr, true) {
		t.Error("Play(SoundPurr) should succeed at t=1000")
	}
	if c := eng.PlayCount(SoundPurr); c != 1 {
		t.Errorf("PlayCount(SoundPurr) = %d, want 1", c)
	}
	// Try again at t=1000+7999 (before cooldown expires)
	clk.Advance(7999)
	if eng.Play(SoundPurr, true) {
		t.Error("Play(SoundPurr) should fail before cooldown expires")
	}
	// Advance 1 ms to expire cooldown
	clk.Advance(1)
	if !eng.Play(SoundPurr, true) {
		t.Error("Play(SoundPurr) should succeed after cooldown expires")
	}
	if c := eng.PlayCount(SoundPurr); c != 2 {
		t.Errorf("PlayCount(SoundPurr) = %d, want 2", c)
	}
	// Test meow cooldown (10s)
	clk.SetNowMs(2000)
	if !eng.Play(SoundMeow, true) {
		t.Error("Play(SoundMeow) should succeed at t=2000")
	}
	clk.Advance(9999)
	if eng.Play(SoundMeow, true) {
		t.Error("Play(SoundMeow) should fail before cooldown expires")
	}
	clk.Advance(1)
	if !eng.Play(SoundMeow, true) {
		t.Error("Play(SoundMeow) should succeed after cooldown expires")
	}
	// Test chatter cooldown (25s)
	clk.SetNowMs(3000)
	if !eng.Play(SoundChatter, true) {
		t.Error("Play(SoundChatter) should succeed at t=3000")
	}
	clk.Advance(24999)
	if eng.Play(SoundChatter, true) {
		t.Error("Play(SoundChatter) should fail before cooldown expires")
	}
	clk.Advance(1)
	if !eng.Play(SoundChatter, true) {
		t.Error("Play(SoundChatter) should succeed after cooldown expires")
	}
}

func TestControllerViewModelPulseBoundsAndC4Preview(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	cfg := ControllerConfig{
		DataDir:    dir,
		Standalone: true,
		DemoMode:   true,
		Clock:      probes.NewFakeClock(1000, 10, 0),
	}
	ctrl, err := NewController(cfg)
	if err != nil {
		t.Fatalf("NewController failed: %v", err)
	}
	// Verify systems rows
	vm := ctrl.GetViewModel()
	if len(vm.Systems) != 5 {
		t.Errorf("expected 5 systems, got %d", len(vm.Systems))
	}
	ids := make([]string, 0, 5)
	for _, r := range vm.Systems {
		ids = append(ids, r.ID)
	}
	for _, id := range []string{"crm", "pedidosya", "rappi", "indrive", "alexa"} {
		if !containsStr(ids, id) {
			t.Errorf("missing system row for %s", id)
		}
	}
	// Verify portal navigations
	if vm.PortalNavigations != 0 {
		t.Errorf("expected PortalNavigations=0, got %d", vm.PortalNavigations)
	}
	// Verify pulse events bounds
	corner, card := ctrl.BuildPulseEvents()
	if corner.Target != TargetCorner {
		t.Errorf("corner.Target = %q, want %q", corner.Target, TargetCorner)
	}
	if card.Target != TargetCard {
		t.Errorf("card.Target = %q, want %q", card.Target, TargetCard)
	}
	b1, _ := json.Marshal(corner)
	b2, _ := json.Marshal(card)
	if len(b1) >= MaxPulseEventBytes {
		t.Errorf("corner pulse event size = %d, want < %d", len(b1), MaxPulseEventBytes)
	}
	if len(b2) >= MaxPulseEventBytes {
		t.Errorf("card pulse event size = %d, want < %d", len(b2), MaxPulseEventBytes)
	}
	// Verify C4 preview sanitization
	preview := ctrl.PreviewReportJSON(ReportInput{AppID: "pedidosya", Chip: "no_orders", Note: "Tel 999888777, mail maria@ejemplo.pe"})
	if bytes.Contains([]byte(preview), []byte("999888777")) {
		t.Error("PreviewReportJSON leaked phone number")
	}
	if bytes.Contains([]byte(preview), []byte("maria@ejemplo.pe")) {
		t.Error("PreviewReportJSON leaked email")
	}
	// Verify wizard completion and demo scene
	wiz := WizardInput{CatName: "Mishi", Coat: "naranja", Collar: "rojo", HouseShape: "rounded_square", CatSize: "medium", MascotActive: false}
	ack := ctrl.CompleteWizard(wiz)
	if !ack.Ok {
		t.Errorf("CompleteWizard failed: %s", ack.Message)
	}
	// Trigger demo scene
	ack = ctrl.TriggerDemoScene("auth_wall")
	if !ack.Ok {
		t.Errorf("TriggerDemoScene failed: %s", ack.Message)
	}
	// Verify state transition
	vm2 := ctrl.GetViewModel()
	if vm2.GlobalState != proto.AgentStateNeedsYou.String() {
		t.Errorf("expected GlobalState=NEEDS_YOU after auth_wall demo, got %s", vm2.GlobalState)
	}
}

func TestWizardPreferencesPersistAcrossRestart(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	ctrl1, err := NewController(ControllerConfig{Standalone: true, DataDir: dir})
	if err != nil {
		t.Fatalf("NewController 1: %v", err)
	}
	ack := ctrl1.CompleteWizard(WizardInput{
		CatName: "Pelusa", Coat: "tuxedo", Collar: "azul",
		HouseShape: "circle", CatSize: "large", MascotActive: false,
	})
	if !ack.Ok || !ack.View.WizardCompleted {
		t.Fatalf("expected WizardCompleted=true after CompleteWizard")
	}

	ctrl2, err := NewController(ControllerConfig{Standalone: true, DataDir: dir})
	if err != nil {
		t.Fatalf("NewController 2: %v", err)
	}
	vm := ctrl2.GetViewModel()
	if !vm.WizardCompleted || vm.CatName != "Pelusa" || vm.Coat != "tuxedo" || vm.CatSize != "large" || vm.PresenceMode != "tray_only" {
		t.Fatalf("preferences did not persist across restart: %+v", vm)
	}
}

func TestControllerUsesRealmProfileFromPolicy(t *testing.T) {
	t.Parallel()
	// Sin política de realm: nombre genérico, ningún cliente escrito en el código.
	plain, err := NewController(ControllerConfig{DataDir: t.TempDir(), Standalone: true, DemoMode: true, Clock: probes.NewFakeClock(1000, 10, 0)})
	if err != nil {
		t.Fatalf("NewController: %v", err)
	}
	vm := plain.GetViewModel()
	if vm.Systems[0].ID != "crm" || vm.Systems[0].Name != proto.GenericCRMName || vm.Systems[0].BadgeLabel != proto.GenericCRMName {
		t.Fatalf("fila CRM genérica = %+v", vm.Systems[0])
	}

	// Con la política del realm (lo que manda la central): nombre, insignia, etiqueta y catálogo.
	dir := t.TempDir()
	pol := proto.DefaultRemotePolicy()
	pol.Realm = &proto.RealmProfile{ID: "ejemplo", Name: "Restaurante Ejemplo", Badge: &proto.Badge{Label: "RE", Bg: "#0f766e", Fg: "#fff"}}
	pol.Connectors = []proto.ConnectorSpec{{ID: "rappi", DisplayName: "Rappi Aliados"}, {ID: "pedidosya", Badge: &proto.Badge{Label: "PY", Bg: "#e11d48"}}}
	raw, _ := json.Marshal(pol)
	if err := os.WriteFile(filepath.Join(dir, "policy.json"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	ctrl, err := NewController(ControllerConfig{DataDir: dir, Standalone: true, DemoMode: true, Clock: probes.NewFakeClock(1000, 10, 0)})
	if err != nil {
		t.Fatalf("NewController: %v", err)
	}
	vm = ctrl.GetViewModel()
	if vm.NodeLabel != "Restaurante Ejemplo" {
		t.Errorf("NodeLabel = %q", vm.NodeLabel)
	}
	if len(vm.Systems) != 3 {
		t.Fatalf("filas = %d (%+v), want CRM + 2 conectores del realm", len(vm.Systems), vm.Systems)
	}
	crm := vm.Systems[0]
	if crm.Name != "Restaurante Ejemplo" || crm.BadgeLabel != "RE" || crm.BadgeBg != "#0f766e" {
		t.Errorf("fila CRM = %+v", crm)
	}
	if vm.Systems[1].ID != "rappi" || vm.Systems[1].Name != "Rappi Aliados" {
		t.Errorf("fila 1 = %+v", vm.Systems[1])
	}
	if vm.Systems[2].ID != "pedidosya" || vm.Systems[2].BadgeLabel != "PY" {
		t.Errorf("fila 2 = %+v", vm.Systems[2])
	}
}

func TestTextosDelGatoDecididosPorJC(t *testing.T) {
	t.Parallel()
	want := map[proto.VisualState]string{
		proto.VisualStateProwling: "hmm...",
		proto.VisualStateHunting:  "¡Veo algo!",
		proto.VisualStateNeedsYou: "¡Sígueme!",
		proto.VisualStateFish:     "¡Para ti! 🐟",
	}
	for st, w := range want {
		if got := BubbleForState(st); got != w {
			t.Errorf("BubbleForState(%s) = %q, want %q", st.String(), got, w)
		}
	}
	snap := proto.CoreSnapshot{ActiveIssue: &proto.IssueSummary{IssueID: 0, OpenedAt: "2026-11-30T20:00:00Z"}}
	if vm := BuildViewModel(snap, true, false); vm.HuntingReported || vm.HuntingSince != "2026-11-30T20:00:00Z" {
		t.Errorf("sin confirmar: reported=%v since=%q", vm.HuntingReported, vm.HuntingSince)
	}
	snap.ActiveIssue.IssueID = 7
	if vm := BuildViewModel(snap, true, false); !vm.HuntingReported {
		t.Errorf("con issue 7 el reporte debe figurar como confirmado")
	}
}

func TestInDriveStatusMatchesRappiWithRecentRead(t *testing.T) {
	t.Parallel()
	snap := proto.CoreSnapshot{
		Layers: proto.TelemetryLayers{OsOnline: true},
		Apps: []proto.AppView{
			{AppID: "rappi", DisplayName: "Rappi", State: proto.AgentStateHealthy, LastReadAgeSec: 18, StatusEs: "Leyendo normal (hace 18 s)"},
			{AppID: "indriver", State: proto.AgentStateHealthy, LastReadAgeSec: 18},
		},
	}
	vm := BuildViewModel(snap, false, false)
	var rappiRow, indriveRow *SystemRow
	for i := range vm.Systems {
		switch vm.Systems[i].ID {
		case "rappi":
			rappiRow = &vm.Systems[i]
		case "indrive":
			indriveRow = &vm.Systems[i]
		}
	}
	if rappiRow == nil || indriveRow == nil {
		t.Fatalf("faltan filas rappi (%v) o indrive (%v)", rappiRow, indriveRow)
	}
	want := "Leyendo normal (hace 18 s)"
	if rappiRow.DetailText != want {
		t.Fatalf("rappi DetailText = %q, want %q", rappiRow.DetailText, want)
	}
	if indriveRow.DetailText != rappiRow.DetailText {
		t.Errorf("indrive DetailText = %q, want %q (igual que Rappi)", indriveRow.DetailText, rappiRow.DetailText)
	}
	if indriveRow.PillText != rappiRow.PillText {
		t.Errorf("indrive PillText = %q, want %q", indriveRow.PillText, rappiRow.PillText)
	}
	if indriveRow.Name != "inDrive" {
		t.Errorf("indrive Name = %q, want inDrive", indriveRow.Name)
	}
}
