package domain

import (
	"encoding/json"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func keyInstallation(id int64, tool, provider, models string) Installation {
	return Installation{
		ID: id, MachineID: 1, Tool: tool,
		Capabilities: []byte(`{"accepted_access":[{"provider":"` + provider + `","access_mode":"api_key","delivery":"per_process_env"}]}`),
		Accounts:     []InstallationAccount{{InstallationID: id, ToolAccountID: 7, Provider: provider, Models: json.RawMessage(models)}},
	}
}

func keyAccount(provider string) ToolAccount {
	return ToolAccount{
		ID: 7, Provider: provider, Label: "Alice key", Type: AccountTypeAPI, BillingTier: BillingTierPaid,
		AccessMode: apiv3.AccessModeAPIKey, CredentialCustody: CredentialCustodyOdeaManaged,
	}
}

const claudeDeclared = `["anthropic/claude-haiku-5-5","anthropic/claude-sonnet-5-6","anthropic/claude-opus-5-6","opencode/claude-fable-5-2"]`

func chooseKey(t *testing.T, models []AvailableModel, accounts []ToolAccount, rank int) *ArbitrationChoice {
	t.Helper()
	arb := NewDefaultArbiter()
	arb.ManualOnly = ManualOnlyAccounts(accounts)
	arb.AccountTiers = BillingTiersOf(accounts)
	arb.PreferredTools = PreferredToolsOf(accounts)
	arb.Unknown = UnknownFillings(accounts, nil, time.Time{})
	return arb.Choose(models, nil, rank, nil)
}

func TestKeyServesTheLevelsOfItsProviderOnTheToolThatTakesIt(t *testing.T) {
	t.Parallel()
	accounts := []ToolAccount{keyAccount("anthropic")}
	insts := []Installation{keyInstallation(1, "pi", "anthropic", claudeDeclared)}
	models := WithKeyModels(nil, insts, accounts, nil, nil)
	for rank, want := range map[int][2]string{
		BasicRank:    {"anthropic/claude-haiku-5-5", "low"},
		StandardRank: {"anthropic/claude-haiku-5-5", "high"},
		AdvancedRank: {"anthropic/claude-sonnet-5-6", "medium"},
		ExpertRank:   {"anthropic/claude-opus-5-6", "high"},
	} {
		choice := chooseKey(t, models, accounts, rank)
		if choice == nil || choice.Model.Tool != "pi" || choice.Model.ID != want[0] || choice.Model.Effort != want[1] {
			t.Errorf("level %d = %+v, want pi %v", rank, choice, want)
		}
	}
	if choice := chooseKey(t, models, accounts, MaxRank); choice != nil {
		t.Errorf("a model declared under another prefix was borrowed: %+v", choice.Model)
	}
	accounts[0].ManualOnly = true
	if choice := chooseKey(t, models, accounts, AdvancedRank); choice != nil {
		t.Errorf("a key in Manual was picked: %+v", choice.Model)
	}
}

func TestKeyModelsNeedALinkedToolThatTakesTheKey(t *testing.T) {
	t.Parallel()
	accounts := []ToolAccount{keyAccount("anthropic")}
	refusing := Installation{ID: 2, Tool: "claude-code", Capabilities: []byte(`{"accepted_access":[]}`)}
	gridEntry := AvailableModel{ID: "claude-sonnet-5-6", Tool: "claude-code", Account: "anthropic", ToolAccountID: 7, Rank: AdvancedRank}
	if got := WithKeyModels([]AvailableModel{gridEntry}, []Installation{refusing}, accounts, nil, nil); len(got) != 0 {
		t.Fatalf("a tool that refuses the key keeps %+v", got)
	}
	unlinked := keyInstallation(1, "pi", "anthropic", claudeDeclared)
	unlinked.Accounts = nil
	if got := WithKeyModels(nil, []Installation{unlinked}, accounts, nil, nil); len(got) != 0 {
		t.Fatalf("an unlinked tool offers %+v", got)
	}
	login := ToolAccount{ID: 7, Provider: "anthropic", Type: AccountTypeSubscription, AccessMode: apiv3.AccessModeLogin}
	got := WithKeyModels([]AvailableModel{gridEntry}, []Installation{keyInstallation(1, "pi", "anthropic", claudeDeclared)}, []ToolAccount{login}, nil, nil)
	if len(got) != 1 || got[0].Tool != "claude-code" {
		t.Fatalf("a login subscription changed tool: %+v", got)
	}
}

func TestKeyModelsFollowThePreferredTool(t *testing.T) {
	t.Parallel()
	accounts := []ToolAccount{keyAccount("anthropic")}
	insts := []Installation{
		keyInstallation(1, "pi", "anthropic", claudeDeclared),
		keyInstallation(2, "opencode", "anthropic", claudeDeclared),
	}
	for _, tool := range []string{"pi", "opencode"} {
		accounts[0].PreferredTool = tool
		choice := chooseKey(t, WithKeyModels(nil, insts, accounts, nil, nil), accounts, AdvancedRank)
		if choice == nil || choice.Model.Tool != tool {
			t.Errorf("preferred %s gives %+v", tool, choice)
		}
	}
}

func TestKeyModelsInheritTheChoicesOfTheGridTool(t *testing.T) {
	t.Parallel()
	accounts := []ToolAccount{keyAccount("anthropic")}
	insts := []Installation{keyInstallation(1, "pi", "anthropic", claudeDeclared)}
	emptied := LevelModelChoice{Tool: "claude-code", Provider: "anthropic", LevelRank: AdvancedRank}
	if choice := chooseKey(t, WithKeyModels(nil, insts, accounts, []LevelModelChoice{emptied}, nil), accounts, AdvancedRank); choice != nil {
		t.Errorf("an emptied level still gives %+v", choice.Model)
	}
	moved := LevelModelChoice{Tool: "claude-code", Provider: "anthropic", LevelRank: AdvancedRank, ModelID: "claude-opus-5-6"}
	own := LevelModelChoice{Tool: "pi", Provider: "anthropic", LevelRank: AdvancedRank, ModelID: "claude-haiku-5-5-high"}
	for want, choices := range map[string][]LevelModelChoice{
		"anthropic/claude-opus-5-6":  {moved},
		"anthropic/claude-haiku-5-5": {moved, own},
	} {
		models := WithKeyModels(nil, insts, accounts, choices, nil)
		if choice := chooseKey(t, models, accounts, AdvancedRank); choice == nil || choice.Model.ID != want {
			t.Errorf("choices %+v give %+v, want %s", choices, choice, want)
		}
	}
	off := UserLevelOverride{Tool: "claude-code", Provider: "anthropic", ModelID: "claude-sonnet-5-6"}
	if choice := chooseKey(t, WithKeyModels(nil, insts, accounts, nil, []UserLevelOverride{off}), accounts, AdvancedRank); choice != nil {
		t.Errorf("a model set aside is borrowed: %+v", choice.Model)
	}
}

func TestKeyModelsTurnAnEffortSuffixIntoTheEffort(t *testing.T) {
	t.Parallel()
	accounts := []ToolAccount{keyAccount("google")}
	insts := []Installation{keyInstallation(1, "pi", "google", `["google/gemini-4-neon"]`)}
	choice := chooseKey(t, WithKeyModels(nil, insts, accounts, nil, nil), accounts, AdvancedRank)
	if choice == nil || choice.Model.ID != "google/gemini-4-neon" || choice.Model.Effort != "high" || choice.Model.LevelID() != "gemini-4-neon-high" {
		t.Fatalf("advanced = %+v", choice)
	}
	insts = []Installation{keyInstallation(1, "vibe", "google", `["google/gemini-4-neon"]`)}
	if got := WithKeyModels(nil, insts, accounts, nil, nil); len(got) != 0 {
		t.Fatalf("a tool that takes no effort offers %+v", got)
	}
}
