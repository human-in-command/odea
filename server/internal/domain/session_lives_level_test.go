package domain

import (
	"testing"
	"time"
)

func TestResolveLifeEffortLevelsReadsEachEffortWithTheSessionModel(t *testing.T) {
	at := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	opus, sonnet := "claude-opus-5-5", "claude-sonnet-5-5"
	lives := []SessionLife{
		{Code: "opus", AgentType: "claude-code", Model: &opus, Efforts: []LifeEffort{
			{Effort: "medium", At: at}, {Effort: "low", At: at},
		}},
		{Code: "sonnet", AgentType: "claude-code", Model: &sonnet, Efforts: []LifeEffort{{Effort: "medium", At: at}}},
		{Code: "unknown", AgentType: "claude-code", Efforts: []LifeEffort{{Effort: "medium", At: at}}},
	}
	ResolveLifeEffortLevels(lives, nil, nil)
	if got := lives[0].Efforts[0].Level; got != "expert" {
		t.Fatalf("opus + medium = %q, want expert", got)
	}
	if got, want := lives[0].Efforts[1].Level, ResolveSessionLevel("claude-code", opus, "low", nil, nil); got != want {
		t.Fatalf("opus + low = %q, want %q", got, want)
	}
	if got := lives[1].Efforts[0].Level; got != "advanced" {
		t.Fatalf("sonnet + medium = %q, want advanced", got)
	}
	if got := lives[2].Efforts[0].Level; got != "" {
		t.Fatalf("a session with no model gets no level, got %q", got)
	}
}

func TestBuildSessionLivesKeepsToolAndModelOfTheSession(t *testing.T) {
	start := time.Date(2026, 12, 24, 8, 0, 0, 0, time.UTC)
	model := "claude-sonnet-5-5"
	lives := BuildSessionLives([]LifeSession{{ID: 1, Code: "a", StartedAt: start, AgentType: "claude-code", Model: &model}}, nil, nil, nil)
	if len(lives) != 1 || lives[0].AgentType != "claude-code" || lives[0].Model == nil || *lives[0].Model != model {
		t.Fatalf("tool and model not kept: %+v", lives)
	}
}
