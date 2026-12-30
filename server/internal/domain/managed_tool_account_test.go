package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/shared/apiv3"
)

const sampleAPIKey = "test-key-0123456789"

func mustAPIKey(t *testing.T, raw string) APIKey {
	t.Helper()
	key, ref := NewAPIKey(raw)
	if ref != nil {
		t.Fatalf("NewAPIKey: %v", ref)
	}
	return key
}

func TestAPIKeyIsNeverPrinted(t *testing.T) {
	t.Parallel()
	key := mustAPIKey(t, "  "+sampleAPIKey+"\n")
	if key.Reveal() != sampleAPIKey {
		t.Fatal("the key must be kept, trimmed")
	}
	var logged bytes.Buffer
	slog.New(slog.NewTextHandler(&logged, nil)).Info("stored", slog.Any("key", key), slog.Any("holder", struct{ Key APIKey }{key}))
	encoded, err := json.Marshal(struct{ Key APIKey }{key})
	if err != nil {
		t.Fatal(err)
	}
	printed := fmt.Sprintf("%v %+v %#v %s %q %+v", key, key, key, key, key, struct{ inner APIKey }{key})
	for name, text := range map[string]string{"log": logged.String(), "json": string(encoded), "fmt": printed} {
		if strings.Contains(text, sampleAPIKey) {
			t.Errorf("%s shows the key: %s", name, text)
		}
	}
}

func TestAPIKeyRefusalsNeverQuoteTheKey(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"", "   ", "short", "test key with spaces", "test-key-\x00-control", "test-clé-accent", strings.Repeat("k", maxAPIKeyBytes+1)} {
		_, ref := NewAPIKey(raw)
		if ref == nil {
			t.Errorf("%.20q accepted", raw)
			continue
		}
		if trimmed := strings.TrimSpace(raw); trimmed != "" && strings.Contains(ref.Why+ref.WhatToDo+ref.Error(), trimmed) {
			t.Errorf("the refusal quotes the key: %v", ref)
		}
	}
}

func TestSealToolAccountCredentialIsBoundToItsAccount(t *testing.T) {
	t.Parallel()
	ring, err := NewSecretKeyRingFromHex("v1", strings.Repeat("a1", 32))
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := SealToolAccountCredential(ring, 3, 7, mustAPIKey(t, sampleAPIKey))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed.Envelope.Ciphertext, []byte(sampleAPIKey)) || strings.Contains(sampleAPIKey, sealed.Fingerprint) {
		t.Fatal("the sealed form shows the key")
	}
	open := func(ownerID, accountID int64) (string, error) {
		aad, err := ToolAccountCredentialAAD(ownerID, accountID)
		if err != nil {
			t.Fatal(err)
		}
		plain, err := OpenSecret(ring, aad, sealed.Envelope)
		return string(plain), err
	}
	if plain, err := open(3, 7); err != nil || plain != sampleAPIKey {
		t.Fatalf("open = %q, %v", plain, err)
	}
	for _, other := range [][2]int64{{4, 7}, {3, 8}} {
		if _, err := open(other[0], other[1]); err == nil {
			t.Errorf("owner %d account %d opens the key of another account", other[0], other[1])
		}
	}
	again, err := SealToolAccountCredential(ring, 3, 7, mustAPIKey(t, sampleAPIKey))
	if err != nil || again.Fingerprint != sealed.Fingerprint {
		t.Errorf("same key, fingerprints %q and %q, %v", sealed.Fingerprint, again.Fingerprint, err)
	}
	rotated, err := SealToolAccountCredential(ring, 3, 7, mustAPIKey(t, sampleAPIKey+"-next"))
	if err != nil || rotated.Fingerprint == sealed.Fingerprint {
		t.Errorf("another key keeps the fingerprint %q, %v", rotated.Fingerprint, err)
	}
	if _, err := ToolAccountCredentialAAD(0, 7); err == nil {
		t.Error("a credential without an owner is accepted")
	}
}

