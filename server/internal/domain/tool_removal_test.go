package domain_test

import (
	"testing"

	"odea/server/internal/domain"
)

func TestReinstalledRemovedTools(t *testing.T) {
	choices := []domain.InventoryChoice{
		{Kind: "tool", Key: "codex", State: "removed"},
		{Kind: "tool", Key: "claude", State: "excluded"},
		{Kind: "tool", Key: "gemini", State: "confirmed"},
		{Kind: "root", Key: "/home/dev", State: "removed"},
	}

	got := domain.ReinstalledRemovedTools(choices, []string{"claude-code", "codex"})
	if len(got) != 1 || got[0] != "codex" {
		t.Fatalf("ReinstalledRemovedTools() = %v, want [codex]", got)
	}

	aliasChoices := []domain.InventoryChoice{
		{Kind: "tool", Key: "claude-code", State: "removed"},
	}
	gotAlias := domain.ReinstalledRemovedTools(aliasChoices, []string{"claude"})
	if len(gotAlias) != 1 || gotAlias[0] != "claude-code" {
		t.Fatalf("ReinstalledRemovedTools(alias) = %v, want [claude-code]", gotAlias)
	}
}

func TestToolDecisionsIncludesRemoved(t *testing.T) {
	decisions := domain.ToolDecisionsOf([]domain.InventoryChoice{
		{Kind: "tool", Key: "codex", State: "removed"},
	})
	if st := decisions.StateOf("codex"); st != "removed" {
		t.Fatalf("StateOf(codex) = %q, want removed", st)
	}
	if !domain.IsToolRemoved("removed") {
		t.Fatal("IsToolRemoved(removed) = false, want true")
	}
	if !domain.IsToolAbsent([]byte(`{"state":"absent"}`)) {
		t.Fatal("IsToolAbsent = false, want true")
	}
	if domain.IsToolAbsent([]byte(`{"state":"removed"}`)) {
		t.Fatal("IsToolAbsent must stay distinct from removed")
	}
}
