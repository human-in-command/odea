package ui

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func TestHistoryLivesCarryTheLevelOfEachEffort(t *testing.T) {
	at := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	out := historyLivesOf([]domain.SessionLife{{Code: "a", StartedAt: at, Efforts: []domain.LifeEffort{
		{At: at, Effort: "medium", Level: "expert"}, {At: at, Effort: "low"},
	}}})
	efforts := out.Sessions[0].Efforts
	if efforts[0].Level != "expert" || efforts[1].Level != "" {
		t.Fatalf("levels = %q, %q; want expert and none", efforts[0].Level, efforts[1].Level)
	}
	raw, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), `"level"`) != 1 {
		t.Fatalf("the level is written only when resolved: %s", raw)
	}
}
