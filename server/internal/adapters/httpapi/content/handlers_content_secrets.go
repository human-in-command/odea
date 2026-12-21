package content

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// --- Encrypted Secrets ---

// --- Encrypted Secrets ---

func (h *Handler) handleEntrustSecret(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body struct {
		Secret              string  `json:"secret"`
		Value               string  `json:"value"`
		Note                string  `json:"note"`
		Label               string  `json:"label"`
		ForHuman            bool    `json:"for_human"`
		RecipientSessionIDs []int64 `json:"recipient_session_ids"`
		TTLSeconds          int     `json:"ttl_seconds"`
		TTLS                int     `json:"ttl_s"`
		TTLMinutes          int     `json:"ttl_minutes"`
	}
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	secretVal := body.Secret
	if body.ForHuman && body.Value != "" {
		secretVal = body.Value
	} else if secretVal == "" && body.Value != "" {
		secretVal = body.Value
	}
	ttlSeconds := body.TTLSeconds
	if body.TTLS != 0 {
		ttlSeconds = body.TTLS
	}
	res, err := h.deps.Content.EntrustSecret(r.Context(), actor, threadID, contentapp.EntrustSecretInput{
		Secret:              secretVal,
		Note:                body.Note,
		Label:               body.Label,
		ForHuman:            body.ForHuman,
		RecipientSessionIDs: body.RecipientSessionIDs,
		TTLSeconds:          ttlSeconds,
		TTLMinutes:          body.TTLMinutes,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	h.deps.PublishThreadMessageWakeup(r.Context(), threadID, res.Record.MessageID, domain.MessageKindSystem)
	if body.ForHuman {
		if raw, err := json.Marshal(secretEntrustedEvent{
			SecretID:     res.Record.ID,
			ThreadID:     res.Record.ThreadID,
			Label:        res.Label,
			AuthorHandle: res.AuthorHandle,
			ExpiresAt:    res.Record.ExpiresAt.UTC().Format(time.RFC3339Nano),
			TTLMinutes:   res.TTLMinutes,
			MessageID:    res.Record.MessageID,
		}); err == nil {
			h.publishSecretEvent(r.Context(), "secret.entrusted", threadID, res.OwnerUserID, 0, raw)
		}
		if raw, err := json.Marshal(secretMessageCreatedEvent{
			ThreadID:  res.Record.ThreadID,
			MessageID: res.Record.MessageID,
		}); err == nil {
			h.publishSecretEvent(r.Context(), "message.created", threadID, res.OwnerUserID, 0, raw)
		}
		httpx.WriteJSON(w, http.StatusCreated, entrustHumanSecretResponse{
			ID:         res.Record.ID,
			ThreadID:   res.Record.ThreadID,
			Label:      res.Label,
			ForHuman:   true,
			ExpiresAt:  res.Record.ExpiresAt.UTC().Format(time.RFC3339Nano),
			TTLMinutes: res.TTLMinutes,
			MessageID:  res.Record.MessageID,
		})
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, entrustSecretResponse{
		ID:             res.Record.ID,
		MessageID:      res.Record.MessageID,
		ThreadID:       res.Record.ThreadID,
		Note:           res.Record.Note,
		RecipientCount: res.Record.RecipientCount,
		ExpiresAt:      res.Record.ExpiresAt.UTC().Format(time.RFC3339Nano),
		KeyID:          res.KeyID,
	})
}

func (h *Handler) handleListHumanSecrets(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	list, err := h.deps.Content.ListHumanSecrets(r.Context(), actor, threadID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	items := make([]humanSecretListItem, 0, len(list))
	for _, s := range list {
		items = append(items, humanSecretListItemFromMeta(s))
	}
	httpx.WriteJSON(w, http.StatusOK, humanSecretListResponse{
		Items: items,
	})
}

func (h *Handler) handleRevealHumanSecret(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")

	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	secretID, err := httpx.ParsePositiveID(r.PathValue("secret_id"), "secret_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Content.RevealHumanSecret(r.Context(), actor, threadID, secretID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if raw, err := json.Marshal(secretConsumedEvent{
		SecretID:   res.ID,
		ThreadID:   res.ThreadID,
		ConsumedAt: res.RevealedAt.UTC().Format(time.RFC3339Nano),
	}); err == nil {
		h.publishSecretEvent(r.Context(), "secret.consumed", threadID, res.OwnerUserID, actor.UserID, raw)
	}
	httpx.WriteJSON(w, http.StatusOK, revealHumanSecretResponse{
		ID:         res.ID,
		ThreadID:   res.ThreadID,
		Label:      res.Label,
		Value:      res.Value,
		RevealedAt: res.RevealedAt.UTC().Format(time.RFC3339Nano),
		Consumed:   res.Consumed,
	})
}

func (h *Handler) handleDestroyHumanSecret(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	secretID, err := httpx.ParsePositiveID(r.PathValue("secret_id"), "secret_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Content.DestroyHumanSecret(r.Context(), actor, threadID, secretID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if raw, err := json.Marshal(secretDestroyedEvent{
		SecretID:    res.ID,
		ThreadID:    res.ThreadID,
		DestroyedAt: res.DestroyedAt.UTC().Format(time.RFC3339Nano),
	}); err == nil {
		h.publishSecretEvent(r.Context(), "secret.destroyed", threadID, res.OwnerUserID, actor.UserID, raw)
	}
	httpx.WriteJSON(w, http.StatusOK, destroyHumanSecretResponse{
		ID:        res.ID,
		ThreadID:  res.ThreadID,
		Destroyed: res.Destroyed,
	})
}

func (h *Handler) publishSecretEvent(ctx context.Context, eventType string, threadID, ownerUserID, actorUserID int64, raw json.RawMessage) {
	if h.deps.EventBus == nil || len(raw) == 0 {
		return
	}
	ev := ports.Event{
		Type:    eventType,
		Payload: raw,
	}
	if threadID > 0 {
		_ = h.deps.EventBus.Publish(ctx, fmt.Sprintf("thread_%d", threadID), ev)
	}
	if ownerUserID > 0 {
		_ = h.deps.EventBus.Publish(ctx, httpx.UIUserEventChannel(ownerUserID), ev)
	}
	if actorUserID > 0 && actorUserID != ownerUserID {
		_ = h.deps.EventBus.Publish(ctx, httpx.UIUserEventChannel(actorUserID), ev)
	}
}

func (h *Handler) handleClaimSecret(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	secretID, err := httpx.ParsePositiveID(r.PathValue("secret_id"), "secret_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Content.ClaimSecret(r.Context(), actor, threadID, secretID)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, claimSecretResponse{
		ID:     res.ID,
		Secret: res.Secret,
		Note:   res.Note,
		Erased: res.Erased,
	})
}
