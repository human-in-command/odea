package domain

import (
	"slices"
	"testing"
	"time"

	"odea/shared/apiv3"
)

func TestDeriveAccessMode(t *testing.T) {
	for _, tc := range []struct {
		provider, accType, key string
		want                   AccessMode
	}{
		{"local", AccountTypeLocal, "local:1", AccessModeLocal},
		{"anthropic", AccountTypeAPI, "anthropic:api:0011", AccessModeAPIKey},
		{"anthropic", AccountTypeSubscription, "anthropic:org:acc", AccessModeLogin},
		{"xai", AccountTypeSubscription, "xai:user:12", AccessModeLogin},
		{"xai", AccountTypeSubscription, "xai:key:12", AccessModeAPIKey},
		{"mistral", AccountTypeSubscription, "mistral:key:12", AccessModeAPIKey},
		{"openrouter", AccountTypeSubscription, "openrouter:default", AccessModeAPIKey},
		{"opencode", AccountTypeSubscription, "opencode:default", AccessModeKeyless},
		{"kilo", AccountTypeSubscription, "kilo:free", AccessModeKeyless},
		{"kilo", AccountTypeSubscription, "kilo:default", AccessModeAPIKey},
		{"unlisted", AccountTypeSubscription, "x:1", AccessModeLogin},
	} {
		if got := DeriveAccessMode(ToolAccount{Provider: tc.provider, Type: tc.accType, Key: tc.key}); got != tc.want {
			t.Errorf("%s %s %s = %s, want %s", tc.provider, tc.accType, tc.key, got, tc.want)
		}
	}
}

func TestWithSubscriptionAccessKeepsWhatIsStored(t *testing.T) {
	derived := WithSubscriptionAccess(ToolAccount{Provider: "anthropic", Type: AccountTypeAPI})
	if derived.CredentialCustody != CredentialCustodyExternalTool || derived.CredentialState != CredentialStateUnverified {
		t.Errorf("external key = %s/%s", derived.CredentialCustody, derived.CredentialState)
	}
	keyless := WithSubscriptionAccess(ToolAccount{Provider: "opencode", Type: AccountTypeSubscription, Key: "opencode:default"})
	if keyless.CredentialCustody != CredentialCustodyNone || keyless.CredentialState != CredentialStateAbsent {
		t.Errorf("keyless = %s/%s", keyless.CredentialCustody, keyless.CredentialState)
	}
	stored := WithSubscriptionAccess(managedAccount(CredentialStateValid))
	if stored.CredentialCustody != CredentialCustodyOdeaManaged || stored.CredentialState != CredentialStateValid {
		t.Errorf("stored = %s/%s", stored.CredentialCustody, stored.CredentialState)
	}
}

func TestOfferRestrictionFollowsWhoPays(t *testing.T) {
	catalog := ActiveModelCatalog()
	const paidModel, freeModel = "openrouter/anthropic/claude-sonnet-5-5", "openrouter/openrouter/free"
	for _, tc := range []struct {
		model string
		payer AllowancePayer
		mode  AccessMode
		want  bool
	}{
		{paidModel, AllowancePayerFree, AccessModeAPIKey, false},
		{paidModel, "", AccessModeAPIKey, false},
		{paidModel, AllowancePayerPaid, AccessModeAPIKey, true},
		{paidModel, AllowancePayerPaid, AccessModeKeyless, false},
		{freeModel, AllowancePayerFree, AccessModeAPIKey, true},
		{freeModel, AllowancePayerPaid, AccessModeAPIKey, true},
	} {
		if got := catalog.OfferModelAllowed("openrouter", tc.model, tc.payer, tc.mode); got != tc.want {
			t.Errorf("%s, payer %q, %s = %v, want %v", tc.model, tc.payer, tc.mode, got, tc.want)
		}
	}
}

func TestCatalogModelsForAnAccount(t *testing.T) {
	models := ActiveModelCatalog().CatalogModelsForAccount("opencode", managedAccount(CredentialStateValid))
	if len(models) == 0 || !slices.IsSorted(models) {
		t.Fatalf("models = %v, want the provider's sorted models", models)
	}
	for _, model := range models {
		if modelProviderPrefix(model) != "anthropic" {
			t.Errorf("%s is not named as the tool names it", model)
		}
	}
	if none := ActiveModelCatalog().CatalogModelsForAccount("opencode", ToolAccount{Provider: "unlisted"}); len(none) != 0 {
		t.Errorf("unknown provider = %v", none)
	}
}

func managedAccount(state CredentialState) ToolAccount {
	return ToolAccount{
		ID: 7, Provider: "anthropic", Label: "Work key", Type: AccountTypeAPI, BillingTier: BillingTierPaid,
		AccessMode: AccessModeAPIKey, CredentialCustody: CredentialCustodyOdeaManaged, CredentialState: state,
	}
}

const (
	injectsAnthropic = `{"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"per_process_env"}]}`
	refusesAPIKeys   = `{"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"unsupported_shared_daemon"}]}`
	takesNothing     = `{"accepted_access":[]}`
)

func linkedInstallation(caps string) Installation {
	return Installation{Tool: "opencode", Capabilities: []byte(caps), Accounts: []InstallationAccount{{ToolAccountID: 7}}}
}

