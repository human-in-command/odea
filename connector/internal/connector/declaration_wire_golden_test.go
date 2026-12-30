package connector

import (
	"bytes"
	"encoding/json"
	"flag"
	"os"
	"testing"

	"odea/shared/apiv3"
)

var updateWireGolden = flag.Bool("update-wire-golden", false, "rewrite testdata/declaration-wire.json")

func wirePtr[T any](v T) *T { return &v }

func ordered[V any](pairs ...OrderedEntry[V]) *OrderedMap[V] {
	m := NewOrderedMap[V]()
	for _, p := range pairs {
		m.Set(p.Key, p.Value)
	}
	return m
}

// wireCapabilities returns a present, a missing and a missing_kinds object whose
// insertion order is not the alphabetical one.
func wireCapabilities() (*OrderedMap[PresentCapability], *OrderedMap[string], *OrderedMap[string]) {
	present := ordered(
		OrderedEntry[PresentCapability]{Key: "odea/session.wake.push", Value: PresentCapability{Via: "hook", Reliability: "official", Precision: "exact", Modes: []string{"b", "a"}}},
		OrderedEntry[PresentCapability]{Key: "odea/host.session.spawn", Value: PresentCapability{}},
	)
	missing := ordered(OrderedEntry[string]{Key: "odea/session.terminate", Value: "needs <tool> & more"}, OrderedEntry[string]{Key: "odea/account.quota.read", Value: "none"})
	kinds := ordered(OrderedEntry[string]{Key: "odea/session.terminate", Value: "unsupported"})
	return present, missing, kinds
}

func wireDeclaration() *DeclarationBodyPayload {
	present, missing, kinds := wireCapabilities()

	var account InstallationAccountPayload
	account.Provider, account.AccountKey, account.AccountLabel, account.AccountType = "p", "k", "l", "api"
	account.BillingTier, account.Status = "free", "ready"
	account.Models = []any{"bare", CatalogModelEntry{ID: "m", Label: "M", Default: true, Window: 10}}
	account.Available, account.Warm = wirePtr(true), wirePtr(false)
	account.MaxSlots, account.AvailableSlots = wirePtr(2), wirePtr(1)

	var full DeclarationInstallation
	full.Tool, full.Version, full.State = "t", wirePtr("1.0"), wirePtr("confirmed")
	full.Present, full.Missing, full.MissingKinds = present, missing, kinds
	full.Repositories = []DeclarationRepo{{Name: "n", Path: "/p", Source: "s", ToApprove: true}}
	full.Permission = "bypassPermissions"
	full.Models = account.Models
	full.Stale = []StaleDeclarationEntry{{Kind: "skill", Path: "/s", Repository: wirePtr("r"), Lines: []int{1}, Reasons: []string{"old"}}, {}}
	full.Gaps = []DeclarationGap{{Instruction: "i", Reading: "r", When: "w"}}
	full.Subscription, full.Provider = "sub", "p"
	full.Accounts = []InstallationAccountPayload{account, {}}
	full.MCP = &apiv3.InstallationMCP{}
	full.LaunchConsent = &apiv3.LaunchConsent{Kind: apiv3.LaunchConsentUnpromptedActions, State: apiv3.LaunchConsentRequired}
	full.AcceptedAccess = &[]apiv3.AcceptedAccess{{Provider: "p", AccessMode: apiv3.AccessModeAPIKey, Delivery: apiv3.KeyDeliveryPerProcessEnv}}
	full.TestedMinVersion, full.TestedMaxVersion, full.CompatStatus = wirePtr("1"), wirePtr("2"), apiv3.CompatStatus("supported")

	var bare DeclarationInstallation
	bare.Tool = "bare"

	return &DeclarationBodyPayload{
		Contract:  3,
		Connector: DeclarationConnectorInfo{Version: "9.9.9", Fingerprint: "abc"},
		Machine:   machineDecl(present, missing, kinds),
		Roots:     []string{"/r"},
		Inventory: &InventoryView{
			Tools:        []InventoryTool{{Tool: "t", State: "detected", Installed: true, Version: wirePtr("1"), SourceVersion: nil}},
			Roots:        []InventoryRoot{{Path: "/r", State: "confirmed"}},
			ToolAccounts: []InventoryAccount{{Provider: "p", Label: "l", State: "detected", StableIdentifier: true}},
		},
		Installations:          []DeclarationInstallation{full, bare},
		LocalAllowedGlobalMCPs: &[]string{},
	}
}

// TestDeclarationWireIsUnchanged pins, byte for byte, every payload the
// connector sends capabilities in.
func TestDeclarationWireIsUnchanged(t *testing.T) {
	present, missing, kinds := wireCapabilities()

	var account AccountItem
	account.Provider, account.ProviderLabel, account.Label, account.Type = "p", "P", "l", "api"
	account.Tools, account.Identifier, account.State, account.Contract = []string{"t"}, wirePtr("id"), "detected", 3
	account.Present, account.Missing = present, missing
	account.BillingTier, account.Deferred, account.Request = "free", true, true
	account.ErrorCode, account.MissingCodes = wirePtr("unmeasured"), &AccountMissingCodes{Quota: "unmeasured"}

	var session ItemView
	session.SessionID, session.Tool, session.Contract = wirePtr(int64(4)), "t", 3
	session.Present, session.Missing, session.MissingKinds = present, missing, kinds

	var got bytes.Buffer
	for _, body := range []any{
		wireDeclaration(),
		putToolAccountsBody{ToolAccounts: []AccountItem{account, {}}},
		[]*ItemView{&session, {}},
		machineDecl(NewOrderedMap[PresentCapability](), NewOrderedMap[string](), NewOrderedMap[string]()),
	} {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		got.Write(b)
		got.WriteByte('\n')
	}
	const golden = "testdata/declaration-wire.json"
	if *updateWireGolden {
		if err := os.WriteFile(golden, got.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Bytes(), want) {
		t.Fatalf("payload changed:\n got %s\nwant %s", got.Bytes(), want)
	}
}
