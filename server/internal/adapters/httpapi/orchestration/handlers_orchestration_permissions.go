package orchestration

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/shared/apiv3"
)

func (h *Handler) handleConnectorRotation(w http.ResponseWriter, r *http.Request) {
	actor, ok := httpx.RequireConnectorMachine(w, r, h.deps.Logger)
	if !ok {
		return
	}
	var body rotationBody
	if r.Body != nil && r.ContentLength != 0 {
		if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
			httpx.WriteError(w, r, h.deps.Logger, err)
			return
		}
	}
	callerTokenHash := ""
	if rawTok := strings.TrimSpace(r.Header.Get("X-Odea-Token")); rawTok != "" {
		sum := sha256.Sum256([]byte(rawTok))
		callerTokenHash = hex.EncodeToString(sum[:])
	}
	res, err := h.deps.Orchestration.RotateMachineToken(r.Context(), actor, callerTokenHash, body.Force)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	payload := apiv3.RotationResponse{
		Renewed: res.Renewed,
		NextAt:  res.NextAt.UTC().Format(time.RFC3339Nano),
	}
	if res.Renewed {
		token := res.Token
		payload.Token = &token
	}
	httpx.WriteJSON(w, http.StatusOK, payload)
}
