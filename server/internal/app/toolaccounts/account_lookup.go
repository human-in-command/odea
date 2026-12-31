package toolaccounts

import (
	"fmt"
	"strings"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func validateInstallationAccountInput(ai InstallationAccountInput, idx int, tool string) (string, string, error) {
	prov := strings.ToLower(strings.TrimSpace(ai.Provider))
	if prov == "" {
		prov = domain.ProviderOfTool(tool)
	}
	if prov == "" {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].provider is required for tool %q.", idx, tool),
			"Provide a non-empty provider for each entry in accounts[].",
			apiv3.FieldProblem{Name: "accounts", Problem: "provider is required"},
		)
	}
	accType := strings.ToLower(strings.TrimSpace(ai.AccountType))
	if accType == "" {
		accType = domain.AccountTypeSubscription
	}
	if !domain.IsValidAccountType(accType) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].account_type %q is invalid.", idx, ai.AccountType),
			"Use subscription, api, or local.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid account_type"},
		)
	}
	if accType == domain.AccountTypeAPI {
		if ref := domain.CheckAPIAccountDeclaration(ai.AccountKey, ai.AccountLabel); ref != nil {
			return "", "", ref
		}
	}
	if strings.TrimSpace(string(ai.BillingTier)) != "" && !domain.IsValidBillingTier(string(ai.BillingTier)) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].billing_tier %q is invalid.", idx, ai.BillingTier),
			"Use local, free, or paid.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid billing_tier"},
		)
	}
	if ai.MaxSlots != nil && *ai.MaxSlots <= 0 {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].max_slots must be positive.", idx),
			"Provide a positive integer for max_slots or omit it.",
			apiv3.FieldProblem{Name: "accounts", Problem: "max_slots must be positive"},
		)
	}
	if ai.AvailableSlots != nil && *ai.AvailableSlots < 0 {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].available_slots must be non-negative.", idx),
			"Provide a non-negative integer for available_slots or omit it.",
			apiv3.FieldProblem{Name: "accounts", Problem: "available_slots must be non-negative"},
		)
	}
	if !domain.IsValidInstallationAccountStatus(ai.Status) {
		return "", "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("accounts[%d].status %q is invalid.", idx, ai.Status),
			"Use ready, busy, or offline.",
			apiv3.FieldProblem{Name: "accounts", Problem: "invalid status"},
		)
	}
	return prov, accType, nil
}

func FindOwnerAccountByID(accounts []domain.ToolAccount, id int64) (domain.ToolAccount, bool) {
	for _, a := range accounts {
		if a.ID == id {
			return a, true
		}
	}
	return domain.ToolAccount{}, false
}

func DeclaredModelsForAccount(inst domain.Installation, accountID int64) []string {
	var ids []string
	for _, ia := range inst.Accounts {
		if ia.ToolAccountID == accountID {
			ids = append(ids, domain.ExtractDeclaredModelIDsFromArray(ia.Models)...)
		}
	}
	return ids
}

func IsAPIKeyAccount(acc domain.ToolAccount) bool {
	return domain.IsAPIAccount(acc) || acc.CredentialCustody == domain.CredentialCustodyOdeaManaged
}
