package vibe

import (
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

const leasedKeyVariable = "MISTRAL_API_KEY"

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
	configs := []struct{ named, path string }{
		{"$VIBE_HOME/config.toml", a.configFile(env)},
		{"the project's .vibe/config.toml", filepath.Join(folder, ".vibe", "config.toml")},
	}
	for _, config := range configs {
		raw, err := os.ReadFile(config.path)
		if err == nil && namesOtherKeyVariable(string(raw)) {
			return &contract.CredentialRefusal{
				Reason: "API key not used: " + config.named + " makes vibe send another key variable for mistral " +
					"and would bill that key instead; remove api_key_env_var there",
			}
		}
	}
	return nil
}

func (a *Agent) configFile(env []string) string {
	home := ""
	if a.home != "" {
		home = filepath.Join(a.home, ".vibe")
	}
	for _, entry := range env {
		if name, value, _ := strings.Cut(entry, "="); name == "VIBE_HOME" && strings.TrimSpace(value) != "" {
			home = machine.Expand(strings.TrimSpace(value))
		}
	}
	return filepath.Join(home, "config.toml")
}

func namesOtherKeyVariable(configTOML string) bool {
	inProviders := false
	name, variable := "", leasedKeyVariable
	other := func() bool { return inProviders && name == Provider && variable != leasedKeyVariable }
	for _, raw := range strings.Split(configTOML, "\n") {
		line := strings.TrimSpace(raw)
		if strings.HasPrefix(line, "[") {
			if other() {
				return true
			}
			table, _, _ := strings.Cut(line, "#")
			inProviders = strings.TrimSpace(table) == "[[providers]]"
			name, variable = "", leasedKeyVariable
			continue
		}
		key, value, found := strings.Cut(line, "=")
		if !found {
			continue
		}
		switch strings.TrimSpace(key) {
		case "name":
			name = unquoteTOML(value)
		case "api_key_env_var":
			variable = unquoteTOML(value)
		}
	}
	return other()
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
