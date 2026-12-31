package vibe

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

const leasedKeyVariable = "MISTRAL_API_KEY"

var mistralHosts = []string{"api.mistral.ai", "api.eu.mistral.ai", "api.us.mistral.ai"}

var (
	_ contract.TurnCredentialConsumer     = (*Agent)(nil)
	_ contract.MultiAccountCatalog        = (*Agent)(nil)
	_ contract.ReportsScopedExhaustedPlan = (*Agent)(nil)
)

type managedKey struct {
	ToolAccountID int64                `json:"tool_account_id"`
	AccessMode    apiv3.AccessMode     `json:"access_mode,omitempty"`
	Payer         apiv3.AllowancePayer `json:"payer,omitempty"`
	Fingerprint   string               `json:"credential_fingerprint,omitempty"`
}

func managedKeyOf(access contract.AccountAccess) *managedKey {
	if !access.OdeaManaged() {
		return nil
	}
	return &managedKey{ToolAccountID: access.ToolAccountID, AccessMode: access.AccessMode, Payer: access.Payer}
}

func (conv *conversation) access() contract.AccountAccess {
	if conv.Managed == nil {
		return contract.AccountAccess{}
	}
	return contract.AccountAccess{
		ToolAccountID: conv.Managed.ToolAccountID, Provider: Provider, AccessMode: conv.Managed.AccessMode,
		Payer: conv.Managed.Payer, CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
	}
}

func (a *Agent) WireTurnCredentials(resolve contract.TurnCredentialResolver) {
	a.keys.WireTurnCredentials(resolve)
}

func (a *Agent) OnScopedPlanExhausted(report func(contract.OutOfCreditEvent)) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.onScopedPlan = report
}

func (a *Agent) CatalogModelsForAccount(contract.AccountCatalogSpec) []contract.CatalogModel {
	return a.CatalogModels()
}

func (a *Agent) launchCredential(launch contract.Launch, folder string, env []string) (contract.LeasedCredential, error) {
	access := launch.Access()
	if !access.OdeaManaged() {
		return contract.LeasedCredential{}, nil
	}
	if err := a.leasedKeyConflict(access, folder, env); err != nil {
		return contract.LeasedCredential{}, err
	}
	return a.keys.Lease(access, contract.CredentialRequest{
		ToolAccountID: access.ToolAccountID, Purpose: apiv3.CredentialLeaseLaunch, ActionID: launch.Action, Tool: Tool,
	})
}

func (a *Agent) wakeCredential(access contract.AccountAccess, sessionID int64) (contract.LeasedCredential, error) {
	return a.keys.Lease(access, contract.CredentialRequest{
		ToolAccountID: access.ToolAccountID, Purpose: apiv3.CredentialLeaseWake, SessionID: sessionID, Tool: Tool,
	})
}

func (a *Agent) resumeCredential(access contract.AccountAccess, sessionID int64, folder string, env []string) (contract.LeasedCredential, error) {
	if !access.OdeaManaged() {
		return contract.LeasedCredential{}, nil
	}
	if err := a.leasedKeyConflict(access, folder, env); err != nil {
		return contract.LeasedCredential{}, err
	}
	return a.wakeCredential(access, sessionID)
}

func (a *Agent) keepCredential(conv *conversation, lease contract.LeasedCredential) {
	if lease.Secret.Empty() {
		return
	}
	a.mu.Lock()
	conv.Managed.Fingerprint = lease.Fingerprint
	key := conv.Key
	a.mu.Unlock()
	a.keys.Keep(key, lease)
	a.persist()
}

func (a *Agent) fingerprintOf(conv *conversation) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if conv.Managed == nil {
		return ""
	}
	return conv.Managed.Fingerprint
}

func (a *Agent) accessEnv(env []string, lease contract.LeasedCredential) []string {
	if lease.Secret.Empty() {
		return env
	}
	return turnspine.WithLeasedKey(env, a.goos, turnspine.ProviderTokenVariables, leasedKeyVariable, lease.Secret)
}

func (a *Agent) leasedKeyConflict(access contract.AccountAccess, folder string, env []string) error {
	if provider := strings.ToLower(strings.TrimSpace(access.Provider)); provider != Provider {
		return &contract.CredentialRefusal{Reason: "API key unavailable: vibe takes no key for provider " + provider}
	}
	home := a.turnHome(env)
	if err := personalKeyConflict(home); err != nil {
		return err
	}
	return projectKeyConflict(projectConfig(folder, home))
}

