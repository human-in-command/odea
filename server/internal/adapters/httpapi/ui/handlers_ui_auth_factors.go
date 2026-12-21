package ui

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
)

// authFactorItem is one item of GET /api/v3/ui/auth-factors: either a
// stored authFactor or the no-DB authFactorFallback.
type authFactorItem interface {
	isUIAuthFactorItem()
}

// authFactor is one row of GET /api/v3/ui/auth-factors. label and synced
// appear only for passkeys (label is "" when the stored label is null);
// last_used_at is present and null when the factor was never used.
type authFactor struct {
	ID         int64   `json:"id"`
	Kind       string  `json:"kind"`
	Label      *string `json:"label,omitempty"`
	Synced     *bool   `json:"synced,omitempty"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
}

func (authFactor) isUIAuthFactorItem() {}

// authFactorFallback is the single item served when no database is
// configured: exactly {"kind":"code"}.
type authFactorFallback struct {
	Kind string `json:"kind"`
}

func (authFactorFallback) isUIAuthFactorItem() {}

// authFactorsResponse is the top-level answer of GET /api/v3/ui/auth-factors.
type authFactorsResponse struct {
	Items             []authFactorItem `json:"items"`
	PasskeysAvailable bool             `json:"passkeys_available"`
	Domain            string           `json:"domain"`
}

// passkeyData is the stored JSON of a passkey factor; only backed_up is read.
type passkeyData struct {
	BackedUp bool `json:"backed_up"`
}

// authFactorItem builds one factor entry; label and synced are set only for
// passkeys, and synced comes from the factor's backed_up flag.
func buildAuthFactorItem(id int64, kind string, label *string, rawData []byte, createdAt time.Time, lastUsedAt *time.Time) authFactor {
	item := authFactor{
		ID:        id,
		Kind:      kind,
		CreatedAt: createdAt.UTC().Format(time.RFC3339Nano),
	}
	if lastUsedAt != nil {
		s := lastUsedAt.UTC().Format(time.RFC3339Nano)
		item.LastUsedAt = &s
	}
	if kind == "passkey" {
		l := httpx.DerefStrPtr(label)
		item.Label = &l
		s := passkeyBackedUp(rawData)
		item.Synced = &s
	}
	return item
}

// passkeyBackedUp reads the backed_up flag of a passkey's JSON data. A
// missing or non-boolean backed_up is false, never an error.
func passkeyBackedUp(rawData []byte) bool {
	if len(rawData) == 0 {
		return false
	}
	var p passkeyData
	if json.Unmarshal(rawData, &p) != nil {
		return false
	}
	return p.BackedUp
}

func (h *Handler) handleUIAuthFactors(w http.ResponseWriter, r *http.Request) {
	actor, err := h.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]authFactorItem, 0)
	if h.deps.UI != nil {
		factors, err := h.deps.UI.ListAuthFactors(r.Context(), actor)
		if err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
		for _, f := range factors {
			items = append(items, buildAuthFactorItem(f.ID, f.Kind, f.Label, f.RawData, f.CreatedAt, f.LastUsedAt))
		}
	} else {
		items = append(items, authFactorFallback{Kind: "code"})
	}
	w.Header().Set("Cache-Control", "no-store")
	var passkeysAvail bool
	if h.deps.PasskeysAvailable != nil {
		passkeysAvail = h.deps.PasskeysAvailable(r)
	}
	var domainVal string
	if h.deps.EffectivePasskeyRPID != nil {
		domainVal = h.deps.EffectivePasskeyRPID(r)
	}
	if !passkeysAvail && strings.TrimSpace(h.deps.PasskeyRPID) == "" {
		domainVal = ""
	}
	httpx.WriteJSON(w, http.StatusOK, authFactorsResponse{
		Items:             items,
		PasskeysAvailable: passkeysAvail,
		Domain:            domainVal,
	})
}
