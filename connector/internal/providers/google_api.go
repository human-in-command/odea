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

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

const (
	googleMaxAPIKeyLen     = 256
	googleDefaultAPILabel  = "Google API"
	googleAPIKeyDefaultRel = "google-api.key"
	googleAPIFingerprintNS = "odea:google:api:v1:"
)

var googleRawKeyPrefixes = []string{
	"aiza", "sk-", "sk_", "gsk_", "xai-", "akia", "ghp_", "gho_", "bearer ",
}

var _ contract.AccountSecretProvider = (*Google)(nil)

type googleAPIKeyEntry struct {
	path     string
	label    string
	tools    []string
	explicit bool
}

func GoogleAPIKeyFingerprint(rawKey string) string {
	clean := cleanSecret(rawKey, googleMaxAPIKeyLen)
	if clean == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(googleAPIFingerprintNS + clean))
	return "google:api:" + hex.EncodeToString(sum[:8])
}

func looksLikeRawAPIKey(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	for _, prefix := range googleRawKeyPrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	if parts := strings.Split(lower, ":"); len(parts) >= 3 {
		last := strings.TrimSpace(parts[len(parts)-1])
		for _, prefix := range googleRawKeyPrefixes {
			if strings.HasPrefix(last, prefix) {
				return true
			}
		}
	}
	return false
}

func sanitizeGoogleAPILabel(label, rawKey string) string {
	trimmed := strings.TrimSpace(label)
	if trimmed == "" || looksLikeRawAPIKey(trimmed) {
		return googleDefaultAPILabel
	}
	if rawKey != "" && strings.Contains(trimmed, rawKey) {
		return googleDefaultAPILabel
	}
	return contract.Truncate(trimmed, 100)
}

func googleAPITools(configured []string) []string {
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

func readPrivateAPIKeyFile(path string) (contract.AccountSecret, error) {
	trimmedPath := strings.TrimSpace(path)
	if trimmedPath == "" {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretMissing,
			Reason: "authentication required: Google API key file is not configured",
		}
	}
	lstatInfo, err := os.Lstat(trimmedPath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return contract.AccountSecret{}, &contract.AccountSecretError{
				Code:   contract.SecretMissing,
				Reason: "authentication required: Google API key file is missing",
			}
		}
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: Google API key file is unreadable",
		}
	}
	if modeErr := checkPrivateFileMode(lstatInfo.Mode()); modeErr != nil {
		return contract.AccountSecret{}, modeErr
	}
	fileHandle, err := os.Open(trimmedPath)
	if err != nil {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: Google API key file cannot be opened",
		}
	}
	defer func() { _ = fileHandle.Close() }()
	statInfo, err := fileHandle.Stat()
	if err != nil {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: Google API key file metadata unreadable",
		}
	}
	if !os.SameFile(lstatInfo, statInfo) {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnsafePermissions,
			Reason: "authentication required: Google API key file changed while opening",
		}
	}
	if modeErr := checkPrivateFileMode(statInfo.Mode()); modeErr != nil {
		return contract.AccountSecret{}, modeErr
	}
	rawBytes, err := io.ReadAll(io.LimitReader(fileHandle, googleMaxAPIKeyLen+64))
	if err != nil {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: Google API key file read failed",
		}
	}
	clean := cleanSecret(string(rawBytes), googleMaxAPIKeyLen)
	if clean == "" {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnreadable,
			Reason: "authentication required: Google API key file is empty or malformed",
		}
	}
	return contract.NewAccountSecret(clean), nil
}

func appendConfigKeyEntries(dst []googleAPIKeyEntry, items []*config.AccountConfig) []googleAPIKeyEntry {
	for _, item := range items {
		if item == nil || item.Disabled {
			continue
		}
		if keyPath := strings.TrimSpace(item.KeyFile); keyPath != "" {
			dst = append(dst, googleAPIKeyEntry{
				path:     machine.Expand(keyPath),
				label:    item.Label,
				tools:    item.Tools,
				explicit: true,
			})
		}
	}
	return dst
}

func (g *Google) configuredAPIKeyEntries() []googleAPIKeyEntry {
	if g.conf != nil && g.conf.Disabled {
		return nil
	}
	var entries []googleAPIKeyEntry
	if g.conf != nil {
		if keyPath := strings.TrimSpace(g.conf.KeyFile); keyPath != "" {
			entries = append(entries, googleAPIKeyEntry{
				path:     machine.Expand(keyPath),
				label:    g.conf.Label,
				tools:    g.conf.Tools,
				explicit: true,
			})
		}
		entries = appendConfigKeyEntries(entries, g.conf.KeyFiles)
		entries = appendConfigKeyEntries(entries, g.conf.Endpoints)
	}
	if len(entries) == 0 && g.home != "" {
		defaultPath := filepath.Join(g.home, ".odea", googleAPIKeyDefaultRel)
		if _, err := os.Lstat(defaultPath); err == nil {
			entries = append(entries, googleAPIKeyEntry{
				path:     defaultPath,
				explicit: false,
			})
		}
	}
	return entries
}

