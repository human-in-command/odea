package ui

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type decisionDelegationAgentJSON struct {
	ID      int64  `json:"id"`
	Name    string `json:"name"`
	Machine string `json:"machine"`
	Handle  string `json:"handle"`
}

type decisionDelegationMachineJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type decisionDelegationItemJSON struct {
	ID          int64                           `json:"id"`
	Kind        domain.DecisionDelegationKind   `json:"kind"`
	Status      domain.DecisionDelegationStatus `json:"status"`
	Agent       decisionDelegationAgentJSON     `json:"agent"`
	Machines    []decisionDelegationMachineJSON `json:"machines"`
	ExpiresAt   string                          `json:"expires_at"`
	GrantedAt   string                          `json:"granted_at"`
	UpdatedAt   *string                         `json:"updated_at"`
	WithdrawnAt *string                         `json:"withdrawn_at"`
}

type decisionDelegationsListJSON struct {
	Items []decisionDelegationItemJSON `json:"items"`
}

type decisionDelegationWithdrawnJSON struct {
	DelegationID int64  `json:"delegation_id"`
	WithdrawnAt  string `json:"withdrawn_at"`
}

type acceptFreeToolResponseJSON = apiv3.AcceptFreeToolResponse

func formatDecisionDelegationItem(item uiapp.DecisionDelegationView) decisionDelegationItemJSON {
	machines := make([]decisionDelegationMachineJSON, 0, len(item.Machines))
	for _, machineRef := range item.Machines {
		machines = append(machines, decisionDelegationMachineJSON{
			ID:   machineRef.ID,
			Name: machineRef.Name,
		})
	}
	return decisionDelegationItemJSON{
		ID:     item.ID,
		Kind:   item.Kind,
		Status: item.Status,
		Agent: decisionDelegationAgentJSON{
			ID:      item.AgentID,
			Name:    item.AgentName,
			Machine: item.AgentMachineName,
			Handle:  item.AgentHandle,
		},
		Machines:    machines,
		ExpiresAt:   item.ExpiresAt.UTC().Format(time.RFC3339Nano),
		GrantedAt:   item.GrantedAt.UTC().Format(time.RFC3339Nano),
		UpdatedAt:   httpx.NullableTimeStr(item.UpdatedAt),
		WithdrawnAt: httpx.NullableTimeStr(item.WithdrawnAt),
	}
}

func (h *Handler) handleUIListDecisionDelegations(res http.ResponseWriter, req *http.Request) {
	actor, err := h.requireUIOperator(req)
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(res, req) {
		return
	}
	rows, err := h.deps.UI.ListDecisionDelegations(req.Context(), actor)
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	items := make([]decisionDelegationItemJSON, 0, len(rows))
	for _, row := range rows {
		items = append(items, formatDecisionDelegationItem(row))
	}
	httpx.WriteJSON(res, http.StatusOK, decisionDelegationsListJSON{Items: items})
}

func (h *Handler) handleUICreateDecisionDelegation(res http.ResponseWriter, req *http.Request) {
	actor, err := h.requireUIOperator(req)
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	var body createDecisionDelegationBody
	if err := httpx.DecodeJSON(res, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(res, req) {
		return
	}
	created, err := h.deps.UI.CreateDecisionDelegation(req.Context(), actor, uiapp.CreateDecisionDelegationInput{
		AgentRef:   body.Agent,
		Kind:       body.Kind,
		MachineIDs: body.MachineIDs,
		ExpiresAt:  body.ExpiresAt,
	})
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(res, http.StatusCreated, formatDecisionDelegationItem(created))
}

func (h *Handler) handleUIUpdateDecisionDelegation(res http.ResponseWriter, req *http.Request) {
	actor, err := h.requireUIOperator(req)
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	delegationID, err := httpx.ParsePositiveID(req.PathValue("delegation_id"), "delegation_id")
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	var body updateDecisionDelegationBody
	if err := httpx.DecodeJSON(res, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(res, req) {
		return
	}
	input := uiapp.UpdateDecisionDelegationInput{
		DelegationID: delegationID,
	}
	if body.MachineIDs != nil {
		input.HasMachines = true
		input.MachineIDs = *body.MachineIDs
	}
	if body.ExpiresAt != nil {
		input.HasExpiresAt = true
		input.ExpiresAt = *body.ExpiresAt
	}
	updated, err := h.deps.UI.UpdateDecisionDelegation(req.Context(), actor, input)
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(res, http.StatusOK, formatDecisionDelegationItem(updated))
}

func (h *Handler) handleUIWithdrawDecisionDelegation(res http.ResponseWriter, req *http.Request) {
	actor, err := h.requireUIOperator(req)
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	delegationID, err := httpx.ParsePositiveID(req.PathValue("delegation_id"), "delegation_id")
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(res, req) {
		return
	}
	out, err := h.deps.UI.WithdrawDecisionDelegation(req.Context(), actor, delegationID)
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(res, http.StatusOK, decisionDelegationWithdrawnJSON{
		DelegationID: out.DelegationID,
		WithdrawnAt:  out.WithdrawnAt.UTC().Format(time.RFC3339Nano),
	})
}

func (h *Handler) handleAgentAcceptFreeTool(res http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	if ref := domain.ValidateDelegatedToolActor(actor, false); ref != nil {
		httpx.WriteError(res, req, h.deps.Logger, ref)
		return
	}
	var body acceptFreeToolBody
	if err := httpx.DecodeJSON(res, req, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(res, req) {
		return
	}
	accepted, err := h.deps.UI.AcceptDelegatedFreeTool(req.Context(), actor, uiapp.AcceptDelegatedFreeToolInput{
		Machine: body.Machine,
		Tool:    body.Tool,
	})
	if err != nil {
		httpx.WriteError(res, req, h.deps.Logger, err)
		return
	}
	if h.deps.NotifyMachineConfigChanged != nil {
		h.deps.NotifyMachineConfigChanged(req.Context(), accepted.MachineID)
	}
	httpx.WriteJSON(res, http.StatusOK, acceptFreeToolResponseJSON{
		MachineID:    accepted.MachineID,
		Machine:      accepted.Machine,
		Tool:         accepted.Tool,
		State:        accepted.State,
		DecidedBy:    accepted.DecidedBy,
		DecidedAt:    accepted.DecidedAt.UTC().Format(time.RFC3339Nano),
		DelegationID: accepted.DelegationID,
	})
}
