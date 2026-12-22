package content

import (
	"context"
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
		h.publishSecretEvent(r.Context(), domain.LiveSecretEntrusted{
			SecretID:     res.Record.ID,
			ThreadID:     res.Record.ThreadID,
			Label:        res.Label,
			AuthorHandle: res.AuthorHandle,
			ExpiresAt:    res.Record.ExpiresAt.UTC().Format(time.RFC3339Nano),
			TTLMinutes:   res.TTLMinutes,
			MessageID:    res.Record.MessageID,
		}, threadID, res.OwnerUserID, 0)
		h.publishSecretEvent(r.Context(), domain.LiveMessagePosted{
			ThreadID:  res.Record.ThreadID,
			MessageID: res.Record.MessageID,
		}, threadID, res.OwnerUserID, 0)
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
	h.publishSecretEvent(r.Context(), domain.LiveSecretConsumed{
		SecretID:   res.ID,
		ThreadID:   res.ThreadID,
		ConsumedAt: res.RevealedAt.UTC().Format(time.RFC3339Nano),
	}, threadID, res.OwnerUserID, actor.UserID)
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
	h.publishSecretEvent(r.Context(), domain.LiveSecretDestroyed{
		SecretID:    res.ID,
		ThreadID:    res.ThreadID,
		DestroyedAt: res.DestroyedAt.UTC().Format(time.RFC3339Nano),
	}, threadID, res.OwnerUserID, actor.UserID)
	httpx.WriteJSON(w, http.StatusOK, destroyHumanSecretResponse{
		ID:        res.ID,
		ThreadID:  res.ThreadID,
		Destroyed: res.Destroyed,
	})
}

func (h *Handler) publishSecretEvent(ctx context.Context, live domain.LiveEvent, threadID, ownerUserID, actorUserID int64) {
	if h.deps.EventBus == nil {
		return
	}
	ev, err := ports.NewEvent(live, "", time.Time{})
	if err != nil {
		return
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
