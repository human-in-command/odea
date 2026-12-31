package apiv3

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestCredentialLeaseListsAreClosed(t *testing.T) {
	for _, purpose := range AllCredentialLeasePurposes() {
		if !purpose.Valid() {
			t.Errorf("purpose %q is not valid", purpose)
		}
	}
	for _, status := range AllCredentialProbeStatuses() {
		if !status.Valid() {
			t.Errorf("status %q is not valid", status)
		}
	}
	if CredentialLeasePurpose("").Valid() || CredentialLeasePurpose("read").Valid() || CredentialProbeStatus("ok").Valid() {
		t.Error("a value outside the list is accepted")
	}
	if !slices.Contains(MachineActionTypes(), ActionAccountCredentialProbe) {
		t.Error("no connector claims the probe")
	}
}

func TestNothingStoredOrConfiguredCarriesAKey(t *testing.T) {
	for name, record := range map[string]any{
		"probe parameters": CredentialProbeParameters{},
		"spawn parameters": SpawnParameters{AccessMode: AccessModeAPIKey, CredentialCustody: CredentialCustodyOdeaManaged, Payer: AllowancePayerPaid},
		"managed account":  ManagedAccount{},
		"probe result":     CredentialProbeResult{},
	} {
		raw, err := json.Marshal(record)
		if err != nil {
			t.Fatal(err)
		}
		for _, field := range []string{`"credential":`, `"api_key":`, `"secret":`} {
			if strings.Contains(string(raw), field) {
				t.Errorf("%s has a field %s", name, field)
			}
		}
	}
}
