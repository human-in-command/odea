package providers

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func writePrivateKeyFile(t *testing.T, dir, name, content string, perm os.FileMode) string {
	t.Helper()
	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, perm); err != nil {
			t.Fatal(err)
		}
	}
	return path
}

func TestGoogleAPIKeyFingerprintDeterministicAndNonSecret(t *testing.T) {
	t.Parallel()
	rawOne := "AIza" + "SyUnitTestKeyOne000000000000001"
	rawTwo := "AIza" + "SyUnitTestKeyTwo000000000000002"

	fpOneA := GoogleAPIKeyFingerprint(rawOne)
	fpOneB := GoogleAPIKeyFingerprint("  " + rawOne + "\n")
	fpTwo := GoogleAPIKeyFingerprint(rawTwo)

	if fpOneA == "" || fpOneA != fpOneB {
		t.Fatalf("fingerprint must be deterministic across whitespace: %q vs %q", fpOneA, fpOneB)
	}
	if !strings.HasPrefix(fpOneA, "google:api:") {
		t.Fatalf("unexpected fingerprint prefix: %q", fpOneA)
	}
	if fpOneA == fpTwo {
		t.Fatalf("distinct keys must produce distinct fingerprints: %q", fpOneA)
	}
	if strings.Contains(fpOneA, rawOne) || looksLikeRawAPIKey(fpOneA) {
		t.Fatalf("fingerprint must never contain or look like a raw key: %q", fpOneA)
	}
}

func TestGoogleAPIKeyDeclarationAndSecondKeyNoDrift(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rawOne := "AIza" + "SyUnitTestKeyFirst000000000001"
	rawTwo := "AIza" + "SyUnitTestKeySecond00000000002"
	keyFileOne := writePrivateKeyFile(t, dir, "google-1.key", rawOne+"\n", 0o600)
	keyFileTwo := writePrivateKeyFile(t, dir, "google-2.key", rawTwo+"\n", 0o400)

	provSingle := &Google{
		conf: &config.AccountConfig{KeyFile: keyFileOne, Label: "Google Primary"},
		home: dir,
	}
	accsSingle, err := provSingle.MachineAccounts()
	if err != nil || len(accsSingle) != 1 {
		t.Fatalf("single key accounts = %+v err=%v", accsSingle, err)
	}
	firstKeyID := provSingle.Identifier(accsSingle[0])
	if accsSingle[0].Type != string(apiv3.ToolAccountTypeAPI) ||
		accsSingle[0].Provider != "google" ||
		accsSingle[0].BillingTier != string(apiv3.BillingTierPaid) ||
		accsSingle[0].Label != "Google Primary" {
		t.Fatalf("unexpected api account metadata: %+v", accsSingle[0])
	}
	if len(accsSingle[0].Tools) != 3 || accsSingle[0].Tools[0] != "pi" || accsSingle[0].Tools[1] != "opencode" || accsSingle[0].Tools[2] != "dsh" {
		t.Fatalf("expected default tools [pi opencode dsh], got %v", accsSingle[0].Tools)
	}
	if cond := provSingle.ReadQuotasCondition(accsSingle[0]); cond == "" {
		t.Fatalf("expected non-empty ReadQuotasCondition for unmeasured API key")
	}
	if code := provSingle.ReadQuotasConditionCode(accsSingle[0]); code != apiv3.QuotaReadNoEndpoint {
		t.Fatalf("ReadQuotasConditionCode = %q, want %q", code, apiv3.QuotaReadNoEndpoint)
	}

	provDual := &Google{
		conf: &config.AccountConfig{
			KeyFile: keyFileOne,
			Label:   "Google Primary",
			KeyFiles: []*config.AccountConfig{
				{KeyFile: keyFileTwo, Label: "Google Secondary"},
			},
		},
		home: dir,
	}
	accsDual, err := provDual.MachineAccounts()
	if err != nil || len(accsDual) != 2 {
		t.Fatalf("dual key accounts = %+v err=%v", accsDual, err)
	}
	if gotFirst := provDual.Identifier(accsDual[0]); gotFirst != firstKeyID {
		t.Fatalf("adding second key drifted first key identity: %q vs %q", gotFirst, firstKeyID)
	}
	secondKeyID := provDual.Identifier(accsDual[1])
	if secondKeyID == "" || secondKeyID == firstKeyID {
		t.Fatalf("second key needs distinct fingerprint: %q vs %q", secondKeyID, firstKeyID)
	}

	secOne, err := provDual.ResolveAccountSecret(firstKeyID)
	if err != nil || secOne.Reveal() != rawOne {
		t.Fatalf("ResolveAccountSecret(first) failed: err=%v", err)
	}
	secTwo, err := provDual.ResolveAccountSecret(secondKeyID)
	if err != nil || secTwo.Reveal() != rawTwo {
		t.Fatalf("ResolveAccountSecret(second) failed: err=%v", err)
	}
}

