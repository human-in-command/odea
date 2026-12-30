package contract_test

import (
	"net/http"
	"testing"
)

func TestB6DecisionDelegationRefusals(t *testing.T) {
	c := newContractClient(t)
	agent := c.declareSession(t, "gemini", uniqueName("b6-agent"), "agora", "delegate")
	grant := map[string]any{
		"agent":       agent.Address,
		"kind":        "accept_free_tool",
		"machine_ids": []int64{1},
		"expires_at":  "2099-01-01T00:00:00Z",
	}

	for _, auth := range []reqOpt{c.authSession(agent.IDStr), c.authMachine()} {
		c.do(t, http.MethodPost, "/api/v3/ui/decision-delegations", auth, withJSON(t, grant)).
			RequireErrorEnvelope(t, http.StatusForbidden, "")
		c.do(t, http.MethodPatch, "/api/v3/ui/decision-delegations/1", auth, withJSON(t, map[string]any{"expires_at": "2099-01-01T00:00:00Z"})).
			RequireErrorEnvelope(t, http.StatusForbidden, "")
		c.do(t, http.MethodDelete, "/api/v3/ui/decision-delegations/1", auth).
			RequireErrorEnvelope(t, http.StatusForbidden, "")
	}

	c.do(t, http.MethodPost, "/api/v3/machines/tools/accept",
		c.authSession(agent.IDStr),
		withJSON(t, map[string]any{"tool": "tool-a"}),
	).RequireErrorEnvelope(t, http.StatusForbidden, "delegation_required")
}
