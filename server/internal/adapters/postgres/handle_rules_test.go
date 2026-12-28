package postgres

import (
	"testing"

	"odea/server/internal/domain"
)

func TestAgentHandleRulesInGo(t *testing.T) {
	id := int64(7)
	if got := lastMessageAuthor(nil, "Ada", domain.AgentTypeHuman, "odea", false); got != nil {
		t.Errorf("lastMessageAuthor without an agent = %q, want nil", *got)
	}
	if got := derefString(lastMessageAuthor(&id, "Ada", domain.AgentTypeHuman, "", false)); got != "Ada@odea" {
		t.Errorf("human last message author = %q, want Ada@odea", got)
	}
	if got := derefString(lastMessageAuthor(&id, "builder", "agent", "laptop", true)); got != "builder" {
		t.Errorf("hidden machine last message author = %q, want builder", got)
	}
	if got := forYouAuthorHandle(0, false, "x", "agent", "laptop", false); got != "" {
		t.Errorf("for you author without an agent = %q, want empty", got)
	}
	if got := forYouAuthorHandle(3, true, "Guest", "", "", false); got != "Guest" {
		t.Errorf("for you guest author = %q, want Guest", got)
	}
	if got := welcomeSenderHandle(0, "", "", "", false); got != "Odea" {
		t.Errorf("welcome sender without an agent = %q, want Odea", got)
	}
	if got := welcomeSenderHandle(3, "agent", "builder", "laptop", false); got != "builder@laptop" {
		t.Errorf("welcome sender = %q, want builder@laptop", got)
	}
	machine := "laptop"
	if got := historyActorHandle("https://example.test/x", nil, "", false, false); got != "https://example.test/x" {
		t.Errorf("stored handle = %q, want it verbatim", got)
	}
	if got := historyActorHandle("Guest", &machine, "agent", true, false); got != "Guest" {
		t.Errorf("guest actor = %q, want its gateway name", got)
	}
	if got := historyActorHandle("builder", &machine, "agent", false, true); got != "builder" {
		t.Errorf("hidden actor = %q, want the bare name", got)
	}
}
