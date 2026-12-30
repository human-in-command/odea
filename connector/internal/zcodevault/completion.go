package zcodevault

// Completes the OAuth vault: the desktop app's sign-in (3.16.3) writes the
// `oauth:zai:*` entries but not `account-provider:<pid>:identity`, which
// engine 0.17.0 needs to judge a provider entitled (measured on Windows).

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"
)

// Shared with the zcode tool package.
const (
	ZaiFamily      = "zai"
	BigmodelFamily = "bigmodel"

	bigmodelAccessTokenEntry = "oauth:bigmodel:access_token"
	bigmodelUserInfoEntry    = "oauth:bigmodel:user_info"
)

// CompleteIdentity completes the vault at path for an OAuth account. The pid must
// be the catalogue's: the engine reads only account-provider:<providerId>:identity,
// and oauth:active_provider holds a family, never a pid.
func CompleteIdentity(path, providerID string) ([]string, error) {
	vault, err := readVault(path)
	if err != nil {
		return nil, err
	}
	family, err := oauthFamily(vault)
	if err != nil {
		if errors.Is(err, ErrNoEntry) {
			return nil, nil // vault of another form (plan key): nothing to complete
		}
		return nil, err
	}
	pid := strings.TrimSpace(providerID)
	if pid == "" {
		pid = "account:zai-individual-coding-plan"
		if family == BigmodelFamily {
			pid = "account:bigmodel-coding-plan"
		}
	}
	identityName := "account-provider:" + pid + ":identity"
	sourceName := "account-provider:" + pid + ":auth-source"
	toWrite := map[string]string{}
	if _, exists := vault[identityName]; !exists {
		identity, err := identityFromUserInfo(vault, family)
		if err != nil {
			return nil, err
		}
		toWrite[identityName] = identity
	}
	if v, exists := vault[sourceName]; !exists || strings.TrimSpace(v) == "" {
		toWrite[sourceName] = OAuthSourceFamily
	}
	if len(toWrite) == 0 {
		return nil, nil
	}
	// Safety copy before the first write; its name's second keeps a rerun from overwriting it.
	backup := path + ".avant-completion-" + time.Now().Format("20060102T150405")
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(backup, raw, 0o600); err != nil {
		return nil, fmt.Errorf("backup before completion: %w", err)
	}
	for name, plain := range toWrite {
		encrypted, err := encryptFresh(plain)
		if err != nil {
			return nil, err
		}
		vault[name] = encrypted
	}
	b, err := json.Marshal(vault)
	if err != nil {
		return nil, err
	}
	// Write through a temp file and rename: a crash leaves no truncated vault.
	temporary := path + ".completion-" + fmt.Sprintf("%d", os.Getpid())
	if err := os.WriteFile(temporary, b, 0o600); err != nil {
		return nil, err
	}
	if err := os.Rename(temporary, path); err != nil {
		os.Remove(temporary)
		return nil, err
	}
	names := make([]string, 0, len(toWrite))
	for name := range toWrite {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

const OAuthSourceFamily = "oauth"

// oauthFamily picks the family of the OAuth account; active_provider only decides
// when both are present, and holds a family, never a pid.
func oauthFamily(vault map[string]string) (string, error) {
	_, zai := vault[ZaiAccessTokenEntry]
	_, bigmodel := vault[bigmodelAccessTokenEntry]
	if !zai && !bigmodel {
		return "", ErrNoEntry
	}
	if zai && bigmodel {
		if v, ok := vault[ActiveProviderEntry]; ok {
			if plain, err := DecryptVault(v); err == nil &&
				strings.TrimSpace(plain) == BigmodelFamily {
				return BigmodelFamily, nil
			}
		}
	}
	if bigmodel && !zai {
		return BigmodelFamily, nil
	}
	return ZaiFamily, nil
}

type userInfoPayload struct {
	UserID json.RawMessage `json:"user_id"`
	ID     json.RawMessage `json:"id"`
	User   json.RawMessage `json:"user"`
}

func rawJSONString(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	return ""
}

// user_id is the value the app writes in the identity entry at sign-in.
func identityFromUserInfo(vault map[string]string, family string) (string, error) {
	name := ZaiUserInfoEntry
	if family == BigmodelFamily {
		name = bigmodelUserInfoEntry
	}
	v, ok := vault[name]
	if !ok {
		return "", fmt.Errorf("%w: %s (account identity is derived from it)", ErrNoEntry, name)
	}
	plain, err := DecryptVault(v)
	if err != nil {
		return "", fmt.Errorf("unreadable user_info: %w", err)
	}
	var payload userInfoPayload
	if json.Unmarshal([]byte(plain), &payload) != nil {
		return "", errors.New("user_info: unreadable JSON")
	}
	var nested struct {
		UserID json.RawMessage `json:"user_id"`
	}
	if len(payload.User) > 0 {
		_ = json.Unmarshal(payload.User, &nested)
	}
	for _, candidate := range []json.RawMessage{payload.UserID, nested.UserID, payload.ID} {
		if trimmed := rawJSONString(candidate); trimmed != "" {
			return trimmed, nil
		}
	}
	return "", errors.New("user_info: missing user_id (identity not derived)")
}

// Random IV: the machine only writes the vault here; EncryptVault is the test vector.
func encryptFresh(plain string) (string, error) {
	key := sha256.Sum256([]byte(vaultSecret()))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	iv := make([]byte, gcm.NonceSize())
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	sealed := gcm.Seal(nil, iv, []byte(plain), nil)
	n := len(sealed) - gcm.Overhead()
	b64 := base64.RawURLEncoding.EncodeToString
	return "enc:v1:" + b64(iv) + "." + b64(sealed[n:]) + "." + b64(sealed[:n]), nil
}