func TestCredentialKeyMustLast(t *testing.T) {
	t.Parallel()
	if ref := CheckCredentialKeyLasts(ContentKeyLasting); ref != nil {
		t.Fatalf("lasting key refused: %v", ref)
	}
	for _, state := range []ContentKeyState{ContentKeyEphemeral, ""} {
		ref := CheckCredentialKeyLasts(state)
		if ref == nil || ref.HTTPStatus() != statusConflict || ref.Code != apiv3.CodeLastingSecretKeyRequired || ref.WhatToDo == "" {
			t.Errorf("state %q = %v, want a 409", state, ref)
		}
	}
}

func TestNewManagedToolAccount(t *testing.T) {
	t.Parallel()
	key := mustAPIKey(t, sampleAPIKey)
	acc, ref := NewManagedToolAccount(3, " Anthropic ", " Work key ", "00ff", key)
	if ref != nil {
		t.Fatal(ref)
	}
	if acc.Provider != "anthropic" || acc.Label != "Work key" || acc.Type != AccountTypeAPI || acc.Key != "anthropic:odea:00ff" ||
		!acc.ManualOnly || acc.AccessMode != AccessModeAPIKey || acc.CredentialCustody != CredentialCustodyOdeaManaged {
		t.Fatalf("account = %+v", acc)
	}
	for name, input := range map[string][2]string{
		"unknown provider":    {"nobody", "Work"},
		"login-only provider": {"cursor", "Work"},
		"no name":             {"anthropic", "  "},
		"name too long":       {"anthropic", strings.Repeat("n", maxManagedAccountLabelRunes+1)},
		"key in the name":     {"anthropic", "mine " + sampleAPIKey},
	} {
		_, ref := NewManagedToolAccount(3, input[0], input[1], "00ff", key)
		if ref == nil {
			t.Errorf("%s accepted", name)
		} else if strings.Contains(ref.Error()+ref.Why, sampleAPIKey) {
			t.Errorf("%s: the refusal quotes the key", name)
		}
	}
}

func TestManagedCredentialGuards(t *testing.T) {
	t.Parallel()
	external := ToolAccount{Type: AccountTypeAPI, AccessMode: AccessModeAPIKey, CredentialCustody: CredentialCustodyExternalTool}
	managed := ToolAccount{Type: AccountTypeAPI, AccessMode: AccessModeAPIKey, CredentialCustody: CredentialCustodyOdeaManaged, CredentialState: CredentialStateUnverified}
	removed := managed
	removed.CredentialState = CredentialStateAbsent
	login := ToolAccount{Type: AccountTypeSubscription, AccessMode: AccessModeLogin}
	for name, step := range map[string]struct {
		refusal *Refusal
		refused bool
	}{
		"entrust an external key":  {CheckCredentialEntrusted(external), false},
		"replace a managed key":    {CheckCredentialEntrusted(managed), false},
		"entrust a login":          {CheckCredentialEntrusted(login), true},
		"remove a managed key":     {CheckCredentialRemovable(managed), false},
		"remove an external key":   {CheckCredentialRemovable(external), true},
		"attach a managed account": {CheckManagedAccountMerge(managed), true},
		"attach once removed":      {CheckManagedAccountMerge(removed), false},
		"attach an external one":   {CheckManagedAccountMerge(external), false},
	} {
		if (step.refusal != nil) != step.refused {
			t.Errorf("%s = %v, want refused %v", name, step.refusal, step.refused)
		}
	}
}

