package ui

import (
	"context"
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

// The owner's data marks (domain/data_marks.go): what they say of a subscription and of
// a project. Only the signed-in human sets or lifts one.

// accountMarks is what the owner says of one of their subscriptions.
type accountMarks = uiports.AccountMarks

// toolAccountMarksResponse is the answer of POST /api/v3/ui/tool-accounts/{account_id}/marks.
// Every field is always present; none are nullable or optional.
type toolAccountMarksResponse struct {
	AccountID  int64          `json:"account_id"`
	Supervised bool           `json:"supervised"`
	ZDR        domain.ZDRMark `json:"zdr"`
}

// LoadAccountMarks reads the marks of an owner's subscriptions, those of every owner
// with all.
func (h *Handler) LoadAccountMarks(ctx context.Context, ownerUserID int64, all bool) (map[int64]accountMarks, error) {
	if h.deps.UI == nil {
		return nil, fmt.Errorf("ui service not configured")
	}
	return h.deps.UI.LoadAccountMarks(ctx, ownerUserID, all)
}

// HandleUISetToolAccountMarks sets or lifts the marks of a subscription; a field left
// out keeps its mark.
func (h *Handler) HandleUISetToolAccountMarks(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	accountID, err := httpx.ParsePositiveID(r.PathValue("account_id"), "account_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		ZDR        *string `json:"zdr"`
		Supervised *bool   `json:"supervised"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if h.deps.UI == nil {
		httpx.WriteError(w, r, h.deps.Logger, fmt.Errorf("ui service not configured"))
		return
	}
	m, err := h.deps.UI.SetToolAccountMarks(r.Context(), actor, accountID, body.ZDR, body.Supervised)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toolAccountMarksResponse{
		AccountID:  accountID,
		Supervised: m.Supervised,
		ZDR:        domain.ZDRMark(m.ZDR.Wire()),
	})
}
