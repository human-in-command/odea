package domain

import "testing"

func TestResolveSessionAccountAtCreation(t *testing.T) {
	t.Parallel()

	t.Run("binds single installation_accounts entry", func(t *testing.T) {
		instID, accID := ResolveSessionAccountAtCreation(Installation{
			ID: 12,
			Accounts: []InstallationAccount{
				{InstallationID: 12, ToolAccountID: 44},
				{InstallationID: 12, ToolAccountID: 44},
			},
		})
		if instID == nil || *instID != 12 || accID == nil || *accID != 44 {
			t.Fatalf("got (%v, %v), want (12, 44)", instID, accID)
		}
	})

	t.Run("falls back to legacy installation tool_account_id", func(t *testing.T) {
		legacy := int64(51)
		instID, accID := ResolveSessionAccountAtCreation(Installation{
			ID:            13,
			ToolAccountID: &legacy,
		})
		if instID == nil || *instID != 13 || accID == nil || *accID != 51 {
			t.Fatalf("got (%v, %v), want (13, 51)", instID, accID)
		}
	})

	t.Run("leaves account nil on multi-account installation", func(t *testing.T) {
		legacy := int64(44)
		instID, accID := ResolveSessionAccountAtCreation(Installation{
			ID:            14,
			ToolAccountID: &legacy,
			Accounts: []InstallationAccount{
				{InstallationID: 14, ToolAccountID: 44},
				{InstallationID: 14, ToolAccountID: 45},
			},
		})
		if instID == nil || *instID != 14 || accID != nil {
			t.Fatalf("got (%v, %v), want (14, nil)", instID, accID)
		}
	})

	t.Run("leaves account nil when installation has no account", func(t *testing.T) {
		instID, accID := ResolveSessionAccountAtCreation(Installation{ID: 15})
		if instID == nil || *instID != 15 || accID != nil {
			t.Fatalf("got (%v, %v), want (15, nil)", instID, accID)
		}
	})

	t.Run("returns nil pair when installation is missing", func(t *testing.T) {
		instID, accID := ResolveSessionAccountAtCreation(Installation{})
		if instID != nil || accID != nil {
			t.Fatalf("got (%v, %v), want (nil, nil)", instID, accID)
		}
	})
}

func TestResolveSessionAccountFromInstallation(t *testing.T) {
	t.Parallel()

	multiAccounts := []InstallationAccount{
		{ToolAccountID: 10, Models: []byte(`["opencode/muse-ember-1.1-free"]`)},
		{ToolAccountID: 20, Models: []byte(`[{"id":"openrouter/openrouter/free"},{"id":"openrouter/shared-free"}]`)},
		{ToolAccountID: 21, Models: []byte(`[{"id":"openrouter/shared-free"}]`)},
		{ToolAccountID: 30, Models: []byte(`["ep0/qwen4-35b-a3b"]`)},
	}

	t.Run("binds unambiguous exact model match case-insensitively", func(t *testing.T) {
		got := ResolveSessionAccountFromInstallation("OpenRouter/OpenRouter/Free", multiAccounts, nil)
		if got == nil || *got != 20 {
			t.Fatalf("got %v, want 20", got)
		}
		gotLocal := ResolveSessionAccountFromInstallation("ep0/qwen4-35b-a3b", multiAccounts, nil)
		if gotLocal == nil || *gotLocal != 30 {
			t.Fatalf("got %v, want 30", gotLocal)
		}
	})

	t.Run("leaves nil when multiple accounts declare the model", func(t *testing.T) {
		got := ResolveSessionAccountFromInstallation("openrouter/shared-free", multiAccounts, nil)
		if got != nil {
			t.Fatalf("got %v, want nil on ambiguous match", *got)
		}
	})

	t.Run("binds single account when model is unlisted", func(t *testing.T) {
		single := []InstallationAccount{{ToolAccountID: 77, Models: []byte(`["claude-opus-5-5"]`)}}
		got := ResolveSessionAccountFromInstallation("claude-sonnet-5-5", single, nil)
		if got == nil || *got != 77 {
			t.Fatalf("got %v, want 77", got)
		}
		legacy := int64(88)
		gotLegacy := ResolveSessionAccountFromInstallation("claude-sonnet-5-5", nil, &legacy)
		if gotLegacy == nil || *gotLegacy != 88 {
			t.Fatalf("got %v, want 88", gotLegacy)
		}
	})

	t.Run("leaves nil for unlisted model on multi-account installation", func(t *testing.T) {
		got := ResolveSessionAccountFromInstallation("kilo/z-ai/glm-5.3:free", multiAccounts, nil)
		if got != nil {
			t.Fatalf("got %v, want nil", *got)
		}
	})

	t.Run("leaves nil for blank auto and default models", func(t *testing.T) {
		single := []InstallationAccount{{ToolAccountID: 77}}
		for _, m := range []string{"", "  ", "auto", "AUTO", "default"} {
			if got := ResolveSessionAccountFromInstallation(m, single, nil); got != nil {
				t.Fatalf("model %q: got %v, want nil", m, *got)
			}
		}
	})
}
