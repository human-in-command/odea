package zcodevault

// Ported from the Python quota reader so the machine answers the engine's
// requestProviderRuntimeHeaders callback without Python. The key is never
// written or logged; it is derived again at each callback.

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/user"
	"runtime"
	"sort"
	"strings"
)

// ErrNoPlanKey tells an OAuth vault (the normal state) from a decryption failure.
var ErrNoPlanKey = errors.New("no Z.ai plan key in vault")

// AccountKey decrypts the plan key in memory only; OAuth vaults give ErrNoPlanKey.
func AccountKey(path string) (string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	var vault map[string]string
	if err := json.Unmarshal(raw, &vault); err != nil {
		return "", err
	}
	keys := []string{}
	for k := range vault {
		if strings.HasPrefix(k, "account-provider:coding-plan:account:zai-") && strings.HasSuffix(k, ":api-key") {
			keys = append(keys, k)
		}
	}
	if len(keys) == 0 {
		return "", ErrNoPlanKey
	}
	sort.Strings(keys)
	return DecryptVault(vault[keys[0]])
}

const (
	ActiveProviderEntry = "oauth:active_provider"
	ZaiAccessTokenEntry = "oauth:zai:access_token"
	ZaiUserInfoEntry    = "oauth:zai:user_info"
	JWTEntry            = "zcodejwttoken"
)

func Entry(path, name string) (string, error) {
	vault, err := readVault(path)
	if err != nil {
		return "", err
	}
	v, ok := vault[name]
	if !ok {
		return "", fmt.Errorf("%w : %s", ErrNoEntry, name)
	}
	return DecryptVault(v)
}

var ErrNoEntry = errors.New("entry not found in vault")

// Names reads no values: presence tests decrypt nothing.
func Names(path string) ([]string, error) {
	vault, err := readVault(path)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(vault))
	for k := range vault {
		names = append(names, k)
	}
	sort.Strings(names)
	return names, nil
}

func readVault(path string) (map[string]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var vault map[string]string
	if err := json.Unmarshal(raw, &vault); err != nil {
		return nil, err
	}
	return vault, nil
}

// The vault's providerId may differ from the callback's by an `account:` prefix.
func OAuthIdentity(path, providerID string) (string, error) {
	vault, err := readVault(path)
	if err != nil {
		return "", err
	}
	for _, shape := range IdentityShapes(providerID) {
		if v, ok := vault[shape]; ok {
			return DecryptVault(v)
		}
	}
	return "", fmt.Errorf("%w : account-provider:%s:identity", ErrNoEntry, providerID)
}

func IdentityShapes(providerID string) []string {
	bare := providerID
	if i := strings.IndexByte(providerID, ':'); i >= 0 {
		bare = providerID[i+1:]
	}
	return []string{
		"account-provider:" + providerID + ":identity",
		"account-provider:" + bare + ":identity",
		"account-provider:account:" + bare + ":identity",
	}
}

// The clear text must never be logged by the caller.
func DecryptVault(value string) (string, error) {
	const prefix = "enc:v1:"
	if !strings.HasPrefix(value, prefix) {
		return value, nil
	}
	parts := strings.Split(value[len(prefix):], ".")
	if len(parts) != 3 {
		return "", errors.New("vault: unexpected enc:v1 format (expected 3 parts)")
	}
	var raw [3][]byte
	for i, p := range parts {
		b, err := base64.RawURLEncoding.DecodeString(p)
		if err != nil {
			return "", errors.New("vault: invalid base64: " + err.Error())
		}
		raw[i] = b
	}
	iv, tag, encrypted := raw[0], raw[1], raw[2]
	if len(iv) == 0 || len(tag) == 0 || len(encrypted) == 0 {
		return "", errors.New("vault: empty part in enc:v1")
	}

	key := sha256.Sum256([]byte(vaultSecret()))
	block, err := aes.NewCipher(key[:])
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCMWithNonceSize(block, len(iv))
	if err != nil {
		return "", err
	}
	// Go's GCM wants the ciphertext followed by the authentication tag.
	sealed := append(append([]byte{}, encrypted...), tag...)
	plain, err := gcm.Open(nil, iv, sealed, nil)
	if err != nil {
		return "", errors.New("vault: invalid GCM authentication tag")
	}
	return string(plain), nil
}

// The fallback mirrors ZCode's Node derivation: Node's platform name ("win32")
// and bare user name, which Go reports as DOMAIN\name on Windows.
func vaultSecret() string {
	if s := os.Getenv("ZCODE_CREDENTIAL_SECRET"); s != "" {
		return s
	}
	home, _ := os.UserHomeDir()
	name := ""
	if u, err := user.Current(); err == nil {
		name = bareName(u.Username)
	}
	return "zcode-credential-fallback:" + nodePlatform(runtime.GOOS) + ":" + home + ":" + name
}

func bareName(name string) string {
	if i := strings.LastIndexByte(name, '\\'); i >= 0 {
		return name[i+1:]
	}
	return name
}

func nodePlatform(goos string) string {
	switch goos {
	case "windows":
		return "win32"
	case "darwin":
		return "darwin"
	}
	return "linux"
}

// EncryptVault is for tests only: deterministic IV, dummy vectors.
func EncryptVault(plain, secret string) string {
	key := sha256.Sum256([]byte(secret))
	block, _ := aes.NewCipher(key[:])
	gcm, _ := cipher.NewGCM(block)
	iv := make([]byte, gcm.NonceSize())
	binary.BigEndian.PutUint64(iv, 1)
	sealed := gcm.Seal(nil, iv, []byte(plain), nil)
	n := len(sealed) - gcm.Overhead()
	b64 := base64.RawURLEncoding.EncodeToString
	return "enc:v1:" + b64(iv) + "." + b64(sealed[n:]) + "." + b64(sealed[:n])
}