func TestGoogleAPIKeyStrictPermissionsAndFailures(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	rawKey := "AIza" + "SyUnitTestKeyPerms000000000001"
	keyPath := writePrivateKeyFile(t, dir, "google.key", rawKey+"\n", 0o600)
	prov := &Google{
		conf: &config.AccountConfig{KeyFile: keyPath, Label: rawKey},
		home: dir,
	}

	accs, err := prov.MachineAccounts()
	if err != nil || len(accs) != 1 {
		t.Fatalf("initial accounts = %+v err=%v", accs, err)
	}
	if accs[0].Label != "Google API" || strings.Contains(accs[0].Label, rawKey) {
		t.Fatalf("raw key in configured label must be sanitized: %q", accs[0].Label)
	}
	accountKey := prov.Identifier(accs[0])

	if _, err := prov.ResolveAccountSecret(rawKey); err == nil {
		t.Fatal("ResolveAccountSecret must refuse raw API key as accountKey")
	}

	if runtime.GOOS != "windows" {
		if err := os.Chmod(keyPath, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := prov.ResolveAccountSecret(accountKey); err == nil {
			t.Fatal("expected refusal for 0644 permissions")
		} else {
			var secErr *contract.AccountSecretError
			if !errors.As(err, &secErr) || secErr.Code != contract.SecretUnsafePermissions {
				t.Fatalf("expected SecretUnsafePermissions, got %v", err)
			}
		}
		if code := prov.ReadQuotasConditionCode(accs[0]); code != apiv3.QuotaReadAuthFailed {
			t.Fatalf("ReadQuotasConditionCode on 0644 = %q, want auth_failed", code)
		}

		linkPath := filepath.Join(dir, "google-link.key")
		if err := os.Chmod(keyPath, 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(keyPath, linkPath); err != nil {
			t.Fatal(err)
		}
		linkProv := &Google{conf: &config.AccountConfig{KeyFile: linkPath}, home: dir}
		if _, err := linkProv.ResolveAccountSecret(accountKey); err == nil {
			t.Fatal("expected refusal for symlink key file")
		}
	}

	otherKey := "AIza" + "SyUnitTestKeyRotated0000000002"
	if err := os.WriteFile(keyPath, []byte(otherKey+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := prov.ResolveAccountSecret(accountKey); err == nil {
		t.Fatal("expected refusal when file key fingerprint no longer matches bound account")
	} else {
		var secErr *contract.AccountSecretError
		if !errors.As(err, &secErr) || secErr.Code != contract.SecretMismatch {
			t.Fatalf("expected SecretMismatch, got %v", err)
		}
	}

	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	if _, err := prov.ResolveAccountSecret(accountKey); err == nil {
		t.Fatal("expected refusal when key file is deleted")
	} else {
		var secErr *contract.AccountSecretError
		if !errors.As(err, &secErr) || secErr.Code != contract.SecretMissing {
			t.Fatalf("expected SecretMissing, got %v", err)
		}
	}
	if code := prov.ReadQuotasConditionCode(accs[0]); code != apiv3.QuotaReadAuthFailed {
		t.Fatalf("ReadQuotasConditionCode on deleted file = %q, want auth_failed", code)
	}
	if _, err := prov.ReadQuotas(accs[0]); err == nil {
		t.Fatal("ReadQuotas must return failure for API-key account")
	}
}

func TestGoogleAPIKeyStartupFailurePreservesCredentialsPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()

	missingPath := filepath.Join(dir, "never-created.key")
	missingProv := &Google{conf: &config.AccountConfig{KeyFile: missingPath}, home: dir}
	missingAccs, err := missingProv.MachineAccounts()
	if err != nil || len(missingAccs) != 1 {
		t.Fatalf("missing startup accounts = %+v err=%v", missingAccs, err)
	}
	if missingAccs[0].Conf.CredentialsPath != missingPath {
		t.Fatalf("CredentialsPath = %q, want %q", missingAccs[0].Conf.CredentialsPath, missingPath)
	}
	missingCond := missingProv.ReadQuotasCondition(missingAccs[0])
	if !strings.Contains(missingCond, "missing") || strings.Contains(missingCond, "not configured") {
		t.Fatalf("ReadQuotasCondition on missing startup key = %q, want missing reason", missingCond)
	}
	if code := missingProv.ReadQuotasConditionCode(missingAccs[0]); code != apiv3.QuotaReadAuthFailed {
		t.Fatalf("ReadQuotasConditionCode = %q, want auth_failed", code)
	}

	if runtime.GOOS != "windows" {
		rawKey := "AIza" + "SyUnitTestKeyStartFail00000001"
		unsafePath := writePrivateKeyFile(t, dir, "unsafe-start.key", rawKey+"\n", 0o644)
		unsafeProv := &Google{conf: &config.AccountConfig{KeyFile: unsafePath}, home: dir}
		unsafeAccs, err := unsafeProv.MachineAccounts()
		if err != nil || len(unsafeAccs) != 1 {
			t.Fatalf("unsafe startup accounts = %+v err=%v", unsafeAccs, err)
		}
		if unsafeAccs[0].Conf.CredentialsPath != unsafePath {
			t.Fatalf("CredentialsPath = %q, want %q", unsafeAccs[0].Conf.CredentialsPath, unsafePath)
		}
		unsafeCond := unsafeProv.ReadQuotasCondition(unsafeAccs[0])
		if strings.Contains(unsafeCond, "not configured") || !strings.Contains(strings.ToLower(unsafeCond), "permission") {
			t.Fatalf("ReadQuotasCondition on unsafe startup key = %q, want permission error", unsafeCond)
		}
		if code := unsafeProv.ReadQuotasConditionCode(unsafeAccs[0]); code != apiv3.QuotaReadAuthFailed {
			t.Fatalf("ReadQuotasConditionCode on unsafe startup key = %q, want auth_failed", code)
		}
	}
}
