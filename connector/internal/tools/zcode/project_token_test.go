package zcode

// Test of the project token exchange: a FAKE Z.ai server that follows the protocol
// measured in zcode.cjs 0.17.0 — login, getCustomerInfo (loginToken WITHOUT
// Bearer), api_keys, access_tokens. No real secret, no outgoing network call.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/zcodevault"
)

func TestAccountScope(t *testing.T) {
	// the exact writing of JSON.stringify([pid, type, identity, access_token]),
	// hashed: the hash of the literal string must equal our computation.
	expected := tokenFingerprint(`["account:zai-individual-coding-plan","zai","une-identite","un-acces"]`)
	if had := accountScope("account:zai-individual-coding-plan", "zai", "une-identite", "un-acces"); had != expected {
		t.Fatalf("accountScope : %q, attendu %q", had, expected)
	}
	// 64 hex, the form of the engine schema
	if len(expected) != 64 {
		t.Fatalf("accountScope : %d caractères, 64 attendus", len(expected))
	}
}

func TestVaultAccountAuthenticationPlanKey(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	path := filepath.Join(t.TempDir(), "credentials.json")
	b, _ := json.Marshal(map[string]string{
		"account-provider:coding-plan:account:zai-individual-coding-plan:account:405a:api-key": zcodevault.EncryptVault("cle-plan-factice", "secret-de-test")})
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	auth, err := vaultAccountAuthentication(path, "https://injoignable.test", authRequestParams{})
	if err != nil || auth.APIKey != "cle-plan-factice" || auth.APIKeyID != "" || auth.AccountScope != "" {
		t.Fatalf("clé de plan : %+v %v", auth, err)
	}
}

func TestVaultAccountAuthenticationEmpty(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	path := filepath.Join(t.TempDir(), "credentials.json")
	if err := os.WriteFile(path, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := vaultAccountAuthentication(path, "https://injoignable.test", authRequestParams{
		ProviderID: "account:zai-individual-coding-plan"})
	if !errors.Is(err, zcodevault.ErrNoPlanKey) || !errors.Is(err, zcodevault.ErrNoEntry) {
		t.Fatalf("coffre vide : les deux absences doivent se voir, %v", err)
	}
	if !strings.Contains(err.Error(), "no Z.ai plan key or OAuth entry") {
		t.Fatalf("message distinct attendu, %v", err)
	}
}

func TestProjectTokenExchangeToleratesWrongTypedUnrelatedFields(t *testing.T) {
	loc, err := parseCustomerInfo([]byte(`{"organizations":[
		{"organizationId":123,"organizationName":456,"projects":[]},
		{"organizationId":"org-1","organizationName":"默认机构","projects":[
			{"projectId":99,"projectName":77},
			{"projectId":"proj-1","projectName":"默认项目"}
		]}
	]}`))
	if err != nil || loc.Organization != "org-1" || loc.Project != "proj-1" {
		t.Fatalf("parseCustomerInfo = %+v, %v", loc, err)
	}

	keyID, found, err := findProjectAPIKey([]byte(`[
		{"name":123,"apiKey":456},
		{"name":"zcode-api-key","apiKey":"key-1"}
	]`))
	if err != nil || !found || keyID != "key-1" {
		t.Fatalf("findProjectAPIKey = %q, %v, %v", keyID, found, err)
	}

	tok, err := parseAccessToken([]byte(`{"enable":true,"accessToken":"tok-1","expiresIn":"not-a-number","expiresAt":null}`))
	if err != nil || tok.Token != "tok-1" {
		t.Fatalf("parseAccessToken = %+v, %v", tok, err)
	}

	locNull, err := parseCustomerInfo([]byte(`{"organizations":[
		null,
		{"organizationId":"org-2","organizationName":"other","projects":[
			null,
			{"projectId":"proj-2","projectName":"other"}
		]}
	]}`))
	if err != nil || locNull.Organization != "org-2" || locNull.Project != "proj-2" {
		t.Fatalf("parseCustomerInfo null entries = %+v, %v", locNull, err)
	}

	tokNullEnable, err := parseAccessToken([]byte(`{"enable":null,"accessToken":"tok-2"}`))
	if err != nil || tokNullEnable.Token != "tok-2" {
		t.Fatalf("parseAccessToken enable=null = %+v, %v", tokNullEnable, err)
	}
}
