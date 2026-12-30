package providers

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const maxAPIKeyLen = 256

var rawAPIKeyPrefixes = []string{
	"aiza", "sk-", "sk_", "gsk_", "xai-", "akia", "ghp_", "gho_", "bearer ",
}

type apiKeyEntry struct {
	path     string
	label    string
	tools    []string
	explicit bool
}

type apiKeyCache struct {
	mutex sync.Mutex
	known map[string]string
}

func (c *apiKeyCache) remember(path, fingerprint string) {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	if c.known == nil {
		c.known = map[string]string{}
	}
	c.known[path] = fingerprint
}

func (c *apiKeyCache) remembered(path string) string {
	c.mutex.Lock()
	defer c.mutex.Unlock()
	return c.known[path]
}

type apiKeyAccounts struct {
	provider        string
	vendor          string
	defaultRel      string
	conf            *config.AccountConfig
	sectionNamesKey bool
	home            string
	cache           *apiKeyCache
}

func (k apiKeyAccounts) defaultLabel() string { return k.vendor + " API" }

func (k apiKeyAccounts) fingerprint(rawKey string) string {
	return apiKeyFingerprint(k.provider, rawKey)
}

func apiKeyFingerprint(provider, rawKey string) string {
	clean := cleanSecret(rawKey, maxAPIKeyLen)
	if clean == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("odea:" + provider + ":api:v1:" + clean))
	return provider + ":api:" + hex.EncodeToString(sum[:8])
}

func looksLikeRawAPIKey(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	for _, prefix := range rawAPIKeyPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	if parts := strings.Split(lower, ":"); len(parts) >= 3 {
		last := strings.TrimSpace(parts[len(parts)-1])
		for _, prefix := range rawAPIKeyPrefixes {
			if strings.HasPrefix(last, prefix) {
				return true
			}
		}
	}
	return false
}

func sanitizeAPIKeyLabel(label, rawKey, fallback string) string {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" || looksLikeRawAPIKey(trimmed) {
		return fallback
	}
	if rawKey != "" && strings.Contains(trimmed, rawKey) {
		return fallback
	}
	return contract.Truncate(trimmed, 100)
}

func apiKeyTools(configured []string) []string {
	if len(configured) == 0 {
		return []string{"pi", "opencode"}
	}
	out := make([]string, 0, len(configured))
	for _, toolName := range configured {
		if trimmed := strings.TrimSpace(toolName); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return []string{"pi", "opencode"}
	}
	return out
}

func readPrivateAPIKeyFile(vendor, path string) (contract.AccountSecret, error) {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretMissing,
			Reason: "authentication required: " + vendor + " API key file is not configured",
		}
	}
	lstatInfo, err := os.Lstat(trimmedPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return contract.AccountSecret{}, &contract.AccountSecretError{
				Code:   contract.SecretMissing,
				Reason: "authentication required: " + vendor + " API key file is missing",
			}
		}
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: " + vendor + " API key file is unreadable",
		}
	}
	if modeErr := checkPrivateFileMode(vendor, lstatInfo.Mode()); modeErr != nil {
		return contract.AccountSecret{}, modeErr
	}
	fileHandle, err := os.Open(trimmedPath)
	if err != nil {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: " + vendor + " API key file cannot be opened",
		}
	}
	defer func() { _ = fileHandle.Close() }()
	statInfo, err := fileHandle.Stat()
	if err != nil {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: " + vendor + " API key file metadata unreadable",
		}
	}
	if !os.SameFile(lstatInfo, statInfo) {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnsafePermissions,
			Reason: "authentication required: " + vendor + " API key file changed while opening",
		}
	}
	if modeErr := checkPrivateFileMode(vendor, statInfo.Mode()); modeErr != nil {
		return contract.AccountSecret{}, modeErr
	}
	rawBytes, err := io.ReadAll(io.LimitReader(fileHandle, maxAPIKeyLen+64))
	if err != nil {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: " + vendor + " API key file read failed",
		}
	}
	clean := cleanSecret(string(rawBytes), maxAPIKeyLen)
	if clean == "" {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: " + vendor + " API key file is empty or malformed",
		}
	}
	return contract.NewAccountSecret(clean), nil
}

func appendConfigKeyEntries(dst []apiKeyEntry, items []*config.AccountConfig) []apiKeyEntry {
	for _, item := range items {
		if item == nil || item.Disabled {
			continue
		}
		if keyPath := strings.TrimSpace(item.KeyFile); keyPath != "" {
			dst = append(dst, apiKeyEntry{
				path:     machine.Expand(keyPath),
				label:    item.Label,
				tools:    item.Tools,
				explicit: true,
			})
		}
	}
	return dst
}

