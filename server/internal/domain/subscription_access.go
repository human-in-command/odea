package domain

import (
	"slices"
	"strings"
)

func (c *ModelCatalog) DefaultAccessMode(provider string) AccessMode {
	spec, ok := c.Provider(provider)
	if !ok || len(spec.AccessModes) == 0 {
		return ""
	}
	return spec.AccessModes[0]
}

func DeriveAccessMode(acc ToolAccount) AccessMode {
	switch strings.ToLower(strings.TrimSpace(acc.Type)) {
	case AccountTypeLocal:
		return AccessModeLocal
	case AccountTypeAPI:
		return AccessModeAPIKey
	}
	key := strings.ToLower(strings.TrimSpace(acc.Key))
	spec, _ := ActiveModelCatalog().Provider(acc.Provider)
	switch {
	case slices.Contains(spec.AccessModes, AccessModeKeyless) &&
		(strings.HasSuffix(key, ":free") || IsDefaultAccountKey(acc.Provider, key) && spec.AccessModes[0] == AccessModeKeyless):
		return AccessModeKeyless
	case strings.Contains(key, ":key:"),
		slices.Contains(spec.AccessModes, AccessModeAPIKey) && !slices.Contains(spec.AccessModes, AccessModeLogin):
		return AccessModeAPIKey
	default:
		return AccessModeLogin
	}
}

func WithSubscriptionAccess(acc ToolAccount) ToolAccount {
	if !acc.AccessMode.Valid() {
		acc.AccessMode = DeriveAccessMode(acc)
	}
	needsCredential := acc.AccessMode == AccessModeLogin || acc.AccessMode == AccessModeAPIKey
	if !acc.CredentialCustody.Valid() {
		acc.CredentialCustody = CredentialCustodyNone
		if needsCredential {
			acc.CredentialCustody = CredentialCustodyExternalTool
		}
	}
	if !acc.CredentialState.Valid() {
		acc.CredentialState = CredentialStateAbsent
		if acc.CredentialCustody == CredentialCustodyExternalTool {
			acc.CredentialState = CredentialStateUnverified
		}
	}
	return acc
}

func AccountPayer(acc ToolAccount) AllowancePayer {
	if EffectiveAccountBillingTier(acc) == BillingTierPaid {
		return AllowancePayerPaid
	}
	return AllowancePayerFree
}

func (c *ModelCatalog) CatalogModelsForAccount(tool string, acc ToolAccount) []string {
	if c == nil {
		return nil
	}
	acc = WithSubscriptionAccess(acc)
	provider := strings.ToLower(strings.TrimSpace(acc.Provider))
	spec, _ := c.Tool(tool)
	toolName := NormalizeToolAlias(tool)
	var ids []string
	for _, modelID := range sortedMapKeys(c.Models) {
		model := c.Models[modelID]
		if model.Disabled || !strings.EqualFold(model.Provider, provider) || slices.Contains(model.RetiredInTools, toolName) {
			continue
		}
		if spec.MultiProvider {
			modelID = provider + "/" + modelID
		}
		if c.OfferModelAllowed(provider, modelID, AccountPayer(acc), acc.AccessMode) {
			ids = append(ids, modelID)
		}
	}
	return ids
}
