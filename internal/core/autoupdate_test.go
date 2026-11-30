package core

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"gato-cero-go/internal/proto"
	"gato-cero-go/internal/updater"
)

type fakeChecker struct {
	staged *updater.Staged
	err    error
	mu     sync.Mutex
	calls  int
}

func (f *fakeChecker) Check(context.Context) (*updater.Staged, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.staged, f.err
}

func (f *fakeChecker) Calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type fakeLauncher struct {
	mu   sync.Mutex
	runs [][]string
}

func (f *fakeLauncher) Launch(path string, args ...string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.runs = append(f.runs, append([]string{path}, args...))
	return nil
}

func openUpdateSvc(t *testing.T, tag string, h, m uint8) (*CoreService, string) {
	t.Helper()
	dir := tempDir(t, tag)
	svc, err := OpenWithDeps(Config{NodeID: "estacion-demo-1", DataDir: dir}, &fakeClock{nowMs: 1700000000000, locHour: h, locMin: m}, nil)
	if err != nil {
		t.Fatalf("OpenWithDeps: %v", err)
	}
	return svc, dir
}

func stagedFor(dir, version string) *updater.Staged {
	return &updater.Staged{Version: version, Path: filepath.Join(UpdatesDir(dir), "GatoCero-Setup-"+version+".exe"),
		ChangelogURL: "https://github.com/jcrp74/gato-cero/blob/main/CHANGELOG.md"}
}

func TestAutoUpdateLaunchesSilentOffPeak(t *testing.T) {
	t.Parallel()
	svc, dir := openUpdateSvc(t, "upd-launch", 3, 0)
	before := len(svc.inner.ring.PendingFIFO())
	l := &fakeLauncher{}
	out, err := svc.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir, "0.8.9")}, l)
	if err != nil || out != UpdateLaunched {
		t.Fatalf("out=%v err=%v", out, err)
	}
	if len(l.runs) != 1 || l.runs[0][1] != "-silent" {
		t.Fatalf("runs=%v", l.runs)
	}
	if _, err := os.Stat(filepath.Join(UpdatesDir(dir), updateMarkerName)); err != nil {
		t.Fatalf("marcador: %v", err)
	}
	if len(svc.inner.ring.PendingFIFO()) != before+1 {
		t.Error("faltó registrar el evento «Actualizando a v0.8.9»")
	}
}

func TestAutoUpdateOnlyBetweenMidnightAndTenThenOneClick(t *testing.T) {
	t.Parallel()
	svc, dir := openUpdateSvc(t, "upd-window", 10, 0) // 10:00 ya está fuera del horario
	l := &fakeLauncher{}
	if out, _ := svc.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir, "0.8.9")}, l); out != UpdateDeferred || len(l.runs) != 0 {
		t.Fatalf("10:00: out=%v runs=%v", out, l.runs)
	}
	resp := svc.HandleIPC(proto.IpcRequestPayload{RequestType: proto.IpcRequestCara, Payload: proto.CaraCommandPayload{Action: proto.CaraCommandGetSnapshot}})
	if snap, _ := resp.Payload.(proto.CoreSnapshot); snap.PendingUpdateVersion != "0.8.9" {
		t.Fatalf("la tarjeta debe ver la actualización pendiente: %q", snap.PendingUpdateVersion)
	}
	// 1 clic de la persona: instala aunque esté fuera del horario.
	resp = svc.HandleIPC(proto.IpcRequestPayload{RequestType: proto.IpcRequestCara, Payload: proto.CaraCommandPayload{Action: proto.CaraCommandInstallPendingUpdate}})
	if len(l.runs) != 1 || l.runs[0][1] != "-silent" {
		t.Fatalf("1 clic: runs=%v", l.runs)
	}
	if snap, _ := resp.Payload.(proto.CoreSnapshot); snap.PendingUpdateVersion != "" {
		t.Fatalf("tras instalar ya no debe quedar pendiente: %q", snap.PendingUpdateVersion)
	}
}

