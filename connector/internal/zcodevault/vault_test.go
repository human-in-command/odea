package zcodevault

// Dummy vectors only: never the real vault in a test.

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVaultRoundTrip(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	vector := EncryptVault("ma-cle-api-factice-49c", "secret-de-test")
	if !strings.HasPrefix(vector, "enc:v1:") {
		t.Fatalf("le vecteur factice devrait porter le préfixe enc:v1 : %q", vector)
	}
	plain, err := DecryptVault(vector)
	if err != nil {
		t.Fatalf("déchiffrement du vecteur factice : %v", err)
	}
	if plain != "ma-cle-api-factice-49c" {
		t.Fatalf("texte clair inattendu (longueur %d)", len(plain))
	}
}

func TestVaultPlainValueIntact(t *testing.T) {
	v, err := DecryptVault("pas-chiffre")
	if err != nil || v != "pas-chiffre" {
		t.Fatalf("une valeur non chiffrée doit revenir telle quelle : %q, %v", v, err)
	}
}

func TestVaultWrongSecret(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	vector := EncryptVault("secret-authentique", "un-autre-secret")
	if _, err := DecryptVault(vector); err == nil {
		t.Fatal("un mauvais secret doit échouer, pas rendre un texte")
	}
}

func TestVaultInvalidFormat(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	if _, err := DecryptVault("enc:v1:pastropde.pointilles"); err == nil {
		t.Fatal("un enc:v1 malformé doit être refusé")
	}
}

// Node's fallback uses os.platform(): "win32" on Windows, not "windows".
func TestNodePlatform(t *testing.T) {
	for goos, expected := range map[string]string{
		"windows": "win32", "linux": "linux", "darwin": "darwin",
	} {
		if p := nodePlatform(goos); p != expected {
			t.Errorf("plateformeNode(%s) : %q, attendu %q", goos, p, expected)
		}
	}
}

func TestVaultWindowsFallback(t *testing.T) {
	secret := "zcode-credential-fallback:win32:C:\\Users\\emma:emma"
	vector := EncryptVault("cle-du-plan", secret)
	t.Setenv("ZCODE_CREDENTIAL_SECRET", secret)
	plain, err := DecryptVault(vector)
	if err != nil || plain != "cle-du-plan" {
		t.Fatalf("déchiffrement au repli win32 : %q, %v", plain, err)
	}
}

func TestBareName(t *testing.T) {
	for _, cases := range []struct{ entry, expected string }{
		{`demo\emma`, "emma"},
		{"emma", "emma"},
		{`DOM\nom\compose`, "compose"},
	} {
		if had := bareName(cases.entry); had != cases.expected {
			t.Errorf("nomSeul(%q) : %q, attendu %q", cases.entry, had, cases.expected)
		}
	}
}

func fakeOAuthVault(t *testing.T, secret string) string {
	t.Helper()
	entries := map[string]string{
		"oauth:active_provider":  EncryptVault("account:zai-individual-coding-plan", secret),
		"oauth:zai:access_token": EncryptVault("jeton-acces-factice", secret),
		"zcodejwttoken":          EncryptVault("jeton-jwt-factice", secret),
		"oauth:zai:user_info":    EncryptVault(`{"id":1,"email":"x@y.z"}`, secret),
		"account-provider:account:zai-individual-coding-plan:identity": EncryptVault("identite-factice", secret),
		"project-key-location:v1:abc":                                  `{"organizationId":"o","projectId":"p","apiKeyId":"k"}`,
	}
	b, err := json.Marshal(entries)
	if err != nil {
		t.Fatalf("coffre factice : %v", err)
	}
	path := filepath.Join(t.TempDir(), "credentials.json")
	if err := os.WriteFile(path, b, 0o600); err != nil {
		t.Fatalf("coffre factice : %v", err)
	}
	return path
}

func TestOAuthEntry(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	path := fakeOAuthVault(t, "secret-de-test")
	if v, err := Entry(path, ZaiAccessTokenEntry); err != nil || v != "jeton-acces-factice" {
		t.Fatalf("access_token : %q, %v", v, err)
	}
	if v, err := Entry(path, JWTEntry); err != nil || v != "jeton-jwt-factice" {
		t.Fatalf("zcodejwttoken : %q, %v", v, err)
	}
	if v, err := Entry(path, "project-key-location:v1:abc"); err != nil || !strings.HasPrefix(v, "{") {
		t.Fatalf("valeur en clair : %q, %v", v, err)
	}
	if _, err := Entry(path, "oauth:zai:refresh_token"); !errors.Is(err, ErrNoEntry) {
		t.Fatalf("entrée absente : attendu ErrEntreeAbsente, %v", err)
	}
	if _, err := Entry(path+"-absent", ZaiAccessTokenEntry); err == nil || errors.Is(err, ErrNoEntry) {
		t.Fatalf("coffre absent : autre erreur qu'ErrEntreeAbsente attendue, %v", err)
	}
}

func TestOAuthIdentity(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	path := fakeOAuthVault(t, "secret-de-test")
	for _, pid := range []string{"account:zai-individual-coding-plan", "zai-individual-coding-plan"} {
		v, err := OAuthIdentity(path, pid)
		if err != nil || v != "identite-factice" {
			t.Fatalf("identité pour %q : %q, %v", pid, v, err)
		}
	}
	if _, err := OAuthIdentity(path, "account:autre-fournisseur"); !errors.Is(err, ErrNoEntry) {
		t.Fatalf("identité absente : attendu ErrEntreeAbsente, %v", err)
	}
}

func TestNoAccountKeyOnOAuthVault(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	path := fakeOAuthVault(t, "secret-de-test")
	if _, err := AccountKey(path); !errors.Is(err, ErrNoPlanKey) {
		t.Fatalf("attendu ErrClePlanAbsente, %v", err)
	}
}

func TestVaultNames(t *testing.T) {
	t.Setenv("ZCODE_CREDENTIAL_SECRET", "secret-de-test")
	path := fakeOAuthVault(t, "secret-de-test")
	names, err := Names(path)
	if err != nil {
		t.Fatalf("noms : %v", err)
	}
	seen := map[string]bool{}
	for _, n := range names {
		seen[n] = true
	}
	for _, expected := range []string{ZaiAccessTokenEntry, "account-provider:account:zai-individual-coding-plan:identity"} {
		if !seen[expected] {
			t.Fatalf("%s absent des noms du coffre", expected)
		}
	}
}
