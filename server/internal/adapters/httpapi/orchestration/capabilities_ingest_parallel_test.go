package orchestration

import (
	"encoding/json"
	"testing"

	"odea/shared/apiv3"
)

func TestWithParallelAccountsKeepsTheDeclaration(t *testing.T) {
	present := map[string]json.RawMessage{"present": json.RawMessage(`{}`)}
	yes, no := true, false

	got, err := withParallelAccounts(present, &yes)
	if err != nil {
		t.Fatal(err)
	}
	if string(got["parallel_accounts"]) != "true" {
		t.Fatalf("declared true stored as %s", got["parallel_accounts"])
	}
	if _, ok := got["present"]; !ok {
		t.Fatal("the other capabilities must be kept")
	}

	got, err = withParallelAccounts(present, &no)
	if err != nil {
		t.Fatal(err)
	}
	if string(got["parallel_accounts"]) != "false" {
		t.Fatalf("declared false stored as %s", got["parallel_accounts"])
	}

	// A connector that does not send the fact adds nothing: the server reads it as unknown.
	got, err = withParallelAccounts(present, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := got["parallel_accounts"]; ok {
		t.Fatal("an absent declaration must not invent a value")
	}
}

func TestWithAcceptedAccessKeepsTheClosedLists(t *testing.T) {
	known := apiv3.AcceptedAccess{Provider: "anthropic", AccessMode: apiv3.AccessModeAPIKey, Delivery: apiv3.KeyDeliveryPerProcessEnv}
	for name, tc := range map[string]struct {
		declared *[]apiv3.AcceptedAccess
		want     string
	}{
		"not declared":  {nil, ""},
		"none":          {&[]apiv3.AcceptedAccess{}, "[]"},
		"unknown value": {&[]apiv3.AcceptedAccess{known, {Provider: "anthropic", AccessMode: "other", Delivery: known.Delivery}}, `[{"provider":"anthropic","access_mode":"api_key","delivery":"per_process_env"}]`},
	} {
		got, err := withAcceptedAccess(nil, tc.declared)
		if err != nil || string(got["accepted_access"]) != tc.want {
			t.Errorf("%s = %s, %v, want %s", name, got["accepted_access"], err, tc.want)
		}
	}
}