func (k apiKeyAccounts) entries() []apiKeyEntry {
	if k.conf != nil && k.conf.Disabled {
		return nil
	}
	var entries []apiKeyEntry
	if k.conf != nil {
		if keyPath := strings.TrimSpace(k.conf.KeyFile); keyPath != "" {
			entry := apiKeyEntry{path: machine.Expand(keyPath), explicit: true}
			if k.sectionNamesKey {
				entry.label, entry.tools = k.conf.Label, k.conf.Tools
			}
			entries = append(entries, entry)
		}
		entries = appendConfigKeyEntries(entries, k.conf.KeyFiles)
		entries = appendConfigKeyEntries(entries, k.conf.Endpoints)
	}
	if len(entries) == 0 && k.home != "" {
		defaultPath := filepath.Join(k.home, ".odea", k.defaultRel)
		if _, err := os.Lstat(defaultPath); err == nil {
			entries = append(entries, apiKeyEntry{
				path:     defaultPath,
				explicit: false,
			})
		}
	}
	return entries
}

func (k apiKeyAccounts) account(label string, entry apiKeyEntry, fingerprint string) contract.LocalAccount {
	return contract.LocalAccount{
		Provider: k.provider,
		Label:    label,
		Type:     string(apiv3.ToolAccountTypeAPI),
		Tools:    apiKeyTools(entry.tools),
		Conf:     contract.AccountConf{IdentityKey: fingerprint, CredentialsPath: entry.path},
	}
}

func (k apiKeyAccounts) machineAccounts() []contract.LocalAccount {
	entries := k.entries()
	if len(entries) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]contract.LocalAccount, 0, len(entries))
	for _, entry := range entries {
		secret, err := readPrivateAPIKeyFile(k.vendor, entry.path)
		if err != nil {
			if prevFP := k.cache.remembered(entry.path); prevFP != "" && !seen[prevFP] {
				seen[prevFP] = true
				account := k.account(sanitizeAPIKeyLabel(entry.label, "", k.defaultLabel()), entry, prevFP)
				account.BillingTier = string(apiv3.BillingTierPaid)
				out = append(out, account)
				continue
			}
			out = append(out, k.account(k.defaultLabel()+": "+err.Error(), entry, ""))
			continue
		}
		rawKey := secret.Reveal()
		fingerprint := k.fingerprint(rawKey)
		if fingerprint == "" || seen[fingerprint] {
			continue
		}
		seen[fingerprint] = true
		k.cache.remember(entry.path, fingerprint)
		account := k.account(sanitizeAPIKeyLabel(entry.label, rawKey, k.defaultLabel()), entry, fingerprint)
		account.BillingTier = string(apiv3.BillingTierPaid)
		out = append(out, account)
	}
	return out
}

func (k apiKeyAccounts) resolve(accountKey string) (contract.AccountSecret, error) {
	trimmedKey := strings.TrimSpace(accountKey)
	if trimmedKey == "" || looksLikeRawAPIKey(trimmedKey) {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnknownAccount,
			Reason: "authentication required: invalid " + k.vendor + " API account key reference",
		}
	}
	entries := k.entries()
	if len(entries) == 0 {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretMissing,
			Reason: "authentication required: no " + k.vendor + " API key file configured on this machine",
		}
	}
	var targetedErr error
	var singleErr error
	readFailures := 0
	for _, entry := range entries {
		secret, err := readPrivateAPIKeyFile(k.vendor, entry.path)
		if err != nil {
			readFailures++
			singleErr = err
			if k.cache.remembered(entry.path) == trimmedKey {
				targetedErr = err
			}
			continue
		}
		fingerprint := k.fingerprint(secret.Reveal())
		if fingerprint == trimmedKey {
			k.cache.remember(entry.path, fingerprint)
			return secret, nil
		}
		if k.cache.remembered(entry.path) == trimmedKey {
			targetedErr = &contract.AccountSecretError{
				Code:   contract.SecretMismatch,
				Reason: "authentication required: " + k.vendor + " API key file no longer matches the bound account fingerprint",
			}
		}
	}
	if targetedErr != nil {
		return contract.AccountSecret{}, targetedErr
	}
	if len(entries) == 1 && readFailures == 1 && singleErr != nil {
		return contract.AccountSecret{}, singleErr
	}
	return contract.AccountSecret{}, &contract.AccountSecretError{
		Code:   contract.SecretUnknownAccount,
		Reason: "authentication required: " + k.vendor + " API key not found on this machine for the requested account",
	}
}

func (k apiKeyAccounts) quotaCondition(account contract.LocalAccount) (string, apiv3.QuotaReadCode) {
	secret, err := readPrivateAPIKeyFile(k.vendor, account.Conf.CredentialsPath)
	if err != nil {
		return err.Error(), apiv3.QuotaReadAuthFailed
	}
	if account.Conf.IdentityKey != "" && k.fingerprint(secret.Reveal()) != account.Conf.IdentityKey {
		return "authentication required: " + k.vendor + " API key file no longer matches the bound account fingerprint", apiv3.QuotaReadAuthFailed
	}
	return k.vendor + " API key does not expose a quota endpoint", apiv3.QuotaReadNoEndpoint
}

func isAPIAccount(account contract.LocalAccount) bool {
	return strings.EqualFold(strings.TrimSpace(account.Type), string(apiv3.ToolAccountTypeAPI))
}
