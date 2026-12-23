package orchestration

import (
	"testing"

	"odea/server/internal/domain"
)

func TestPossibleRefusalAccountsOfAMachine(t *testing.T) {
	orphanID := int64(10)
	primaryID := int64(20)
	secondaryID := int64(30)
	otherProvID := int64(40)

	accounts := []domain.ToolAccount{
		{ID: orphanID, Provider: "xai", Key: "xai:legacy"},
		{ID: primaryID, Provider: "xai", Key: "xai:active"},
		{ID: secondaryID, Provider: "xai", Key: "xai:secondary"},
		{ID: otherProvID, Provider: "anthropic", Key: "anthropic:active"},
	}

	t.Run("prefers installation matching tool via ToolAccountID", func(t *testing.T) {
		insts := []domain.Installation{
			{ID: 1, Tool: "opencode", ToolAccountID: &secondaryID},
			{ID: 2, Tool: "grok", ToolAccountID: &primaryID},
		}
		got := domain.PossibleRefusalAccounts("xai", "grok", insts, accounts)
		if len(got) != 1 || got[0].ID != primaryID {
			t.Fatalf("got %+v, want account %d alone", got, primaryID)
		}
	})

	t.Run("matches installation_accounts when ToolAccountID is nil or another provider", func(t *testing.T) {
		insts := []domain.Installation{
			{
				ID:            1,
				Tool:          "opencode",
				ToolAccountID: &otherProvID,
				Accounts: []domain.InstallationAccount{
					{InstallationID: 1, ToolAccountID: primaryID},
				},
			},
		}
		got := domain.PossibleRefusalAccounts("xai", "opencode", insts, accounts)
		if len(got) != 1 || got[0].ID != primaryID {
			t.Fatalf("got %+v, want account %d alone", got, primaryID)
		}
	})

	t.Run("falls back to any installation on machine for provider when tool is empty", func(t *testing.T) {
		insts := []domain.Installation{
			{ID: 1, Tool: "claude-code", ToolAccountID: &otherProvID},
			{ID: 2, Tool: "grok", ToolAccountID: &primaryID},
		}
		got := domain.PossibleRefusalAccounts("xai", "", insts, accounts)
		if len(got) != 1 || got[0].ID != primaryID {
			t.Fatalf("got %+v, want account %d alone", got, primaryID)
		}
	})

	t.Run("returns false when no installation matches provider", func(t *testing.T) {
		insts := []domain.Installation{
			{ID: 1, Tool: "claude-code", ToolAccountID: &otherProvID},
		}
		if got := domain.PossibleRefusalAccounts("xai", "grok", insts, accounts); len(got) != 0 {
			t.Fatalf("expected no match, got %+v", got)
		}
	})
}
