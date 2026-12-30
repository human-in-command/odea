package auth

import (
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

type adminJournalSignInJSON struct {
	OK      bool   `json:"ok"`
	IP      string `json:"ip"`
	Origin  string `json:"origin"`
	Browser string `json:"browser"`
	Method  string `json:"method"`
	NewIP   bool   `json:"new_ip"`
}

type adminJournalEntryJSON struct {
	ID           int64                   `json:"id"`
	Kind         domain.JournalKind      `json:"kind"`
	At           string                  `json:"at"`
	ActorLogin   *string                 `json:"actor_login"`
	ActorName    *string                 `json:"actor_name"`
	Subject      *string                 `json:"subject"`
	Team         *string                 `json:"team"`
	Organization *string                 `json:"organization"`
	SignIn       *adminJournalSignInJSON `json:"sign_in"`
}

type adminJournalResponseJSON struct {
	Items []adminJournalEntryJSON `json:"items"`
}

func (h *handler) handleAdminJournal(writer http.ResponseWriter, request *http.Request) {
	actor, err := httpx.RequireUIOperator(request)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if !h.ensureAuthService(writer, request) {
		return
	}
	limit := httpx.QueryInt(request, "limit", domain.JournalDefaultLimit)
	if limit <= 0 || limit > domain.JournalMaxLimit {
		limit = domain.JournalDefaultLimit
	}
	entries, err := h.deps.Auth.ReadAdminJournal(request.Context(), actor,
		domain.JournalKind(request.URL.Query().Get("kind")), limit)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	items := make([]adminJournalEntryJSON, 0, len(entries))
	for _, entry := range entries {
		items = append(items, adminJournalEntry(entry))
	}
	httpx.WriteJSON(writer, http.StatusOK, adminJournalResponseJSON{Items: items})
}

func adminJournalEntry(entry domain.JournalEntry) adminJournalEntryJSON {
	out := adminJournalEntryJSON{
		ID:           entry.ID,
		Kind:         entry.Kind,
		At:           entry.At.UTC().Format(time.RFC3339Nano),
		ActorLogin:   httpx.TextOrNil(entry.ActorLogin),
		ActorName:    httpx.TextOrNil(entry.ActorName),
		Subject:      httpx.TextOrNil(entry.Subject),
		Team:         httpx.TextOrNil(entry.Team),
		Organization: httpx.TextOrNil(entry.Organization),
	}
	if signIn := entry.SignIn; signIn != nil {
		out.SignIn = &adminJournalSignInJSON{
			OK: signIn.OK, IP: signIn.IP, Origin: signIn.Origin,
			Browser: signIn.Browser, Method: signIn.Method, NewIP: signIn.NewIP,
		}
	}
	return out
}
