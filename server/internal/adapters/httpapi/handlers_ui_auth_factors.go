package httpapi

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	authhttp "odea/server/internal/adapters/httpapi/auth"
	"odea/server/internal/adapters/httpapi/httpx"
)

// uiAuthFactorItem is one item of GET /api/v3/ui/auth-factors: either a
// stored uiAuthFactor or the no-DB uiAuthFactorFallback.
type uiAuthFactorItem interface {
	isUIAuthFactorItem()
}

// uiAuthFactor is one row of GET /api/v3/ui/auth-factors. label and synced
// appear only for passkeys (label is "" when the stored label is null);
// last_used_at is present and null when the factor was never used.
type uiAuthFactor struct {
	ID         int64   `json:"id"`
	Kind       string  `json:"kind"`
	Label      *string `json:"label,omitempty"`
	Synced     *bool   `json:"synced,omitempty"`
	CreatedAt  string  `json:"created_at"`
	LastUsedAt *string `json:"last_used_at"`
}

func (uiAuthFactor) isUIAuthFactorItem() {}

// uiAuthFactorFallback is the single item served when no database is
// configured: exactly {"kind":"code"}.
type uiAuthFactorFallback struct {
	Kind string `json:"kind"`
}

func (uiAuthFactorFallback) isUIAuthFactorItem() {}

// uiAuthFactorsResponse is the top-level answer of GET /api/v3/ui/auth-factors.
type uiAuthFactorsResponse struct {
	Items             []uiAuthFactorItem `json:"items"`
	PasskeysAvailable bool               `json:"passkeys_available"`
	Domain            string             `json:"domain"`
}

// passkeyData is the stored JSON of a passkey factor; only backed_up is read.
type passkeyData struct {
	BackedUp bool `json:"backed_up"`
}

// authFactorItem builds one factor entry; label and synced are set only for
// passkeys, and synced comes from the factor's backed_up flag.
func authFactorItem(id int64, kind string, label *string, rawData []byte, createdAt time.Time, lastUsedAt *time.Time) uiAuthFactor {
	item := uiAuthFactor{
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

func (rt *Router) handleUIAuthFactors(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	items := make([]uiAuthFactorItem, 0)
	if rt.deps.UI != nil {
		factors, err := rt.deps.UI.ListAuthFactors(r.Context(), actor)
		if err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
		for _, f := range factors {
			items = append(items, authFactorItem(f.ID, f.Kind, f.Label, f.RawData, f.CreatedAt, f.LastUsedAt))
		}
	} else {
		items = append(items, uiAuthFactorFallback{Kind: "code"})
	}
	w.Header().Set("Cache-Control", "no-store")
	passkeysAvail := authhttp.PasskeysAvailable(r, rt.deps.PasskeyRPID)
	domainVal := authhttp.EffectivePasskeyRPID(r, rt.deps.PasskeyRPID)
	if !passkeysAvail && strings.TrimSpace(rt.deps.PasskeyRPID) == "" {
		domainVal = ""
	}
	httpx.WriteJSON(w, http.StatusOK, uiAuthFactorsResponse{
		Items:             items,
		PasskeysAvailable: passkeysAvail,
		Domain:            domainVal,
	})
}
