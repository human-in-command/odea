package connector

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/contract"
	"odea/shared/apiv3"
)

const credentialLeaseTimeout = 15 * time.Second

func (c *Connector) wireTurnCredentials() {
	for _, tool := range c.Tools {
		if consumer, ok := tool.(contract.TurnCredentialConsumer); ok {
			consumer.WireTurnCredentials(c.leaseCredential)
		}
	}
}

func (c *Connector) leaseCredential(request contract.CredentialRequest) (contract.LeasedCredential, error) {
	path := fmt.Sprintf("/api/v3/connector/tool-accounts/%d/credential-lease", request.ToolAccountID)
	raw, err := c.CallRaw(http.MethodPost, path, apiv3.CredentialLeaseRequest{
		Purpose: request.Purpose, ActionID: request.ActionID, SessionID: request.SessionID, Tool: request.Tool,
	}, credentialLeaseTimeout, 0)
	var refusal *api.Refusal
	switch {
	case errors.As(err, &refusal) && finalLeaseRefusal(refusal.Code):
		return contract.LeasedCredential{}, &contract.CredentialRefusal{Reason: "API key unavailable: " + refusal.Why()}
	case err != nil:
		return contract.LeasedCredential{}, contract.NewFailure("API key not received from Odea: %v", err)
	}
	var lease apiv3.CredentialLeaseResponse
	if json.Unmarshal(raw, &lease) != nil || lease.Credential == "" {
		return contract.LeasedCredential{}, contract.NewFailure("API key not received from Odea: unreadable answer")
	}
	return contract.LeasedCredential{Secret: contract.NewAccountSecret(lease.Credential), Fingerprint: lease.Fingerprint}, nil
}

func finalLeaseRefusal(status int) bool {
	return slices.Contains([]int{http.StatusForbidden, http.StatusNotFound, http.StatusConflict, http.StatusUnprocessableEntity}, status)
}
