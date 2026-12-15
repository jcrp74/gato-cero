package cara

import (
	"testing"

	"gato-cero-go/internal/probes"
	"gato-cero-go/internal/proto"
)

func TestControllerStoreControlOffByDefaultAndPulseToast(t *testing.T) {
	t.Parallel()

	clk := probes.NewFakeClock(1_797_282_000_000, 15, 0)
	clk.SetLocalDateYMD("2026-12-14")
	ctrl, err := NewController(ControllerConfig{
		DataDir:    t.TempDir(),
		Standalone: true,
		SkipWizard: true,
		Clock:      clk,
	})
	if err != nil {
		t.Fatalf("NewController: %v", err)
	}

	vmOff := ctrl.GetViewModel()
	if vmOff.AllowStoreControl {
		t.Fatal("ViewModel.AllowStoreControl must be false by default")
	}

	ackBlocked := ctrl.SetPortalStoreState("rappi", proto.CommandActionCloseStore, "rest_of_day", true)
	if ackBlocked.View.AllowStoreControl {
		t.Fatal("expected View.AllowStoreControl=false when policy disables it")
	}
	foundBlockedRappi := false
	for _, sys := range ackBlocked.View.Systems {
		if sys.ID == "rappi" {
			foundBlockedRappi = true
			if sys.StoreActionStatus != "unverified_error" {
				t.Fatalf("expected unverified_error when store control disabled, got %+v", sys)
			}
		}
	}
	if !foundBlockedRappi {
		t.Fatal("missing rappi row after blocked SetPortalStoreState")
	}

	// Habilita allow_store_control vía política del realm sobre el fallback local.
	pol := proto.DefaultRemotePolicy()
	pol.Version = 3
	pol.AllowStoreControl = true
	res := ctrl.fallback.ExecuteControlCommand(proto.ControlCommandPayload{
		Command: proto.ControlCommandSyncPolicy,
		Payload: pol,
	}, false)
	if !res.Ok {
		t.Fatalf("SyncPolicy failed: %+v", res)
	}

	// Latido con rappi listo para control de tienda.
	ctrl.fallback.HandleNmMessage(proto.NmMessage{
		ExtensionID:    "ext-1",
		ChromeProfile:  "Default",
		PortInstanceID: "win-1",
		Payload:        proto.NmPayloadHeartbeat,
		Heartbeat: &proto.HeartbeatPayload{
			ChromeRunning:         true,
			ExtensionVersion:      "1.6.6",
			StoreControlReadyApps: []string{"rappi"},
			OpenTabApps:           []string{"rappi"},
		},
	})

	vmOn := ctrl.Sync()
	if !vmOn.AllowStoreControl {
		t.Fatal("ViewModel.AllowStoreControl should be true after SyncPolicy")
	}

	foundRappi := false
	for _, sys := range vmOn.Systems {
		if sys.ID == "rappi" {
			foundRappi = true
			if !sys.StoreControlReady {
				t.Fatalf("expected rappi SystemRow.StoreControlReady=true, got %+v", sys)
			}
		}
	}
	if !foundRappi {
		t.Fatal("missing rappi SystemRow in ViewModel.Systems")
	}

	ackNoConfirm := ctrl.SetPortalStoreState("rappi", proto.CommandActionCloseStore, "rest_of_day", false)
	if !ackNoConfirm.View.AllowStoreControl {
		t.Fatal("expected AllowStoreControl=true on ViewModel")
	}

	ackSent := ctrl.SetPortalStoreState("rappi", proto.CommandActionCloseStore, "rest_of_day", true)
	if !ackSent.Ok {
		t.Fatalf("expected SetPortalStoreState with confirm=true to queue, got %q", ackSent.Message)
	}

	_, card := ctrl.BuildPulseEvents()
	if card.Toast == "" && card.HeadlineEs == "" {
		t.Fatalf("expected informative card pulse event after queueing action, got %+v", card)
	}
}
