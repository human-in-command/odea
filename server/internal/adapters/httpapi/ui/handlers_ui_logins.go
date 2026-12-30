package ui

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// loginItem is one sign-in record in GET /api/v3/ui/logins. display_name,
// login and seen_at are null when unset.
type loginItem struct {
	CreatedBy   *string `json:"created_by,omitempty"`
	At          string  `json:"at"`
	Browser     string  `json:"browser"`
	DisplayName *string `json:"display_name"`
	ID          int64   `json:"id"`
	IP          string  `json:"ip"`
	Login       *string `json:"login"`
	Method      string  `json:"method"`
	NewIP       bool    `json:"new_ip"`
	OK          bool    `json:"ok"`
	Origin      string  `json:"origin"`
	SeenAt      *string `json:"seen_at"`
}

// loginsResponse is GET /api/v3/ui/logins. items is always [] (never null).
type loginsResponse struct {
	All   bool        `json:"all"`
	Items []loginItem `json:"items"`
}

// loginSeenResponse is POST /api/v3/ui/logins/{login_id}/seen. All fields are
// always present.
type loginSeenResponse struct {
	ID int64 `json:"id"`
	OK bool  `json:"ok"`
}

func (h *Handler) handleUILogins(response http.ResponseWriter, request *http.Request) {
	actor, err := h.requireUIOperator(request)
	if err != nil {
		httpx.WriteError(response, request, h.deps.Logger, err)
		return
	}
	limit := httpx.QueryInt(request, "limit", 100)
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	scope := request.URL.Query().Get("scope")
	if scope != "" && scope != "mine" {
		httpx.WriteError(response, request, h.deps.Logger, domain.NewRefusal(http.StatusBadRequest, apiv3.CodeInvalidField,
			"scope must be \"mine\" when set.", "Send scope=mine, or leave scope out.").
			WithFields(apiv3.FieldProblem{Name: "scope", Problem: "must be \"mine\""}))
		return
	}
	if !h.EnsureUIService(response, request) {
		return
	}
	ownOnly := scope == "mine"
	rows, err := h.deps.UI.ListUILogins(request.Context(), actor, ownOnly, limit)
	if err != nil {
		httpx.WriteError(response, request, h.deps.Logger, err)
		return
	}
	items := make([]loginItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, loginItem{
			ID:          row.ID,
			At:          row.At.UTC().Format(time.RFC3339Nano),
			OK:          row.OK,
			Login:       httpx.TextOrNil(row.Login),
			DisplayName: httpx.TextOrNil(row.DisplayName),
			IP:          row.IP,
			Origin:      row.Origin,
			Browser:     row.Browser,
			NewIP:       row.NewIP,
			Method:      row.Method,
			CreatedBy:   httpx.TextOrNil(row.CreatedBy),
			SeenAt:      httpx.TimeTextOrNil(row.SeenAt),
		})
	}
	httpx.WriteJSON(response, http.StatusOK, loginsResponse{
		Items: items,
		All:   actor.CanAdmin() && !ownOnly,
	})
}

func (h *Handler) handleUILoginSeen(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	loginID, err := httpx.ParsePositiveID(r.PathValue("login_id"), "login_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if !h.EnsureUIService(w, r) {
		return
	}
	if err := h.deps.UI.MarkUILoginSeen(r.Context(), actor, loginID); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, loginSeenResponse{OK: true, ID: loginID})
}
