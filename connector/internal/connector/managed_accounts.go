package connector

import (
	"encoding/json"
	"errors"
	"slices"
	"time"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func decodeManagedAccounts(raw []byte) []apiv3.ManagedAccount {
	var served struct {
		ManagedAccounts []apiv3.ManagedAccount `json:"managed_accounts"`
	}
	if len(raw) == 0 || json.Unmarshal(raw, &served) != nil {
		return nil
	}
	return served.ManagedAccounts
}

func (c *Connector) applyManagedAccounts(accounts []apiv3.ManagedAccount) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if slices.Equal(c.managedAccounts, accounts) {
		return false
	}
	c.managedAccounts = accounts
	return true
}

func (c *Connector) servedManagedAccounts() []apiv3.ManagedAccount {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.managedAccounts)
}

func (c *Connector) managedAccountModels(tool contract.Tool) []apiv3.ManagedAccountModels {
	catalog, ok := tool.(contract.MultiAccountCatalog)
	if !ok {
		return nil
	}
	var out []apiv3.ManagedAccountModels
	for _, account := range c.servedManagedAccounts() {
		if !takesManagedKey(tool, account) {
			continue
		}
		models := withoutDefaultModel(catalog.CatalogModelsForAccount(contract.AccountCatalogSpec{
			ToolAccountID: account.ToolAccountID, Provider: account.Provider, AccountKey: account.Key,
			AccountType: string(account.AccountType), AccessMode: account.AccessMode, Payer: account.Payer,
			CredentialCustody: apiv3.CredentialCustodyOdeaManaged,
		}))
		if entry := (apiv3.ManagedAccountModels{ToolAccountID: account.ToolAccountID, Models: rawModels(models)}); len(entry.Models) > 0 {
			out = append(out, entry)
		}
	}
	return out
}

func takesManagedKey(tool contract.Tool, account apiv3.ManagedAccount) bool {
	declared, ok := tool.(contract.AccessCapabilities)
	return ok && slices.Contains(declared.AcceptedAccess(), apiv3.AcceptedAccess{
		Provider: account.Provider, AccessMode: account.AccessMode, Delivery: apiv3.KeyDeliveryPerProcessEnv,
	})
}

func (c *Connector) managedKeyTools(account apiv3.ManagedAccount) []string {
	names := []string{}
	for _, tool := range c.Tools {
		if takesManagedKey(tool, account) {
			names = append(names, tool.Name())
		}
	}
	return names
}

func rawModels(models []contract.CatalogModel) []json.RawMessage {
	var out []json.RawMessage
	for _, model := range modelsView(models) {
		if raw, err := json.Marshal(model); err == nil {
			out = append(out, raw)
		}
	}
	return out
}

func (c *Connector) appendManagedItems(items []AccountItem, keys []string, requests int, read, probe bool) ([]AccountItem, []string, int) {
	if !read {
		return items, keys, requests
	}
	for _, account := range c.servedManagedAccounts() {
		reader, ok := providerWith[contract.ReadsCredentialQuotas](c.Providers, account.Provider)
		if !ok {
			continue
		}
		item := AccountItem{
			Provider: account.Provider, ProviderLabel: providerLabel(c.Providers, account.Provider), Label: account.Label,
			Type: string(account.AccountType), Tools: c.managedKeyTools(account), Identifier: textOrNonePtr(account.Key), State: "confirmed",
			Contract: contract.CONTRACT, Quotas: []AccountQuotaWindow{},
			OrderedCapabilities: OrderedCapabilities{Present: NewOrderedMap[PresentCapability](), Missing: NewOrderedMap[string]()},
		}
		waits := c.postpone(account.Key, time.Now())
		switch {
		case probe || waits:
			item.Deferred = true
			if probe && !waits {
				item.Request = true
				requests++
			}
		default:
			c.readManagedQuotas(reader, account, &item)
		}
		items, keys = append(items, item), append(keys, account.Key)
	}
	return items, keys, requests
}

func (c *Connector) readManagedQuotas(reader contract.ReadsCredentialQuotas, account apiv3.ManagedAccount, item *AccountItem) {
	lease, err := c.leaseCredential(contract.CredentialRequest{ToolAccountID: account.ToolAccountID, Purpose: apiv3.CredentialLeaseQuotaRead})
	if err != nil {
		item.Deferred = true
		return
	}
	quotas, err := reader.ReadCredentialQuotas(lease.Secret)
	if err != nil {
		reason, code := "quotas unreadable", apiv3.QuotaReadReadFailed
		var failure *contract.Failure
		if errors.As(err, &failure) {
			reason = contract.Truncate(failure.Reason, 300)
			if known := apiv3.NormalizeQuotaReadCode(string(failure.Code)); known != "" {
				code = known
			}
		}
		codeText := string(code)
		item.Error, item.ErrorCode = &reason, &codeText
		return
	}
	for _, window := range quotas.Windows {
		item.Quotas = append(item.Quotas, accountQuotaWindow(window))
	}
	item.Plan = textOrNonePtr(quotas.Plan)
	item.Reliability = quotas.Reliability
}

func providerLabel(providers []contract.Provider, name string) string {
	if provider, ok := providerWith[contract.Provider](providers, name); ok {
		return provider.Label()
	}
	return name
}
