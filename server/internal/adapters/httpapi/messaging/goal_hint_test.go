package messaging

import (
	"strings"
	"testing"
)

func TestDetectVolatileGoalHint(t *testing.T) {
	volatileCases := []struct {
		name string
		goal string
	}{
		{"multiple ticket IDs comma", "ABC-12, ABC-13, ABC-14, ABC-15 — next batch"},
		{"multiple ticket IDs slash", "PROJ-101 / PROJ-102 / PROJ-103 / PROJ-104"},
		{"commit SHA sequence", "Merged a1b2c3d and 9f8e7d6 into main"},
		{"single commit SHA with context", "Deploy commit 4c8f1a2 to staging"},
		{"status log EN in progress", "In progress: auth refactor"},
		{"status log EN done and next", "Done: login; next: billing"},
		{"status log EN wip", "WIP: migrating sessions table"},
		{"status log EN currently working", "Currently working on cache invalidation"},
		{"status log EN status eta", "Status: green, ETA: Friday"},
		{"status log FR en cours", "En cours : refonte du connecteur"},
		{"status log FR a venir", "Fait : lot 1, à venir : lot 2"},
		{"status log FR termine", "Terminé : schéma SQL ; suivantes : tests"},
		{"multiple ISO dates", "2026-12-01 design, 2026-12-08 review, 2026-12-15 release"},
		{"multiple numeric dates", "01/12 proto, 08/12 review, 15/12 prod"},
		{"status checklist emojis", "✅ Auth shipped, ⏳ Billing next"},
	}

	for _, tc := range volatileCases {
		t.Run("volatile/"+tc.name, func(t *testing.T) {
			hint := DetectVolatileGoalHint(tc.goal)
			if hint == "" {
				t.Errorf("DetectVolatileGoalHint(%q) = empty, want non-empty hint", tc.goal)
			}
			if !strings.Contains(strings.ToLower(hint), "compass") {
				t.Errorf("hint should explain stable compass concept, got %q", hint)
			}
		})
	}

	cleanCases := []struct {
		name string
		goal string
	}{
		{"empty", ""},
		{"simple deliverable", "Implement login flow"},
		{"simple bug fix", "Fix OAuth timeout"},
		{"single ticket ref", "Fix PROJ-42 OAuth timeout"},
		{"targeted 2-ticket batch", "Deliver PROJ-101 and PROJ-102"},
		{"targeted 3-ticket batch", "Deliver PROJ-101, PROJ-102 and PROJ-103"},
		{"dated event with 2 dates", "Demo 09/12 with check on 08/12"},
		{"ongoing durable scope", "Ongoing architecture and maintenance of the billing API"},
		{"domain word upcoming", "Fix upcoming event reminder bug"},
		{"quarterly deliverable", "Deliver user onboarding flow for Q2"},
		{"collaborative scope", "Co-design the plugin API and review protocol proposals"},
		{"reliability scope", "Keep the database schema and migration tooling reliable"},
		{"single hex-like word", "Refactor the facade layer for cleaner adapters"},
	}

	for _, tc := range cleanCases {
		t.Run("clean/"+tc.name, func(t *testing.T) {
			if hint := DetectVolatileGoalHint(tc.goal); hint != "" {
				t.Errorf("DetectVolatileGoalHint(%q) = %q, want empty (no false positive)", tc.goal, hint)
			}
		})
	}
}
