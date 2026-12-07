package core

import (
	"context"
	"testing"
	"time"

	"gato-cero-go/internal/proto"
)

// 7/12 (T-gato-autoreparacion): la caja se apaga de noche; el primer arranque del día instala aunque sean más de las 10.

func TestStartupWindowInstallsAfterTenOnFirstStartOfDay(t *testing.T) {
	t.Parallel()
	svc, dir := openUpdateSvc(t, "upd-startup", 14, 0)
	if !svc.OpenStartupInstallWindow("2026-12-07", StartupInstallWindow) {
		t.Fatal("el primer arranque del día debía abrir la ventana")
	}
	l := &fakeLauncher{}
	if out, err := svc.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir, "0.8.9")}, l); out != UpdateLaunched || err != nil {
		t.Fatalf("14:00 en la ventana de arranque: out=%v err=%v", out, err)
	}
	if len(l.runs) != 1 || l.runs[0][1] != "-silent" {
		t.Fatalf("runs=%v", l.runs)
	}
}

func TestStartupWindowOnlyOncePerDay(t *testing.T) {
	t.Parallel()
	svc, dir := openUpdateSvc(t, "upd-startup-once", 13, 0)
	if !svc.OpenStartupInstallWindow("2026-12-07", StartupInstallWindow) {
		t.Fatal("primer arranque: debía abrir")
	}
	// Segundo arranque del mismo día (caída a mediodía, vigilante, instalador): mismo directorio de datos.
	svc2, err := OpenWithDeps(Config{NodeID: "estacion-demo-1", DataDir: dir}, &fakeClock{nowMs: 1700000000000, locHour: 13, locMin: 30}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if svc2.OpenStartupInstallWindow("2026-12-07", StartupInstallWindow) {
		t.Fatal("el segundo arranque del día no debe abrir otra ventana")
	}
	l := &fakeLauncher{}
	if out, _ := svc2.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir, "0.8.9")}, l); out != UpdateDeferred || len(l.runs) != 0 {
		t.Fatalf("segundo arranque: out=%v runs=%v", out, l.runs)
	}
	svc3, _ := OpenWithDeps(Config{NodeID: "estacion-demo-1", DataDir: dir}, &fakeClock{nowMs: 1700000000000, locHour: 11, locMin: 0}, nil)
	if !svc3.OpenStartupInstallWindow("2026-12-08", StartupInstallWindow) {
		t.Fatal("al día siguiente vuelve a abrir")
	}
}

func TestStartupWindowExpiresAndHumanActivityVetoes(t *testing.T) {
	t.Parallel()
	// Vencida: pasó la ventana (reloj adelantado 16 min).
	svc, dir := openUpdateSvc(t, "upd-startup-exp", 15, 0)
	svc.OpenStartupInstallWindow("2026-12-07", StartupInstallWindow)
	clk := svc.inner.clock.(*fakeClock)
	clk.mu.Lock()
	clk.offset = uint64((StartupInstallWindow + time.Minute) / time.Millisecond)
	clk.mu.Unlock()
	l := &fakeLauncher{}
	if out, _ := svc.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir, "0.8.9")}, l); out != UpdateDeferred || len(l.runs) != 0 {
		t.Fatalf("vencida: out=%v runs=%v", out, l.runs)
	}
	// La persona tocó la tarjeta: no se interrumpe aunque la ventana siga abierta.
	svc2, dir2 := openUpdateSvc(t, "upd-startup-human", 15, 0)
	svc2.OpenStartupInstallWindow("2026-12-07", StartupInstallWindow)
	svc2.HandleIPC(proto.IpcRequestPayload{RequestType: proto.IpcRequestCara, Payload: proto.CaraCommandPayload{Action: proto.CaraCommandSnoozeNeedsHuman}})
	if out, _ := svc2.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir2, "0.8.9")}, l); out != UpdateDeferred || len(l.runs) != 0 {
		t.Fatalf("con uso de la persona: out=%v runs=%v", out, l.runs)
	}
	// El sondeo automático de la cara (GetSnapshot) NO cuenta como uso.
	svc3, dir3 := openUpdateSvc(t, "upd-startup-snap", 15, 0)
	svc3.OpenStartupInstallWindow("2026-12-07", StartupInstallWindow)
	svc3.HandleIPC(proto.IpcRequestPayload{RequestType: proto.IpcRequestCara, Payload: proto.CaraCommandPayload{Action: proto.CaraCommandGetSnapshot}})
	if out, _ := svc3.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir3, "0.8.9")}, l); out != UpdateLaunched {
		t.Fatalf("solo sondeo: out=%v", out)
	}
	// Incidente abierto: tampoco en la ventana.
	svc4, dir4 := openUpdateSvc(t, "upd-startup-issue", 15, 0)
	svc4.OpenStartupInstallWindow("2026-12-07", StartupInstallWindow)
	svc4.inner.activeIssue = &proto.IssueSummary{IssueID: 9, Status: "open"}
	if out, _ := svc4.RunUpdateCheck(context.Background(), &fakeChecker{staged: stagedFor(dir4, "0.8.9")}, &fakeLauncher{}); out != UpdateDeferred {
		t.Fatalf("incidente: out=%v", out)
	}
}