func TestMachineAllowedForAccount(t *testing.T) {
	t.Parallel()
	acc := ToolAccount{ID: 7, Key: "anthropic:odea:00ff"}
	early := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	choice := func(kind, key, state string, after time.Duration) InventoryChoice {
		return InventoryChoice{Kind: kind, Key: key, State: state, DecidedAt: early.Add(after)}
	}
	for name, step := range map[string]struct {
		declaration string
		choices     []InventoryChoice
		allowed     bool
	}{
		"nothing said":                      {"", nil, true},
		"excluded by the declaration":       {`{"state":"excluded"}`, nil, false},
		"excluded by the owner":             {"", []InventoryChoice{choice("tool_account", acc.Key, "excluded", 0)}, false},
		"excluded under the former kind":    {"", []InventoryChoice{choice("compte", "7", "exclu", 0)}, false},
		"excluded under the declared key":   {`{"key":"other"}`, []InventoryChoice{choice("tool_account", "other", "excluded", 0)}, false},
		"allowed again since":               {`{"state":"excluded"}`, []InventoryChoice{choice("tool_account", acc.Key, "confirmed", 0)}, true},
		"the latest decision wins":          {"", []InventoryChoice{choice("tool_account", acc.Key, "excluded", time.Hour), choice("tool_account", "7", "confirmed", 0)}, false},
		"another account excluded":          {"", []InventoryChoice{choice("tool_account", "8", "excluded", 0)}, true},
		"a tool of the same name, excluded": {"", []InventoryChoice{choice("tool", acc.Key, "excluded", 0)}, true},
	} {
		if got := MachineAllowedForAccount(acc, []byte(step.declaration), step.choices); got != step.allowed {
			t.Errorf("%s = %v, want %v", name, got, step.allowed)
		}
	}
}

func TestManagedAccountInstallations(t *testing.T) {
	t.Parallel()
	const takesKey = `{"accepted_access":[{"provider":"anthropic","access_mode":"api_key","delivery":"per_process_env"}]}`
	const ownLogin = `{"accepted_access":[{"provider":"anthropic","access_mode":"login","delivery":"tool_managed"},{"provider":"anthropic","access_mode":"api_key","delivery":"unsupported_shared_daemon"}]}`
	installations := []Installation{
		{ID: 1, MachineID: 10, MachineName: "alpha", Capabilities: []byte(takesKey)},
		{ID: 2, MachineID: 10, MachineName: "alpha", Capabilities: []byte(ownLogin)},
		{ID: 3, MachineID: 20, MachineName: "beta", Capabilities: []byte(takesKey)},
		{ID: 4, MachineID: 30, MachineName: "gamma"},
	}
	acc := ToolAccount{
		ID: 7, Provider: "anthropic", Type: AccountTypeAPI, Key: "anthropic:odea:00ff", AccessMode: AccessModeAPIKey,
		CredentialCustody: CredentialCustodyOdeaManaged, CredentialState: CredentialStateUnverified,
	}
	excluded := map[int64][]InventoryChoice{20: {{Kind: "tool_account", Key: acc.Key, State: "excluded"}}}
	if got := ManagedAccountInstallations(acc, installations, nil); !slices.Equal(got, []int64{1, 3}) {
		t.Errorf("every machine by default = %v", got)
	}
	if got := ManagedAccountInstallations(acc, installations, excluded); !slices.Equal(got, []int64{1}) {
		t.Errorf("one machine excluded = %v", got)
	}
	absent, external := acc, acc
	absent.CredentialState = CredentialStateAbsent
	external.CredentialCustody = CredentialCustodyExternalTool
	for name, other := range map[string]ToolAccount{"no key": absent, "external key": external} {
		if got := ManagedAccountInstallations(other, installations, nil); len(got) != 0 {
			t.Errorf("%s = %v, want none", name, got)
		}
	}
}

func TestManagedAccountIgnoresTheMachineOwnKey(t *testing.T) {
	t.Parallel()
	acc := ToolAccount{
		ID: 7, Provider: "anthropic", Type: AccountTypeAPI, CredentialCustody: CredentialCustodyOdeaManaged,
		Capabilities: []byte(`{"machines":{"alpha":{"state":"confirmed","error_code":"auth_failed"}}}`),
	}
	if ref := CheckExplicitAccountLaunch(acc, "alpha", "opencode", "m", nil, time.Time{}); ref != nil {
		t.Errorf("managed = %v, want the reading of the former local key ignored", ref)
	}
	acc.CredentialCustody = CredentialCustodyExternalTool
	if ref := CheckExplicitAccountLaunch(acc, "alpha", "opencode", "m", nil, time.Time{}); ref == nil {
		t.Error("an external key refused on the machine must stay refused")
	}
}
