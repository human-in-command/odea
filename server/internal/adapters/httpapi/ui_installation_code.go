package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uihttp "odea/server/internal/adapters/httpapi/ui"
)

func (rt *Router) handleUICreateInstallationCode(w http.ResponseWriter, r *http.Request) {
	actor, err := rt.requireUIOperator(r)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}
	var body struct {
		Machine string `json:"machine"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, rt.deps.Logger, err)
			return
		}
	}
	if rt.deps.UI == nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("database pool not configured"))
		return
	}
	now := rt.deps.Clock.Now().UTC()
	machineID, err := rt.deps.UI.LookupInstallCodeMachine(r.Context(), actor, body.Machine)
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}

	displayCode, normalizedCode, err := uihttp.GenerateInstallationCode()
	if err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, fmt.Errorf("generate installation code: %w", err))
		return
	}
	sum := sha256.Sum256([]byte(normalizedCode))
	codeHash := hex.EncodeToString(sum[:])

	expiresAt := now.Add(10 * time.Minute)
	if err := rt.deps.UI.CreateInstallationCode(r.Context(), actor, codeHash, machineID, now, expiresAt); err != nil {
		httpx.WriteError(w, r, rt.deps.Logger, err)
		return
	}

	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	base := fmt.Sprintf("%s://%s", scheme, r.Host)
	unixCmd := fmt.Sprintf("curl -fsS %s/api/v3/installer | sh -s -- %s", base, displayCode)
	winCmd := fmt.Sprintf("& ([scriptblock]::Create((irm %s/api/v3/installer?os=windows))) %s", base, displayCode)
	resp := uiInstallationCodeResponse{
		Code:      displayCode,
		ExpiresAt: expiresAt.Format(time.RFC3339Nano),
		ExpiresIn: 600,
		Commands: map[string]string{
			"unix":    unixCmd,
			"windows": winCmd,
		},
	}
	if mName := strings.TrimSpace(body.Machine); mName != "" {
		resp.Machine = mName
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.WriteJSON(w, http.StatusCreated, resp)
}
