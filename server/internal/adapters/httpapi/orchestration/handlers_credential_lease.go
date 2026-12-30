package orchestration

import (
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func (h *Handler) handleConnectorCredentialLease(resp http.ResponseWriter, req *http.Request) {
	resp.Header().Set("Cache-Control", "no-store")
	actor, ok := httpx.RequireConnectorMachine(resp, req, h.deps.Logger)
	if !ok {
		return
	}
	accountID, err := httpx.ParsePositiveID(req.PathValue("account_id"), "account_id")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	var body apiv3.CredentialLeaseRequest
	if err := httpx.DecodeJSON(resp, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	lease, err := h.deps.Orchestration.LeaseToolAccountCredential(req.Context(), actor, accountID, body)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, apiv3.CredentialLeaseResponse{
		Credential:  lease.Key.Reveal(),
		Fingerprint: lease.Fingerprint,
	})
}

func managedAccountsToJSON(accounts []domain.ToolAccount) []apiv3.ManagedAccount {
	out := make([]apiv3.ManagedAccount, 0, len(accounts))
	for _, acc := range accounts {
		out = append(out, apiv3.ManagedAccount{
			ToolAccountID: acc.ID,
			Provider:      acc.Provider,
			Key:           acc.Key,
			Label:         acc.Label,
			AccountType:   apiv3.ToolAccountType(acc.Type),
			AccessMode:    acc.AccessMode,
			Payer:         domain.AccountPayer(acc),
		})
	}
	return out
}