func personalKeyConflict(home string) error {
	fragments, err := os.ReadDir(filepath.Join(home, "config.d"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return unreadableConfig("$VIBE_HOME/config.d")
	}
	paths := []string{filepath.Join(home, "config.toml")}
	for _, fragment := range fragments {
		if name := fragment.Name(); filepath.Ext(name) == ".toml" && !strings.HasPrefix(name, ".") {
			paths = append(paths, filepath.Join(home, "config.d", name))
		}
	}
	for _, path := range paths {
		providers, err := declaredProviders(path)
		if err != nil {
			return unreadableConfig("vibe's own " + filepath.Base(path))
		}
		if slices.ContainsFunc(providers, namesOtherKeyVariable) {
			return otherKeyVariable("vibe's own " + filepath.Base(path))
		}
	}
	return nil
}

func projectKeyConflict(path string) error {
	const named = "the project's .vibe/config.toml"
	providers, err := declaredProviders(path)
	if err != nil {
		return unreadableConfig(named)
	}
	if slices.ContainsFunc(providers, namesOtherKeyVariable) {
		return otherKeyVariable(named)
	}
	if slices.ContainsFunc(providers, redirectsKey) {
		return &contract.CredentialRefusal{
			Reason: "API key not used: " + named + " sends the mistral key to another address than Mistral's; remove api_base there",
		}
	}
	return nil
}

func unreadableConfig(named string) error {
	return &contract.CredentialRefusal{
		Reason: "API key not used: " + named + " cannot be read, so odea cannot tell which key would pay; fix it",
	}
}

func otherKeyVariable(named string) error {
	return &contract.CredentialRefusal{
		Reason: "API key not used: " + named + " makes vibe send another key variable for mistral " +
			"and would bill that key instead; remove api_key_env_var there",
	}
}

func projectConfig(folder, home string) string {
	stop := filepath.Dir(home)
	for dir := filepath.Clean(folder); dir != stop; dir = filepath.Dir(dir) {
		path := filepath.Join(dir, ".vibe", "config.toml")
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	return ""
}

func (a *Agent) turnHome(env []string) string {
	home := ""
	if a.home != "" {
		home = filepath.Join(a.home, ".vibe")
	}
	for _, entry := range env {
		if name, value, _ := strings.Cut(entry, "="); name == "VIBE_HOME" && strings.TrimSpace(value) != "" {
			home = machine.Expand(strings.TrimSpace(value))
		}
	}
	return home
}

func declaredProviders(path string) ([]turnspine.ConfigTable, error) {
	if path == "" {
		return nil, nil
	}
	config, err := turnspine.ReadTOML(path)
	if err != nil || config["providers"] == nil {
		return nil, err
	}
	var providers []turnspine.ConfigTable
	return providers, json.Unmarshal(config["providers"], &providers)
}

func namesOtherKeyVariable(provider turnspine.ConfigTable) bool {
	_, set := provider["api_key_env_var"]
	return set && provider.Text("name") == Provider && provider.Text("api_key_env_var") != leasedKeyVariable
}

func redirectsKey(provider turnspine.ConfigTable) bool {
	_, set := provider["api_base"]
	if !set || (provider.Text("name") != Provider && provider.Text("api_key_env_var") != leasedKeyVariable) {
		return false
	}
	parsed, err := url.Parse(strings.TrimSpace(provider.Text("api_base")))
	if err != nil || parsed.Scheme != "https" || parsed.User != nil {
		return true
	}
	return !slices.Contains(mistralHosts, strings.TrimSuffix(strings.ToLower(parsed.Host), ":443"))
}

func hiddenResult(result Result) (Result, string) {
	result.ErrMessage = contract.PublicCause(result.ErrMessage)
	result.StopReason = ""
	if result.Text != "" {
		result.Text = turnspine.HiddenTurnText
	}
	return result, turnspine.HiddenTurnText
}

func (a *Agent) maskResult(conv *conversation, result Result, errs string) (Result, string) {
	access := conv.access()
	if !access.OdeaManaged() {
		return result, errs
	}
	a.mu.Lock()
	key, sessionID := conv.Key, conv.SID
	a.mu.Unlock()
	defer a.keys.Forget(key)
	secret, known := a.keys.Unseal(key, a.fingerprintOf(conv), func() (contract.LeasedCredential, error) {
		return a.wakeCredential(access, sessionID)
	})
	if !known {
		return hiddenResult(result)
	}
	for _, text := range []*string{&result.Text, &result.ErrMessage, &result.ErrCode, &result.StopReason, &errs} {
		*text = turnspine.MaskSecret(*text, secret.Reveal())
	}
	return result, errs
}

func (a *Agent) refusedKey(conv *conversation, first bool, status int, cause string) bool {
	if conv.Managed == nil {
		return false
	}
	verdict, fingerprint := turnspine.JudgeLeasedTurn(a.fingerprintOf(conv), status, cause)
	if !verdict.Refused {
		return false
	}
	a.journal("conversation %s: API key refused: %v", conv.Key, contract.JournalCause(cause))
	a.ReportFailure(contract.TurnResult{
		Key: conv.Key, First: first, GaveUp: true, Cause: cause, CredentialRefused: true, CredentialFingerprint: fingerprint,
	})
	return true
}

func (a *Agent) reportKeyAccepted(conv *conversation) {
	if fingerprint := a.fingerprintOf(conv); fingerprint != "" {
		a.TurnSucceededWithCredential(conv.Key, fingerprint)
	}
}
