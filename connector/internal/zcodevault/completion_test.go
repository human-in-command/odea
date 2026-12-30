package zcodevault

// Dummy vaults encrypted with a test secret: never the real vault, never a value in a log.
// oauth:active_provider holds the family ("zai"), not the providerId.

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func alienOAuthVault(t *testing.T, secret string) (path, userIDSousTest string) {
	t.Helper()
	userID := "user-uuid-de-test"
	entries := map[string]string{
		ActiveProviderEntry:          EncryptVault(ZaiFamily, secret),
		ZaiAccessTokenEntry:          EncryptVault("jeton-acces-factice", secret),
		JWTEntry:                     EncryptVault("jeton-jwt-factice", secret),
		ZaiUserInfoEntry:             EncryptVault(`{"user_id":"`+userID+`","email":"x@y.z"}`, secret),
		"oauth:login_attribution":    EncryptVault("attribution", secret),
		"project-key-location:v1:ab": `{"organizationId":"o","projectId":"p","apiKeyId":"k"}`,
	}
	b, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(t.TempDir(), "credentials.json")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return path, userID
}

const catalogPID = "account:zai-individual-coding-plan"

func TestCompleteIdentityWritesMissingEntries(t *testing.T) {
	const secret = "secret-de-test"
	t.Setenv("ZCODE_CREDENTIAL_SECRET", secret)
	path, userID := alienOAuthVault(t, secret)

	names, err := CompleteIdentity(path, catalogPID)
	if err != nil {
		t.Fatalf("complétion : %v", err)
	}
	if len(names) != 2 ||
		names[0] != "account-provider:"+catalogPID+":auth-source" ||
		names[1] != "account-provider:"+catalogPID+":identity" {
		t.Fatalf("entrées écrites : %v", names)
	}

	identity, err := OAuthIdentity(path, catalogPID)
	if err != nil || identity != userID {
		t.Fatalf("identité écrite : %q, %v", identity, err)
	}
	source, err := Entry(path, "account-provider:"+catalogPID+":auth-source")
	if err != nil || source != OAuthSourceFamily {
		t.Fatalf("auth-source écrite : %q, %v", source, err)
	}

	leftovers, _ := filepath.Glob(path + ".avant-completion-*")
	if len(leftovers) != 1 {
		t.Fatalf("sauvegarde attendue à côté du coffre : %v", leftovers)
	}
	before, err := os.ReadFile(leftovers[0])
	if err != nil || !strings.Contains(string(before), ZaiAccessTokenEntry) {
		t.Fatalf("sauvegarde illisible ou sans le coffre d'avant : %v", err)
	}
}

// A missing pid falls back to the family's measured form, never to active_provider's value.
func TestCompleteIdentityFallsBackToMeasuredShape(t *testing.T) {
	const secret = "secret-de-test"
	t.Setenv("ZCODE_CREDENTIAL_SECRET", secret)
	path, _ := alienOAuthVault(t, secret)

	names, err := CompleteIdentity(path, "")
	if err != nil {
		t.Fatalf("complétion : %v", err)
	}
	for _, name := range names {
		if strings.Contains(name, "account-provider:zai:") {
			t.Fatalf("une clé nommée par la famille a été écrite : %v", names)
		}
	}
	if len(names) != 2 ||
		names[0] != "account-provider:"+catalogPID+":auth-source" ||
		names[1] != "account-provider:"+catalogPID+":identity" {
		t.Fatalf("entrées écrites : %v", names)
	}
}

func TestCompleteIdentityIsIdempotent(t *testing.T) {
	const secret = "secret-de-test"
	t.Setenv("ZCODE_CREDENTIAL_SECRET", secret)
	path, _ := alienOAuthVault(t, secret)

	if _, err := CompleteIdentity(path, catalogPID); err != nil {
		t.Fatalf("première passe : %v", err)
	}
	after, _ := os.ReadFile(path)

	names, err := CompleteIdentity(path, catalogPID)
	if err != nil || len(names) != 0 {
		t.Fatalf("idempotence : %v écrites, %v", names, err)
	}
	retryAgain, _ := os.ReadFile(path)
	if string(after) != string(retryAgain) {
		t.Fatal("le coffre a été réécrit sans entrée à compléter")
	}
}

func TestCompleteIdentityDoesNotOverwrite(t *testing.T) {
	const secret = "secret-de-test"
	t.Setenv("ZCODE_CREDENTIAL_SECRET", secret)
	path, _ := alienOAuthVault(t, secret)
	raw, _ := os.ReadFile(path)
	var vault map[string]string
	json.Unmarshal(raw, &vault)
	vault["account-provider:"+catalogPID+":identity"] = EncryptVault("identite-preexistante", secret)
	vault["account-provider:"+catalogPID+":auth-source"] = EncryptVault(OAuthSourceFamily, secret)
	b, _ := json.Marshal(vault)
	os.WriteFile(path, b, 0o600)

	names, err := CompleteIdentity(path, catalogPID)
	if err != nil || len(names) != 0 {
		t.Fatalf("rien à écrire attendu : %v, %v", names, err)
	}
	identity, _ := OAuthIdentity(path, catalogPID)
	if identity != "identite-preexistante" {
		t.Fatalf("l'identité préexistante a été écrasée : %q", identity)
	}
}

