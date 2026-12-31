package opencode

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"odea/connector/internal/contract"
	"odea/connector/internal/mcpconf"
	"odea/connector/internal/tools/turnspine"
)

func (a *Agent) accessEnv(
	folder string,
	base map[string]string,
	role string,
	access contract.AccountAccess,
	lease contract.LeasedCredential,
	sup ...[2]string,
) ([]string, error) {
	if !access.OdeaManaged() {
		return a.turnSessionEnv(base, role, access.Provider, access.AccountKey, access.AccountType, sup...)
	}
	env := turnspine.TurnEnv(&a.Core, base, role, sup...)
	variable, err := a.leasedKeyVariable(access, folder, env)
	if err != nil {
		return nil, err
	}
	return turnspine.WithLeasedKey(env, a.Goos, slices.Collect(maps.Keys(thirdPartyAPIKeyEnvVars)), variable, lease.Secret), nil
}

func (a *Agent) leasedKeyVariable(access contract.AccountAccess, folder string, env []string) (string, error) {
	provider := strings.ToLower(strings.TrimSpace(access.Provider))
	variable := providerEnvVars[provider]
	if variable == "" {
		return "", &contract.CredentialRefusal{Reason: "API key unavailable: opencode takes no key for provider " + provider}
	}
	if a.keepsOwnCredential(provider, env) {
		return "", ownCredentialRefusal(provider)
	}
	if err := a.configConflict(provider, folder, env); err != nil {
		return "", err
	}
	return variable, nil
}

func ownCredentialRefusal(provider string) error {
	return &contract.CredentialRefusal{
		Reason: "API key not used: opencode keeps its own credential for " + provider + " on this machine and would bill it instead; remove it there",
	}
}

func (a *Agent) keepsOwnCredential(provider string, env []string) bool {
	if a.Home == "" {
		return false
	}
	dataHome := filepath.Join(a.Home, ".local", "share")
	for _, entry := range env {
		if name, value, _ := strings.Cut(entry, "="); name == "XDG_DATA_HOME" && value != "" {
			dataHome = value
		}
	}
	var stored map[string]json.RawMessage
	raw, err := os.ReadFile(filepath.Join(dataHome, "opencode", "auth.json"))
	if err != nil || json.Unmarshal(raw, &stored) != nil {
		return false
	}
	_, found := stored[provider]
	return found
}

type providerSettings struct{ ownKey, ownAddress bool }

func (a *Agent) configConflict(provider, folder string, env []string) error {
	if a.Home == "" {
		return nil
	}
	personal := []string{}
	for _, file := range a.globalMCPFiles(env) {
		personal = append(personal, filepath.Clean(file.Path))
	}
	inline, err := settingsOf([]byte(mcpconf.EnvValue(env, "OPENCODE_CONFIG_CONTENT")), provider)
	if err != nil {
		return unreadableConfig("OPENCODE_CONFIG_CONTENT")
	}
	if inline.ownKey {
		return ownCredentialRefusal(provider)
	}
	for _, path := range append(personal, projectConfigs(folder)...) {
		raw, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			continue
		}
		var found providerSettings
		if err == nil {
			found, err = settingsOf(raw, provider)
		}
		if err != nil {
			return unreadableConfig(path)
		}
		if found.ownKey {
			return ownCredentialRefusal(provider)
		}
		if found.ownAddress && !slices.Contains(personal, path) {
			return &contract.CredentialRefusal{
				Reason: "API key not used: the project's opencode config sends " + provider +
					" to another address; remove baseURL or api in " + path,
			}
		}
	}
	return nil
}

func unreadableConfig(named string) error {
	return &contract.CredentialRefusal{
		Reason: "API key not used: " + named + " cannot be read, so odea cannot tell which key would pay; fix it",
	}
}

func projectConfigs(folder string) []string {
	if folder == "" {
		return nil
	}
	var paths []string
	for dir := filepath.Clean(folder); ; dir = filepath.Dir(dir) {
		for _, name := range []string{"opencode.json", "opencode.jsonc"} {
			paths = append(paths, filepath.Join(dir, name), filepath.Join(dir, ".opencode", name))
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil || dir == filepath.Dir(dir) {
			return paths
		}
	}
}

func settingsOf(raw []byte, provider string) (providerSettings, error) {
	found := providerSettings{}
	plain := bytes.TrimSpace(mcpconf.StripComments(raw))
	if len(plain) == 0 {
		return found, nil
	}
	var document turnspine.ConfigTable
	if err := json.Unmarshal(plain, &document); err != nil {
		return found, err
	}
	declared := document.Table("provider", provider)
	options := declared.Table("options")
	found.ownKey = options.Sets("apiKey")
	found.ownAddress = options.Sets("baseURL") || declared.Sets("api")
	for name := range declared.Table("models") {
		found.ownAddress = found.ownAddress || declared.Table("models", name, "provider").Sets("api")
	}
	return found, nil
}

func (a *Agent) managedCatalog(spec contract.AccountCatalogSpec) []contract.CatalogModel {
	provider := strings.ToLower(strings.TrimSpace(spec.Provider))
	variable := providerEnvVars[provider]
	if variable == "" {
		return nil
	}
	if kept, ok := a.configuredModels(provider+"/", spec.FreeOnly()); ok {
		return kept
	}
	return a.catalogModelsForAPI(provider, variable, contract.CatalogPlaceholderSecret(), spec.FreeOnly())
}