func (g *Google) rememberAPIKeyFingerprint(path, fingerprint string) {
	g.apiMu.Lock()
	defer g.apiMu.Unlock()
	if g.knownAPIKeys == nil {
		g.knownAPIKeys = map[string]string{}
	}
	g.knownAPIKeys[path] = fingerprint
}

func (g *Google) rememberedAPIKeyFingerprint(path string) string {
	g.apiMu.Lock()
	defer g.apiMu.Unlock()
	return g.knownAPIKeys[path]
}

func (g *Google) apiMachineAccounts() []contract.LocalAccount {
	entries := g.configuredAPIKeyEntries()
	if len(entries) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]contract.LocalAccount, 0, len(entries))
	for _, entry := range entries {
		secret, err := readPrivateAPIKeyFile(entry.path)
		if err != nil {
			if prevFP := g.rememberedAPIKeyFingerprint(entry.path); prevFP != "" && !seen[prevFP] {
				seen[prevFP] = true
				out = append(out, contract.LocalAccount{
					Provider:    "google",
					Label:       sanitizeGoogleAPILabel(entry.label, ""),
					Type:        string(apiv3.ToolAccountTypeAPI),
					BillingTier: string(apiv3.BillingTierPaid),
					Tools:       googleAPITools(entry.tools),
					Conf:        contract.AccountConf{IdentityKey: prevFP, CredentialsPath: entry.path},
				})
				continue
			}
			out = append(out, contract.LocalAccount{
				Provider: "google",
				Label:    googleDefaultAPILabel + ": " + err.Error(),
				Type:     string(apiv3.ToolAccountTypeAPI),
				Tools:    googleAPITools(entry.tools),
				Conf:     contract.AccountConf{CredentialsPath: entry.path},
			})
			continue
		}
		rawKey := secret.Reveal()
		fingerprint := GoogleAPIKeyFingerprint(rawKey)
		if fingerprint == "" || seen[fingerprint] {
			continue
		}
		seen[fingerprint] = true
		g.rememberAPIKeyFingerprint(entry.path, fingerprint)
		out = append(out, contract.LocalAccount{
			Provider:    "google",
			Label:       sanitizeGoogleAPILabel(entry.label, rawKey),
			Type:        string(apiv3.ToolAccountTypeAPI),
			BillingTier: string(apiv3.BillingTierPaid),
			Tools:       googleAPITools(entry.tools),
			Conf:        contract.AccountConf{IdentityKey: fingerprint, CredentialsPath: entry.path},
		})
	}
	return out
}

func (g *Google) HasAPIAccounts() bool {
	return len(g.configuredAPIKeyEntries()) > 0
}

func (g *Google) ResolveAccountSecret(accountKey string) (contract.AccountSecret, error) {
	trimmedKey := strings.TrimSpace(accountKey)
	if trimmedKey == "" || looksLikeRawAPIKey(trimmedKey) {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretUnknownAccount,
			Reason: "authentication required: invalid Google API account key reference",
		}
	}
	entries := g.configuredAPIKeyEntries()
	if len(entries) == 0 {
		return contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   contract.SecretMissing,
			Reason: "authentication required: no Google API key file configured on this machine",
		}
	}
	var targetedErr error
	var singleErr error
	readFailures := 0
	for _, entry := range entries {
		secret, err := readPrivateAPIKeyFile(entry.path)
		if err != nil {
			readFailures++
			singleErr = err
			if g.rememberedAPIKeyFingerprint(entry.path) == trimmedKey {
				targetedErr = err
			}
			continue
		}
		fingerprint := GoogleAPIKeyFingerprint(secret.Reveal())
		if fingerprint == trimmedKey {
			g.rememberAPIKeyFingerprint(entry.path, fingerprint)
			return secret, nil
		}
		if g.rememberedAPIKeyFingerprint(entry.path) == trimmedKey {
			targetedErr = &contract.AccountSecretError{
				Code:   contract.SecretMismatch,
				Reason: "authentication required: Google API key file no longer matches the bound account fingerprint",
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
		Reason: "authentication required: Google API key not found on this machine for the requested account",
	}
}

func (g *Google) apiQuotaCondition(account contract.LocalAccount) (string, apiv3.QuotaReadCode) {
	secret, err := readPrivateAPIKeyFile(account.Conf.CredentialsPath)
	if err != nil {
		return err.Error(), apiv3.QuotaReadAuthFailed
	}
	if account.Conf.IdentityKey != "" && GoogleAPIKeyFingerprint(secret.Reveal()) != account.Conf.IdentityKey {
		return "authentication required: Google API key file no longer matches the bound account fingerprint", apiv3.QuotaReadAuthFailed
	}
	return "Google API key does not expose a quota endpoint", apiv3.QuotaReadNoEndpoint
}
