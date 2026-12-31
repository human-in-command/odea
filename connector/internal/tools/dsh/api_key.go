package dsh

import (
	"errors"
	"fmt"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/apiv3"
)

var providerExtraEnvVars = map[string][]string{
	"anthropic": {"ANTHROPIC_AUTH_TOKEN", "ANTHROPIC_OAUTH_TOKEN"},
	"google":    {"GOOGLE_API_KEY", "GOOGLE_GENERATIVE_AI_API_KEY"},
}

const redactedKey = "[redacted]"

func isAPIAccountType(accountType string) bool {
	return strings.EqualFold(strings.TrimSpace(accountType), string(apiv3.ToolAccountTypeAPI))
}

func (a *Agent) WireAccountSecrets(
	resolve func(provider, accountKey string) (contract.AccountSecret, error),
	hasProvider func(provider string) bool,
) {
	a.Mu.Lock()
	a.resolveSecret = resolve
	a.hasAPIAccounts = hasProvider
	a.Mu.Unlock()
}

func (a *Agent) CatalogModelsForAccount(spec contract.AccountCatalogSpec) []contract.CatalogModel {
	if !spec.OdeaManaged() && isAPIAccountType(spec.AccountType) {
		if _, _, err := a.resolveAPISecret(spec.Provider, spec.AccountKey); err != nil {
			return nil
		}
	}
	return a.catalogFor(spec.Provider, spec.FreeOnly())
}

func keyEnvVars(wanted func(route string) bool) []string {
	var names []string
	for route, vars := range routeEnvVars {
		if wanted(route) {
			names = append(names, vars...)
			names = append(names, providerExtraEnvVars[route]...)
		}
	}
	return names
}

func (a *Agent) resolveAPISecret(provider, accountKey string) (string, contract.AccountSecret, error) {
	refuse := func(code, format string, args ...any) (string, contract.AccountSecret, error) {
		return "", contract.AccountSecret{}, &contract.AccountSecretError{
			Code:   code,
			Reason: "authentication required: " + fmt.Sprintf(format, args...),
		}
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	accountKey = strings.TrimSpace(accountKey)
	if provider == "" {
		return refuse(contract.SecretUnknownAccount, "API-key launch requires a provider")
	}
	vars := routeEnvVars[provider]
	if len(vars) == 0 {
		return refuse(contract.SecretUnknownAccount, "provider %s has no API key environment variable in dsh", provider)
	}
	if accountKey == "" {
		return refuse(contract.SecretUnknownAccount, "API-key session for %s requires account_key", provider)
	}
	a.Mu.Lock()
	resolve := a.resolveSecret
	a.Mu.Unlock()
	if resolve == nil {
		return refuse(contract.SecretMissing, "API key resolver is not configured for %s", provider)
	}
	secret, err := resolve(provider, accountKey)
	if err != nil {
		return "", contract.AccountSecret{}, err
	}
	if secret.Empty() {
		return refuse(contract.SecretMissing, "API key for %s is empty", provider)
	}
	return vars[0], secret, nil
}

func withoutEnvKeys(env, names []string, caseInsensitive bool) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		dropped := false
		for _, name := range names {
			dropped = dropped || key == name || caseInsensitive && strings.EqualFold(key, name)
		}
		if !dropped {
			out = append(out, entry)
		}
	}
	return out
}

func (a *Agent) sessionEnv(
	extra map[string]string,
	role, provider, accountKey, accountType string,
	sup ...[2]string,
) ([]string, error) {
	a.Mu.Lock()
	hasProvider := a.hasAPIAccounts
	a.Mu.Unlock()
	isAPI := isAPIAccountType(accountType)
	drop := keyEnvVars(func(route string) bool { return isAPI || hasProvider != nil && hasProvider(route) })
	env := withoutEnvKeys(a.turnEnv(extra, role, sup...), drop, a.Goos == "windows")
	if isAPI {
		envVar, secret, err := a.resolveAPISecret(provider, accountKey)
		if err != nil {
			return nil, err
		}
		env = append(env, envVar+"="+secret.Reveal())
	}
	return a.routeEnv(env, provider)
}

func secretRefusal(err error) error {
	var secretErr *contract.AccountSecretError
	if errors.As(err, &secretErr) {
		return contract.NewCodedRefusal(apiv3.CodeAccountCredentialUnavailable, "%v", err)
	}
	return turnspine.CredentialLaunchError(err)
}

func (a *Agent) secretMasker(conv *conversation) func(string) string {
	keep := func(text string) string { return text }
	a.Mu.Lock()
	provider, accountKey, accountType := conv.SpineProvider(), conv.SpineAccountKey(), conv.SpineAccountType()
	a.Mu.Unlock()
	if !isAPIAccountType(accountType) {
		return keep
	}
	_, secret, err := a.resolveAPISecret(provider, accountKey)
	if err != nil {
		return keep
	}
	return func(text string) string { return strings.ReplaceAll(text, secret.Reveal(), redactedKey) }
}