func TestEffectiveMachineAccountAccess(t *testing.T) {
	external := managedAccount("")
	external.CredentialCustody = CredentialCustodyExternalTool
	conflict := &MachineAccountAccess{State: AccessStateReady, LocalConflict: true, LocalConflictSource: AccessSourceEnvVar}
	refused := ObservedMachineAccountAccess(external, apiv3.QuotaReadAuthFailed, time.Time{})
	for _, tc := range []struct {
		name   string
		facts  MachineAccessFacts
		state  AccessState
		reason AccessReasonCode
	}{
		{"managed and injectable", MachineAccessFacts{Account: managedAccount(CredentialStateValid), MachineAllowed: true, MachineOnline: true, Installations: []Installation{linkedInstallation(injectsAnthropic)}}, AccessStateReady, ""},
		{"managed, no tool takes the key", MachineAccessFacts{Account: managedAccount(CredentialStateValid), MachineAllowed: true, MachineOnline: true, Installations: []Installation{linkedInstallation(refusesAPIKeys)}}, AccessStateMissing, AccessReasonNoInjectableTool},
		{"managed, another credential wins", MachineAccessFacts{Account: managedAccount(CredentialStateValid), MachineAllowed: true, MachineOnline: true, Installations: []Installation{linkedInstallation(injectsAnthropic)}, Observed: conflict}, AccessStateRefused, AccessReasonLocalCredentialConflict},
		{"managed, key missing before offline", MachineAccessFacts{Account: managedAccount(CredentialStateAbsent), MachineAllowed: true}, AccessStateMissing, AccessReasonCredentialMissing},
		{"managed, key refused", MachineAccessFacts{Account: managedAccount(CredentialStateRevokedByProvider), MachineAllowed: true, MachineOnline: true}, AccessStateRefused, AccessReasonKeyRefusedByProvider},
		{"managed, credit used up", MachineAccessFacts{Account: managedAccount(CredentialStateExhausted), MachineAllowed: true, MachineOnline: true}, AccessStateExhausted, AccessReasonCreditExhausted},
		{"machine not allowed", MachineAccessFacts{Account: external, MachineOnline: true}, AccessStateMissing, AccessReasonMachineNotAllowed},
		{"machine offline", MachineAccessFacts{Account: external, MachineAllowed: true}, AccessStateOffline, AccessReasonMachineOffline},
		{"external, observed", MachineAccessFacts{Account: external, MachineAllowed: true, MachineOnline: true, Observed: &refused}, AccessStateRefused, AccessReasonKeyRefusedByProvider},
		{"external, linked and never observed", MachineAccessFacts{Account: external, MachineAllowed: true, MachineOnline: true, Installations: []Installation{linkedInstallation(`{}`)}}, AccessStateReady, ""},
		{"external, nothing known", MachineAccessFacts{Account: external, MachineAllowed: true, MachineOnline: true}, AccessStateUnknown, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := EffectiveMachineAccountAccess(tc.facts)
			if got.State != tc.state || got.ReasonCode != tc.reason {
				t.Fatalf("got %s/%s, want %s/%s", got.State, got.ReasonCode, tc.state, tc.reason)
			}
		})
	}
}

func TestLocalAccountAccessFollowsItsServer(t *testing.T) {
	yes, no, free, full := true, false, 1, 0
	account := ToolAccount{ID: 7, Provider: "local", Type: AccountTypeLocal}
	for _, tc := range []struct {
		name  string
		link  InstallationAccount
		state AccessState
	}{
		{"free slot", InstallationAccount{ToolAccountID: 7, Available: &yes, MaxSlots: &free, AvailableSlots: &free}, AccessStateReady},
		{"no free slot", InstallationAccount{ToolAccountID: 7, Available: &yes, MaxSlots: &free, AvailableSlots: &full}, AccessStateExhausted},
		{"no answer", InstallationAccount{ToolAccountID: 7, Available: &no}, AccessStateOffline},
		{"never measured", InstallationAccount{ToolAccountID: 7}, AccessStateUnknown},
	} {
		got := EffectiveMachineAccountAccess(MachineAccessFacts{
			Account: account, MachineAllowed: true, MachineOnline: true,
			Installations: []Installation{{Tool: "opencode", Accounts: []InstallationAccount{tc.link}}},
		})
		if got.State != tc.state {
			t.Errorf("%s = %s/%s, want %s", tc.name, got.State, got.ReasonCode, tc.state)
		}
	}
}

func TestAFailedQuotaReadingDoesNotLoseALogin(t *testing.T) {
	login := ToolAccount{Provider: "anthropic", Type: AccountTypeSubscription, Key: "anthropic:org:acc"}
	got := ObservedMachineAccountAccess(login, apiv3.QuotaReadAuthFailed, time.Time{})
	if got.State != AccessStateUnknown || got.ReasonCode != AccessReasonProbeTransientError || got.Source != AccessSourceToolCredentials {
		t.Errorf("login = %+v", got)
	}
	limited := ObservedMachineAccountAccess(managedAccount(""), apiv3.QuotaReadRateLimited, time.Time{})
	if limited.State != AccessStateExhausted || limited.ReasonCode != AccessReasonCreditExhausted {
		t.Errorf("API key = %+v", limited)
	}
	if ready := ObservedMachineAccountAccess(login, "", time.Time{}); ready.State != AccessStateReady || ready.Detail != "" {
		t.Errorf("no error = %+v", ready)
	}
}
