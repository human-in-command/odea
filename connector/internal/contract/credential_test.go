package contract

import (
	"testing"

	"odea/shared/apiv3"
)

func TestJudgeCredential(t *testing.T) {
	for name, tc := range map[string]struct {
		status int
		cause  string
		want   CredentialVerdict
	}{
		"key refused":            {401, "toolx: HTTP 401", CredentialVerdict{Refused: true, Certain: true}},
		"key refused in words":   {400, "toolx: API key not valid", CredentialVerdict{Refused: true, Certain: true}},
		"bare 403":               {403, "toolx: input flagged", CredentialVerdict{Refused: true}},
		"403 on a usage limit":   {403, "toolx: usage limit reached", CredentialVerdict{}},
		"no credit left":         {402, "toolx: insufficient credits", CredentialVerdict{Exhausted: true, Certain: true}},
		"rate limit":             {429, "toolx: too many requests", CredentialVerdict{}},
		"provider unavailable":   {503, "toolx: service unavailable", CredentialVerdict{}},
		"network":                {0, "toolx: connection reset", CredentialVerdict{}},
		"model withdrawn by 401": {401, "model_not_found", CredentialVerdict{}},
	} {
		if got := JudgeCredential(tc.status, tc.cause); got != tc.want {
			t.Errorf("%s = %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestAccountAccessSaysWhoPays(t *testing.T) {
	managed := AccountAccess{AccountType: "subscription", CredentialCustody: apiv3.CredentialCustodyOdeaManaged, Payer: apiv3.AllowancePayerFree}
	if !managed.HoldsAPIKey() || !managed.FreeOnly() {
		t.Errorf("free managed key: holds %v, free only %v", managed.HoldsAPIKey(), managed.FreeOnly())
	}
	managed.Payer = apiv3.AllowancePayerPaid
	if managed.FreeOnly() {
		t.Error("a paid managed key is held to the free models")
	}
	if local := (AccountAccess{AccountType: "api"}); local.OdeaManaged() || !local.HoldsAPIKey() || local.FreeOnly() {
		t.Errorf("local key = %+v", local)
	}
	if plan := (AccountAccess{AccountType: "subscription"}); plan.HoldsAPIKey() || !plan.FreeOnly() {
		t.Errorf("plan = %+v", plan)
	}
}
