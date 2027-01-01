package providers

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/zcodevault"
)

const zaiResponse = `{"code":200,"success":true,"data":{"level":"max","limits":[
 {"type":"TOKENS_LIMIT","unit":3,"number":5,"usage":1000,"currentValue":250,"nextResetTime":1792500000000},
 {"type":"TOKENS_LIMIT","unit":6,"number":1,"usage":4000,"currentValue":1000,"nextResetTime":1792900000000},
 {"type":"TIME_LIMIT","unit":5,"number":1,"usage":10,"currentValue":1}]}}`

func TestZaiSnapshot(t *testing.T) {
	snap := ZaiSnapshot(200, []byte(zaiResponse))
	fen, fiab := ZaiWindows(snap)
	if len(fen) != 2 || fen[0].Window != "5h" || fen[0].Utilization != 25 || fen[1].Window != "week" ||
		fen[1].Utilization != 25 || fiab != "" {
		t.Fatalf("fenêtres : %+v (fiabilité %q)", fen, fiab)
	}
	if fen[0].ResetAt != "2026-10-20T12:40:00.000000Z" {
		t.Fatalf("remise : %q", fen[0].ResetAt)
	}
	silent := ZaiSnapshot(401, []byte(`{"code":401,"msg":"token expired"}`))
	if f, _ := ZaiWindows(silent); len(f) != 0 {
		t.Fatalf("une erreur ne rend aucune fenêtre : %+v", f)
	}
	if r := ZaiNoWindowReason(silent); r != "Z.ai: no measurement (API quota : HTTP 401 (token expired))" {
		t.Fatalf("raison : %q", r)
	}
	if r := ZaiNoWindowReason(ZaiSnapshot(502, []byte("<html>"))); !strings.Contains(r, "HTTP 502") {
		t.Fatalf("corps illisible : %q", r)
	}
}

func TestZaiQuotaWithoutPlanKeySaysAbsent(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	vault := filepath.Join(t.TempDir(), "credentials.json")
	b, _ := json.Marshal(map[string]string{
		"oauth:zai:access_token": zcodevault.EncryptVault("jeton-factice", "secret-de-test")})
	if err := os.WriteFile(vault, b, 0o600); err != nil {
		t.Fatal(err)
	}
	z := &Zai{zcodeCredentials: vault}
	_, err := z.ReadQuotas(contract.LocalAccount{})
	var e *contract.Failure
	if !errors.As(err, &e) || !strings.Contains(e.Reason, "no Z.ai plan key in vault") {
		t.Fatalf("raison attendue « aucune clé de plan », %v", err)
	}

	b, _ = json.Marshal(map[string]string{
		"account-provider:coding-plan:account:zai-individual-coding-plan:account:abc:api-key": "enc:v1:aa.bb.cc"})
	os.WriteFile(vault, b, 0o600)
	_, err = z.ReadQuotas(contract.LocalAccount{})
	if !errors.As(err, &e) || !strings.Contains(e.Reason, "unreadable plan key") ||
		strings.Contains(e.Reason, "no Z.ai plan key") {
		t.Fatalf("raison attendue « clé du plan illisible », %v", err)
	}
}

func TestZaiOAuthIdentifier(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	vault := filepath.Join(t.TempDir(), "credentials.json")
	b, _ := json.Marshal(map[string]string{
		"oauth:zai:access_token": zcodevault.EncryptVault("jeton", "secret-de-test"),
		"account-provider:account:zai-individual-coding-plan:identity": zcodevault.EncryptVault("identite", "secret-de-test")})
	if err := os.WriteFile(vault, b, 0o600); err != nil {
		t.Fatal(err)
	}
	z := &Zai{zcodeCredentials: vault}
	accounts, err := z.MachineAccounts()
	if err != nil || len(accounts) != 1 {
		t.Fatalf("compte : %v %v", accounts, err)
	}
	if id := z.Identifier(accounts[0]); id != "zai:zai-individual-coding-plan" {
		t.Fatalf("identifiant OAuth : %q", id)
	}
	b, _ = json.Marshal(map[string]string{
		"account-provider:account:zai-individual-coding-plan:identity": zcodevault.EncryptVault("a", "secret-de-test"),
		"account-provider:account:zai-team-coding-plan:identity":       zcodevault.EncryptVault("b", "secret-de-test")})
	os.WriteFile(vault, b, 0o600)
	if id := z.Identifier(contract.LocalAccount{Conf: contract.AccountConf{ZcodeCredentialsPath: vault}}); id != "" {
		t.Fatalf("deux identités : identifiant attendu vide, %q", id)
	}
}

func TestZaiSnapshotEdgeCases(t *testing.T) {
	// Legacy-typed, null or zero fields in one limit must not break valid sibling limits.
	raw := []byte(`{
		"code": 200,
		"success": false,
		"extra": "ignored",
		"data": {
			"level": null,
			"limits": [
				{"unit": 3, "number": 5, "usage": "1000", "currentValue": 250, "nextResetTime": 1792500000000},
				{"unit": 6, "number": 1, "usage": 4000, "currentValue": 0, "nextResetTime": null}
			]
		}
	}`)
	snap := ZaiSnapshot(200, raw)
	fen, fiab := ZaiWindows(snap)
	if len(fen) != 1 || fen[0].Window != "week" || fen[0].Utilization != 0 || fen[0].ResetAt != "" || fiab != "" {
		t.Fatalf("unexpected windows: %+v fiab=%q", fen, fiab)
	}
	if snap.Level != "" {
		t.Fatalf("expected empty level for null, got %q", snap.Level)
	}

	// success: true without a code is still accepted (200).
	raw2 := []byte(`{"code":0,"success":true,"data":{"limits":[{"unit":3,"number":5,"usage":100,"currentValue":50,"nextResetTime":"1792500000000"}]}}`)
	fen2, _ := ZaiWindows(ZaiSnapshot(200, raw2))
	if len(fen2) != 1 || fen2[0].Window != "5h" || fen2[0].Utilization != 50 || fen2[0].ResetAt != "" {
		t.Fatalf("unexpected windows for success=true: %+v", fen2)
	}
}