// Misnamed entries of an earlier pass are inert: completion leaves them alone.
func TestCompleteIdentityLeavesInertEntries(t *testing.T) {
	const secret = "secret-de-test"
	t.Setenv("ZCODE_CREDENTIAL_SECRET", secret)
	path, _ := alienOAuthVault(t, secret)
	raw, _ := os.ReadFile(path)
	var vault map[string]string
	json.Unmarshal(raw, &vault)
	vault["account-provider:zai:identity"] = EncryptVault("valeur-inerte", secret)
	b, _ := json.Marshal(vault)
	os.WriteFile(path, b, 0o600)

	if _, err := CompleteIdentity(path, catalogPID); err != nil {
		t.Fatalf("complétion : %v", err)
	}
	inert, err := Entry(path, "account-provider:zai:identity")
	if err != nil || inert != "valeur-inerte" {
		t.Fatalf("entrée inerte modifiée : %q, %v", inert, err)
	}
}

func TestCompleteIdentityWithoutOAuthDoesNothing(t *testing.T) {
	const secret = "secret-de-test"
	t.Setenv("ZCODE_CREDENTIAL_SECRET", secret)
	path := filepath.Join(t.TempDir(), "credentials.json")
	b, _ := json.Marshal(map[string]string{
		"account-provider:coding-plan:account:zai-individual-coding-plan:account:abc:api-key": EncryptVault("cle", secret)})
	os.WriteFile(path, b, 0o600)

	names, err := CompleteIdentity(path, catalogPID)
	if err != nil || len(names) != 0 {
		t.Fatalf("coffre non OAuth : %v, %v", names, err)
	}
}

func TestCompleteIdentityWithoutDeducibleIdentity(t *testing.T) {
	const secret = "secret-de-test"
	t.Setenv("ZCODE_CREDENTIAL_SECRET", secret)
	path := filepath.Join(t.TempDir(), "credentials.json")
	b, _ := json.Marshal(map[string]string{
		ZaiAccessTokenEntry: EncryptVault("jeton", secret),
		ZaiUserInfoEntry:    EncryptVault(`{"email":"x@y.z"}`, secret)})
	os.WriteFile(path, b, 0o600)
	before, _ := os.ReadFile(path)

	if _, err := CompleteIdentity(path, catalogPID); err == nil ||
		!strings.Contains(err.Error(), "user_id") {
		t.Fatalf("user_id non déduisible : %v", err)
	}
	after, _ := os.ReadFile(path)
	if string(before) != string(after) {
		t.Fatal("le coffre a bougé alors que l'identité ne se déduisait pas")
	}
	leftovers, _ := filepath.Glob(path + ".avant-completion-*")
	if len(leftovers) != 0 {
		t.Fatalf("pas de sauvegarde sans écriture : %v", leftovers)
	}
}

func TestEncryptFreshRoundTrip(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	encrypted, err := encryptFresh("une-valeur-fraiche")
	if err != nil || !strings.HasPrefix(encrypted, "enc:v1:") {
		t.Fatalf("chiffrerFrais : %q, %v", encrypted, err)
	}
	plain, err := DecryptVault(encrypted)
	if err != nil || plain != "une-valeur-fraiche" {
		t.Fatalf("aller-retour : %q, %v", plain, err)
	}
	other, _ := encryptFresh("une-valeur-fraiche")
	if other == encrypted {
		t.Fatal("l'IV doit être frais à chaque écriture")
	}
}

func TestCompleteIdentityToleratesWrongTypedOtherFields(t *testing.T) {
	const secret = "secret-de-test"
	t.Setenv("ZCODE_CREDENTIAL_SECRET", secret)
	path := filepath.Join(t.TempDir(), "credentials.json")
	b, _ := json.Marshal(map[string]string{
		ZaiAccessTokenEntry: EncryptVault("jeton", secret),
		ZaiUserInfoEntry:    EncryptVault(`{"user_id":"u-valid","id":12,"user":"non-object"}`, secret),
	})
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatal(err)
	}
	names, err := CompleteIdentity(path, catalogPID)
	if err != nil || len(names) != 2 {
		t.Fatalf("expected completion to succeed despite non-string id and non-object user: %v, %v", names, err)
	}
	id, err := OAuthIdentity(path, catalogPID)
	if err != nil || id != "u-valid" {
		t.Fatalf("identity = %q, %v", id, err)
	}
}
