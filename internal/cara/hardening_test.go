package cara

import (
	"sync"
	"testing"
)

type adjustableClock struct {
	mu      sync.Mutex
	nowMs   uint64
	locHour uint8
	locMin  uint8
}

func (c *adjustableClock) NowMs() uint64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.nowMs
}

func (c *adjustableClock) LocalHourMinute() (uint8, uint8) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.locHour, c.locMin
}

func TestCornerPositionPersistResetReopenWizardAndQuietMute(t *testing.T) {
	t.Parallel()
	clk := &adjustableClock{nowMs: 1_795_850_000_000, locHour: 23, locMin: 45}
	ctrl, err := NewController(ControllerConfig{
		DataDir:    t.TempDir(),
		Standalone: true,
		DemoMode:   true,
		SkipWizard: true,
		Clock:      clk,
	})
	if err != nil {
		t.Fatalf("NewController: %v", err)
	}

	ack := ctrl.SaveCornerPosition(320, 480)
	if !ack.View.HasCustomCorner || ack.View.CornerX != 320 || ack.View.CornerY != 480 {
		t.Fatalf("expected saved corner (320,480), got %+v", ack.View)
	}

	ack = ctrl.ResetCornerPosition()
	if ack.View.HasCustomCorner {
		t.Fatal("expected custom corner reset")
	}

	ack = ctrl.ReopenWizard()
	if ack.View.WizardCompleted {
		t.Fatal("expected WizardCompleted == false after ReopenWizard")
	}

	// At 23:45 (QuietHoursActive == true), transition sounds must stay muted automatically.
	beforeMeow := ctrl.SoundEngine().PlayCount(SoundMeow)
	ack = ctrl.TriggerDemoScene("auth_wall")
	if !ack.View.QuietHoursActive {
		t.Fatal("expected QuietHoursActive at 23:45")
	}
	if ctrl.SoundEngine().PlayCount(SoundMeow) != beforeMeow {
		t.Fatal("expected meow muted during client quiet hours")
	}
}