func TestAutoUpdateWindowEdgesAndOpenIncident(t *testing.T) {
	t.Parallel()
	for _, hm := range [][2]uint8{{0, 0}, {9, 59}} {
		svc, dir := openUpdateSvc(t, fmt.Sprintf("upd-edge-%d", hm[0]), hm[0], hm[1])
		if out, _ := svc.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir, "0.8.9")}, &fakeLauncher{}); out != UpdateLaunched {
			t.Fatalf("%02d:%02d: out=%v", hm[0], hm[1], out)
		}
	}
	svc, dir := openUpdateSvc(t, "upd-issue", 3, 0)
	svc.inner.activeIssue = &proto.IssueSummary{IssueID: 7, Status: "open"}
	l := &fakeLauncher{}
	if out, _ := svc.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir, "0.8.9")}, l); out != UpdateDeferred || len(l.runs) != 0 {
		t.Fatalf("incidente: out=%v runs=%v", out, l.runs)
	}
}

func TestAutoUpdateNoUpdateAndErrors(t *testing.T) {
	t.Parallel()
	svc, _ := openUpdateSvc(t, "upd-none", 10, 0)
	l := &fakeLauncher{}
	if out, err := svc.RunUpdateCheck(context.Background(), &fakeChecker{err: updater.ErrNoUpdate}, l); out != UpdateNone || err != nil {
		t.Fatalf("out=%v err=%v", out, err)
	}
	if out, err := svc.RunUpdateCheck(context.Background(), &fakeChecker{err: updater.ErrInvalidSignature}, l); out != UpdateFailed || !errors.Is(err, updater.ErrInvalidSignature) {
		t.Fatalf("out=%v err=%v", out, err)
	}
	if len(l.runs) != 0 {
		t.Fatal("no debía lanzar nada")
	}
}

func TestAnnounceAppliedUpdateShowsNoticeWithChangelogLink(t *testing.T) {
	t.Parallel()
	svc, dir := openUpdateSvc(t, "upd-announce", 3, 0)
	if _, err := svc.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir, proto.DefaultAgentVersion)}, &fakeLauncher{}); err != nil {
		t.Fatal(err)
	}
	// Arranca «la versión nueva» con la misma carpeta de datos.
	svc2, err := OpenWithDeps(Config{NodeID: "estacion-demo-1", DataDir: dir}, &fakeClock{nowMs: 1700000100000, locHour: 10}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !svc2.AnnounceAppliedUpdate() {
		t.Fatal("esperaba aviso de actualización")
	}
	n := svc2.inner.activeNotice
	if n == nil || !strings.Contains(n.BodyEs, "se actualizó a v"+proto.DefaultAgentVersion) ||
		!strings.Contains(n.BodyEs, "Solo se abre si haces clic") || n.LinkURL != "https://github.com/jcrp74/gato-cero/blob/main/CHANGELOG.md" {
		t.Fatalf("aviso: %+v", n)
	}
	if svc2.AnnounceAppliedUpdate() {
		t.Fatal("el aviso debe salir una sola vez")
	}
}

func TestAnnounceAppliedUpdateNotAppliedNoNotice(t *testing.T) {
	t.Parallel()
	svc, dir := openUpdateSvc(t, "upd-notapplied", 3, 0)
	if _, err := svc.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir, "99.0.0")}, &fakeLauncher{}); err != nil {
		t.Fatal(err)
	}
	if svc.AnnounceAppliedUpdate() || svc.inner.activeNotice != nil {
		t.Fatal("no debía avisar si la versión no cambió")
	}
}

func TestAutoUpdateLoopSchedule(t *testing.T) {
	t.Parallel()
	svc, _ := openUpdateSvc(t, "upd-loop", 10, 0)
	waits := make(chan time.Duration, 4)
	fire := make(chan time.Time)
	after := func(d time.Duration) <-chan time.Time {
		waits <- d
		return fire
	}
	chk := &fakeChecker{err: updater.ErrNoUpdate}
	stop := svc.StartAutoUpdateLoop(context.Background(), chk, &fakeLauncher{}, after)
	if d := <-waits; d != UpdateFirstCheckDelay {
		t.Fatalf("primera espera %v", d)
	}
	fire <- time.Time{}
	if d := <-waits; d != UpdateCheckInterval {
		t.Fatalf("segunda espera %v", d)
	}
	stop()
	if chk.Calls() != 1 {
		t.Fatalf("revisiones=%d", chk.Calls())
	}
}
