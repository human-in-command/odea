package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

const maxManagedAccountLabelRunes = 100

type ManagedCredentialStatus struct {
	AccountID   int64
	Custody     CredentialCustody
	State       CredentialState
	Fingerprint string
	UpdatedAt   *time.Time
}

func NewManagedToolAccount(ownerUserID int64, provider, label, reference string, key APIKey) (ToolAccount, *Refusal) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	spec, known := ActiveModelCatalog().Provider(provider)
	if !known || !slices.Contains(spec.AccessModes, AccessModeAPIKey) {
		return ToolAccount{}, InvalidInput(apiv3.CodeInvalidField,
			"This provider has no API-key access in Odea.",
			"Choose a provider of the catalog whose access_modes list api_key.",
			apiv3.FieldProblem{Name: "provider", Problem: "no API-key access"})
	}
	label = strings.TrimSpace(label)
	if label == "" || utf8.RuneCountInString(label) > maxManagedAccountLabelRunes {
		return ToolAccount{}, InvalidInput(apiv3.CodeInvalidField,
			fmt.Sprintf("A subscription needs a name of 1 to %d characters.", maxManagedAccountLabelRunes),
			"Give the subscription a short name.",
			apiv3.FieldProblem{Name: "label", Problem: "1 to 100 characters"})
	}
	accountKey := provider + ":odea:" + reference
	if ref := CheckAPIAccountDeclaration(accountKey, label); ref != nil {
		return ToolAccount{}, ref
	}
	if strings.Contains(label, key.Reveal()) {
		return ToolAccount{}, InvalidInput(apiv3.CodeInvalidField,
			"The name of the subscription holds its API key.",
			"Give the subscription a name without the key.",
			apiv3.FieldProblem{Name: "label", Problem: "raw API key is forbidden"})
	}
	return ToolAccount{
		OwnerUserID: ownerUserID, Provider: provider, Label: label, Type: AccountTypeAPI, Key: accountKey,
		BillingTier: BillingTierPaid, ManualOnly: true, AccessMode: AccessModeAPIKey,
		CredentialCustody: CredentialCustodyOdeaManaged, CredentialState: CredentialStateAbsent,
	}, nil
}

func CheckCredentialEntrusted(acc ToolAccount) *Refusal {
	acc = WithSubscriptionAccess(acc)
	if acc.AccessMode == AccessModeAPIKey {
		return nil
	}
	return Conflict(apiv3.CodeInvalidAccount,
		fmt.Sprintf("Subscription %q is not reached with an API key: Odea has no key to keep for it.", acc.Label),
		"Add an API-key subscription for this provider instead.")
}

func CheckCredentialRemovable(acc ToolAccount) *Refusal {
	if acc.CredentialCustody == CredentialCustodyOdeaManaged {
		return nil
	}
	return Conflict(apiv3.CodeInvalidAccount,
		fmt.Sprintf("Odea keeps no key for subscription %q.", acc.Label),
		"Remove the key from the tool or the machine that holds it.")
}

func CheckManagedAccountMerge(acc ToolAccount) *Refusal {
	if acc.CredentialCustody != CredentialCustodyOdeaManaged || acc.CredentialState == CredentialStateAbsent {
		return nil
	}
	return Conflict(apiv3.CodeInvalidAccount,
		"Odea keeps an API key for this subscription: attaching it to another one would erase the key.",
		"Remove the key first, or attach the other subscription to this one.")
}

func ManagedAccountInstallations(acc ToolAccount, installations []Installation, choices map[int64][]InventoryChoice) []int64 {
	linked := make([]int64, 0, len(installations))
	if acc.CredentialCustody != CredentialCustodyOdeaManaged || acc.CredentialState == CredentialStateAbsent || acc.EndedAt != nil {
		return linked
	}
	declared := ReadCapabilities(acc.Capabilities).Machines
	for _, inst := range installations {
		takes, _ := installationTakesAccount(inst, acc)
		if takes && MachineAllowedForAccount(acc, declared[inst.MachineName], choices[inst.MachineID]) {
			linked = append(linked, inst.ID)
		}
	}
	return linked
}
