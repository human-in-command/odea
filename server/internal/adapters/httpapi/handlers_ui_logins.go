package httpapi

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
)

// uiLoginItem is one sign-in record in GET /api/v3/ui/logins. display_name,
// login and seen_at are null when unset.
type uiLoginItem struct {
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

// uiLoginsResponse is GET /api/v3/ui/logins. items is always [] (never null).
type uiLoginsResponse struct {
	All   bool          `json:"all"`
	Items []uiLoginItem `json:"items"`
}

// uiLoginSeenResponse is POST /api/v3/ui/logins/{login_id}/seen. All fields are
// always present.
type uiLoginSeenResponse struct {
	ID int64 `json:"id"`
	OK bool  `json:"ok"`
}

func (rt *Router) handleUILogins(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	limit := httpx.QueryInt(r, "limit", 100)
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	rows, err := rt.deps.UI.ListUILogins(r.Context(), actor, limit)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	items := make([]uiLoginItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, uiLoginItem{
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
			SeenAt:      httpx.TimeTextOrNil(row.SeenAt),
		})
	}
	httpx.WriteJSON(w, http.StatusOK, uiLoginsResponse{
		Items: items,
		All:   actor.CanAdmin(),
	})
}

func (rt *Router) handleUILoginSeen(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	loginID, err := httpx.ParsePositiveID(r.PathValue("login_id"), "login_id")
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	if !rt.ensureUIService(w, r) {
		return
	}
	if err := rt.deps.UI.MarkUILoginSeen(r.Context(), actor, loginID); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, uiLoginSeenResponse{OK: true, ID: loginID})
}
