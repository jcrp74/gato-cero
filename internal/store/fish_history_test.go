package store

import (
	"testing"

	"gato-cero-go/internal/proto"
)

func TestFishHistorySaveLoadAnd30DayTTL(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	nowMs := uint64(1_800_000_000_000)
	expiredMs := nowMs - FishHistoryTTLMs - 1000
	freshMs := nowMs - 60_000

	items := []proto.FishHistoryItem{
		{NoticeID: "fresh-1", Title: "Mejora reciente", BodyEs: "Listo", DeliveredMs: freshMs, Feedback: "pending"},
		{NoticeID: "expired-1", Title: "Mejora vieja", BodyEs: "Vieja", DeliveredMs: expiredMs, Feedback: "helpful"},
	}

	if err := SaveFishHistory(dir, items, nowMs); err != nil {
		t.Fatalf("SaveFishHistory: %v", err)
	}
	got := LoadFishHistory(dir, nowMs)
	if len(got) != 1 || got[0].NoticeID != "fresh-1" {
		t.Fatalf("expected only fresh-1 after 30-day TTL prune, got %+v", got)
	}
}
