package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

var rawAPIKeyPrefixes = []string{
	"aiza",
	"sk-",
	"sk_",
	"gsk_",
	"xai-",
	"akia",
	"ghp_",
	"gho_",
	"bearer ",
}

func IsAPIAccount(acc ToolAccount) bool {
	return strings.EqualFold(strings.TrimSpace(acc.Type), AccountTypeAPI)
}

func IsAutoPickableAccount(acc ToolAccount) bool {
	return !IsAPIAccount(acc) || !acc.ManualOnly && !BillsAtZero(acc)
}

func LooksLikeRawAPIKey(raw string) bool {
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

func CheckAPIAccountDeclaration(key, label string) *Refusal {
	trimmedKey := strings.TrimSpace(key)
	if trimmedKey == "" {
		return InvalidInput(
			apiv3.CodeInvalidField,
			"An API-key subscription must declare a non-secret fingerprint key.",
			"Provide a fingerprint key such as '<provider>:api:<fingerprint>' in account_key/identifier.",
			apiv3.FieldProblem{Name: "account_key", Problem: "required for api account"},
		)
	}
	if LooksLikeRawAPIKey(trimmedKey) {
		return InvalidInput(
			apiv3.CodeInvalidField,
			"An API-key subscription declaration must never contain a raw API key.",
			"Replace the raw secret with a non-secret fingerprint key such as '<provider>:api:<fingerprint>'.",
			apiv3.FieldProblem{Name: "account_key", Problem: "raw API key is forbidden"},
		)
	}
	if LooksLikeRawAPIKey(label) {
		return InvalidInput(
			apiv3.CodeInvalidField,
			"An API-key subscription label must never contain a raw API key.",
			"Use a descriptive label without secret key material.",
			apiv3.FieldProblem{Name: "label", Problem: "raw API key is forbidden"},
		)
	}
	return nil
}

func ExplicitAccountNotFoundRefusal(accountID int64) *Refusal {
	return NotFound(
		apiv3.CodeUnknownAccount,
		fmt.Sprintf("Tool account #%d was not found.", accountID),
		"Choose an existing subscription or API-key account belonging to your account.",
	).WithResource("tool_account", accountID)
}

func ExplicitAccountNotBoundRefusal(acc ToolAccount, machineName, tool string) *Refusal {
	label := strings.TrimSpace(acc.Label)
	if label == "" {
		label = strings.TrimSpace(acc.Provider)
	}
	prov := strings.ToLower(strings.TrimSpace(acc.Provider))
	toolName := strings.TrimSpace(tool)
	why := fmt.Sprintf("Subscription %q (%s) is not available for %s on machine %q.", label, prov, toolName, strings.TrimSpace(machineName))
	if toolName == "" {
		why = fmt.Sprintf("Subscription %q (%s) is not bound to any tool installation on machine %q.", label, prov, strings.TrimSpace(machineName))
	}
	return Conflict(
		apiv3.CodeInvalidAccount,
		why,
		"Bind the account to the target tool installation on that machine or choose another machine/tool.",
	).WithLaunchDetails(apiv3.LaunchRefusalDetails{
		AccountID: new(acc.ID),
		Provider:  new(prov),
		Label:     new(label),
		Machine:   new(strings.TrimSpace(machineName)),
		Tool:      new(toolName),
	})
}

func ExplicitAccountRequiredRefusal(machineName, tool, model string) *Refusal {
	return Conflict(
		apiv3.CodeExplicitAccountRequired,
		fmt.Sprintf("Model %q on %s (%s) is only served by an API-key subscription in Manual mode, which must be requested explicitly.", strings.TrimSpace(model), strings.TrimSpace(tool), strings.TrimSpace(machineName)),
		"Specify tool_account_id to target the API-key subscription explicitly, choose a model served by another subscription, or ask the owner to switch it to Auto.",
	).WithLaunchDetails(apiv3.LaunchRefusalDetails{
		Machine: new(strings.TrimSpace(machineName)),
		Tool:    new(strings.TrimSpace(tool)),
	})
}

func BillsAtZeroRefusal(acc ToolAccount, machineName, tool string) *Refusal {
	label := strings.TrimSpace(acc.Label)
	if label == "" {
		label = strings.TrimSpace(acc.Provider)
	}
	prov := strings.ToLower(strings.TrimSpace(acc.Provider))
	return Conflict(
		apiv3.CodeExplicitAccountRequired,
		fmt.Sprintf("API-key subscription %q (%s) bills once at zero, so Odea never picks it on its own.", label, prov),
		fmt.Sprintf("Name it in the launch with its model (--account %d --model <id>), or choose a model served by another subscription.", acc.ID),
	).WithLaunchDetails(apiv3.LaunchRefusalDetails{
		AccountID: new(acc.ID),
		Provider:  new(prov),
		Label:     new(label),
		Machine:   new(strings.TrimSpace(machineName)),
		Tool:      new(strings.TrimSpace(tool)),
	})
}

const explicitAccountModelHints = 5

func ExplicitAccountModelRequiredRefusal(acc ToolAccount, machineName, tool string, declared []string) *Refusal {
	label := strings.TrimSpace(acc.Label)
	if label == "" {
		label = strings.TrimSpace(acc.Provider)
	}
	prov := strings.ToLower(strings.TrimSpace(acc.Provider))
	models := make([]string, 0, explicitAccountModelHints)
	for _, id := range declared {
		if len(models) < explicitAccountModelHints && !IsToolOwnPick(id) && !slices.Contains(models, id) {
			models = append(models, id)
		}
	}
	whatToDo := "Run the launch again with --model <id> (odea machines lists the models)."
	if len(models) > 0 {
		whatToDo = fmt.Sprintf("Run the launch again with --model <id>, for example one of: %s (odea machines lists the models).", strings.Join(models, ", "))
	}
	return Conflict(
		apiv3.CodeExplicitAccountModelRequired,
		fmt.Sprintf("API-key subscription %q (%s) is billed per use: its model must be named when the account is requested.", label, prov),
		whatToDo,
	).WithLaunchDetails(apiv3.LaunchRefusalDetails{
		AccountID: new(acc.ID),
		Provider:  new(prov),
		Label:     new(label),
		Machine:   new(strings.TrimSpace(machineName)),
		Tool:      new(strings.TrimSpace(tool)),
	})
}

func AccountCredentialUnavailableRefusal(acc ToolAccount, machineName, tool, cause string) *Refusal {
	label := strings.TrimSpace(acc.Label)
	if label == "" {
		label = strings.TrimSpace(acc.Provider)
	}
	prov := strings.ToLower(strings.TrimSpace(acc.Provider))
	why := fmt.Sprintf("API-key subscription %q (%s) cannot be used on machine %q: its key is missing or refused.", label, prov, strings.TrimSpace(machineName))
	if strings.TrimSpace(cause) != "" {
		why = fmt.Sprintf("API-key subscription %q (%s) cannot be used on machine %q: %s.", label, prov, strings.TrimSpace(machineName), strings.TrimSpace(cause))
	}
	return Conflict(
		apiv3.CodeAccountCredentialUnavailable,
		why,
		"Check that the API key is present and valid on the target machine, or choose another subscription explicitly.",
	).WithLaunchDetails(apiv3.LaunchRefusalDetails{
		AccountID: new(acc.ID),
		Provider:  new(prov),
		Label:     new(label),
		Machine:   new(strings.TrimSpace(machineName)),
		Tool:      new(strings.TrimSpace(tool)),
	})
}

func CheckExplicitAccountLaunch(acc ToolAccount, machineName, tool, model string, quotas []QuotaWindow, now time.Time) *Refusal {
	if acc.Suspended {
		return SuspendedRefusal(acc.Provider, tool)
	}
	if mach := strings.TrimSpace(machineName); mach != "" && acc.CredentialCustody != CredentialCustodyOdeaManaged {
		if machDecl, ok := ReadAccountMachine(ReadCapabilities(acc.Capabilities).Machines[mach]); ok {
			errCode := apiv3.NormalizeQuotaReadCode(machDecl.ErrorCode)
			switch errCode {
			case apiv3.QuotaReadAuthFailed:
				return AccountCredentialUnavailableRefusal(acc, mach, tool, machineErrorText(machDecl))
			case apiv3.QuotaReadRateLimited:
				return Conflict(
					apiv3.CodeAccountExhausted,
					fmt.Sprintf("API-key subscription %q (%s) is rate-limited or exhausted on machine %q.", strings.TrimSpace(acc.Label), strings.ToLower(strings.TrimSpace(acc.Provider)), mach),
					"Wait until the rate limit clears or choose another subscription explicitly.",
				).WithLaunchDetails(apiv3.LaunchRefusalDetails{
					AccountID: new(acc.ID),
					Provider:  new(strings.ToLower(strings.TrimSpace(acc.Provider))),
					Label:     new(strings.TrimSpace(acc.Label)),
					Machine:   new(mach),
					Tool:      new(strings.TrimSpace(tool)),
				})
			}
			if strings.EqualFold(strings.TrimSpace(machDecl.State), "excluded") {
				return AccountCredentialUnavailableRefusal(acc, mach, tool, "excluded on machine")
			}
		}
	}
	return CheckAccountNotExhausted(acc, tool, model, quotas, now)
}

func TakesProviderUsageFallback(acc ToolAccount, providerAccounts int) bool {
	return providerAccounts <= 1 && !IsAPIAccount(acc)
}
