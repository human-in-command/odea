package connector

import (
	"encoding/json"
	"strings"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

func (c *Connector) runCredentialProbe(actionID int64, raw json.RawMessage) *ActionResult {
	params, _ := apiv3.DecodeActionParameters[apiv3.CredentialProbeParameters](raw)
	prober, ok := providerWith[contract.ProbesCredential](c.Providers, params.Provider)
	if !ok {
		return result("rejected", "no light check of an API key for this provider")
	}
	lease, err := c.leaseCredential(contract.CredentialRequest{
		ToolAccountID: params.ToolAccountID, Purpose: apiv3.CredentialLeaseProbe, ActionID: actionID,
	})
	if err != nil {
		return result("failed", err.Error())
	}
	checked := prober.ProbeCredential(lease.Secret)
	done := result("done", checked.Detail)
	done.Data = apiv3.CredentialProbeResult{
		Status: checked.Status, Fingerprint: lease.Fingerprint, Balance: checked.Balance, Detail: checked.Detail,
	}
	return done
}

func providerWith[T any](providers []contract.Provider, name string) (T, bool) {
	for _, provider := range providers {
		if capable, ok := provider.(T); ok && strings.EqualFold(provider.Name(), strings.TrimSpace(name)) {
			return capable, true
		}
	}
	var none T
	return none, false
}
