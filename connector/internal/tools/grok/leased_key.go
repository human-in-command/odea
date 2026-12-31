package grok

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/tools/turnspine"
)

const (
	leasedKeyVariable    = "XAI_API_KEY"
	dedicatedKeyVariable = "GROK_CODE_XAI_API_KEY"
)

var (
	_ contract.TurnCredentialConsumer     = (*Agent)(nil)
	_ contract.MultiAccountCatalog        = (*Agent)(nil)
	_ contract.ReportsScopedExhaustedPlan = (*Agent)(nil)
)

func (a *Agent) OnScopedPlanExhausted(report func(contract.OutOfCreditEvent)) {
	a.Mu.Lock()
	defer a.Mu.Unlock()
	a.OnScopedPlan = report
}

func (a *Agent) CatalogModelsForAccount(contract.AccountCatalogSpec) []contract.CatalogModel {
	return a.CatalogModels()
}

func (a *Agent) launchCredential(launch contract.Launch, extra map[string]string) (contract.LeasedCredential, error) {
	if err := a.leasedKeyConflict(launch.Access(), a.turnEnv(extra, launch.Role)); err != nil {
		return contract.LeasedCredential{}, err
	}
	return turnspine.LaunchCredential(&a.Core, launch)
}

func (a *Agent) resumeCredential(c *conversation, access contract.AccountAccess, role string) (contract.LeasedCredential, error) {
	if err := a.leasedKeyConflict(access, a.turnEnv(a.confEnv(), role)); err != nil {
		return contract.LeasedCredential{}, err
	}
	return turnspine.WakeCredential(&a.Core, c)
}

func (a *Agent) accessEnv(
	base map[string]string,
	role string,
	lease contract.LeasedCredential,
	sup ...[2]string,
) []string {
	env := a.turnEnv(base, role, sup...)
	if lease.Secret.Empty() {
		return env
	}
	env = turnspine.WithLeasedKey(env, a.Goos, turnspine.ProviderTokenVariables, leasedKeyVariable, lease.Secret)
	return append(env, dedicatedKeyVariable+"="+lease.Secret.Reveal())
}

func (a *Agent) leasedKeyConflict(access contract.AccountAccess, env []string) error {
	if !access.OdeaManaged() {
		return nil
	}
	if provider := strings.ToLower(strings.TrimSpace(access.Provider)); provider != Provider {
		return &contract.CredentialRefusal{Reason: "API key unavailable: grok takes no key for provider " + provider}
	}
	home := a.turnHome(env)
	if home != "" && keepsOwnSignIn(filepath.Join(home, "auth.json")) {
		return &contract.CredentialRefusal{
			Reason: "API key not used: grok keeps its own sign-in (auth.json) on this machine and would use it instead; remove it there",
		}
	}
	return ownCredentialInConfig(home, env)
}

func ownCredentialInConfig(home string, env []string) error {
	for _, entry := range env {
		if name, value, _ := strings.Cut(entry, "="); name == "GROK_AUTH_PROVIDER_COMMAND" && strings.TrimSpace(value) != "" {
			return &contract.CredentialRefusal{
				Reason: "API key not used: GROK_AUTH_PROVIDER_COMMAND signs grok in by itself and would be used instead; unset it",
			}
		}
	}
	if home == "" {
		return nil
	}
	config, err := turnspine.ReadTOML(filepath.Join(home, "config.toml"))
	if err != nil {
		return &contract.CredentialRefusal{
			Reason: "API key not used: grok's config.toml cannot be read, so odea cannot tell which key would pay; fix it",
		}
	}
	if namesAuthCommand(config) {
		return &contract.CredentialRefusal{
			Reason: "API key not used: auth_provider_command in grok's config.toml signs grok in by itself " +
				"and would be used instead; remove it there",
		}
	}
	models := config.Table("model")
	for name := range models {
		model := models.Table(name)
		for _, key := range []string{"api_key", "env_key", "auth_provider"} {
			if _, found := model[key]; found {
				return &contract.CredentialRefusal{
					Reason: "API key not used: a [model] of grok's config.toml sets " + key +
						" and would bill that key instead; remove it there",
				}
			}
		}
	}
	return nil
}

func namesAuthCommand(table turnspine.ConfigTable) bool {
	if table.Sets("auth_provider_command") {
		return true
	}
	for key := range table {
		if namesAuthCommand(table.Table(key)) {
			return true
		}
	}
	return false
}

func (a *Agent) turnHome(env []string) string {
	home := ""
	if a.Home != "" {
		home = filepath.Join(a.Home, ".grok")
	}
	for _, entry := range env {
		if name, value, _ := strings.Cut(entry, "="); name == "GROK_HOME" && strings.TrimSpace(value) != "" {
			home = machine.Expand(strings.TrimSpace(value))
		}
	}
	return home
}

func keepsOwnSignIn(path string) bool {
	if path == "" {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return !errors.Is(err, fs.ErrNotExist)
	}
	var records map[string]json.RawMessage
	return json.Unmarshal(raw, &records) != nil || len(records) > 0
}
