package httpapi

import (
	"context"
	"fmt"
	"net/http"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// The owner's data marks (domain/data_marks.go): what they say of a subscription and of
// a project. Only the signed-in human sets or lifts one.

// accountMarks is what the owner says of one of their subscriptions.
type accountMarks = ports.AccountMarks

// toolAccountMarksResponse is the answer of POST /api/v3/ui/tool-accounts/{account_id}/marks.
// Every field is always present; none are nullable or optional.
type toolAccountMarksResponse struct {
	AccountID  int64          `json:"account_id"`
	Supervised bool           `json:"supervised"`
	ZDR        domain.ZDRMark `json:"zdr"`
}

// loadAccountMarks reads the marks of an owner's subscriptions, those of every owner
// with all.
func (rt *Router) loadAccountMarks(ctx context.Context, ownerUserID int64, all bool) (map[int64]accountMarks, error) {
	if rt.deps.UI == nil {
		return nil, fmt.Errorf("ui service not configured")
	}
	return rt.deps.UI.LoadAccountMarks(ctx, ownerUserID, all)
}

// handleUISetToolAccountMarks sets or lifts the marks of a subscription; a field left
// out keeps its mark.
func (rt *Router) handleUISetToolAccountMarks(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	accountID, err := httpx.ParsePositiveID(r.PathValue("account_id"), "account_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		ZDR        *string `json:"zdr"`
		Supervised *bool   `json:"supervised"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if rt.deps.UI == nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("ui service not configured"))
		return
	}
	m, err := rt.deps.UI.SetToolAccountMarks(r.Context(), actor, accountID, body.ZDR, body.Supervised)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, toolAccountMarksResponse{
		AccountID:  accountID,
		Supervised: m.Supervised,
		ZDR:        domain.ZDRMark(m.ZDR.Wire()),
	})
}

func (rt *Router) handleSetClientZDR(w http.ResponseWriter, r *http.Request) {
	if !rt.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		ClientZDR *bool `json:"client_zdr"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if body.ClientZDR == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "client_zdr boolean is required.", "Send {\"client_zdr\": true} or {\"client_zdr\": false}."))
		return
	}
	view, err := rt.deps.Projects.SetClientZDR(r.Context(), actor, repoID, *body.ClientZDR)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rt.enrichProjectItemJSON(r.Context(), view, true))
}

func (rt *Router) handleSetNoSupervised(w http.ResponseWriter, r *http.Request) {
	if !rt.requireProjectsService(w, r) {
		return
	}
	actor, _ := httpx.ActorFromContext(r.Context())
	repoID, err := httpx.ParsePositiveID(r.PathValue("repo_id"), "repo_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		NoSupervised *bool `json:"no_supervised"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if body.NoSupervised == nil {
		httpx.WriteError(w, r, rt.deps.Logger, domain.InvalidInput(apiv3.CodeInvalidField, "no_supervised boolean is required.", "Send {\"no_supervised\": true} or {\"no_supervised\": false}."))
		return
	}
	view, err := rt.deps.Projects.SetNoSupervised(r.Context(), actor, repoID, *body.NoSupervised)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rt.enrichProjectItemJSON(r.Context(), view, true))
}
