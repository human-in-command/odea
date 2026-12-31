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
	// The path is checked before the body is read, as the public route always did.
	if _, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id"); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body entrustSecretBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	secretVal := string(body.Secret)
	if body.ForHuman && body.Value != "" {
		secretVal = string(body.Value)
	} else if secretVal == "" && body.Value != "" {
		secretVal = string(body.Value)
	}
	ttlSeconds := body.TTLSeconds
	if body.TTLS != 0 {
		ttlSeconds = body.TTLS
	}
	h.entrustSecret(w, r, contentapp.EntrustSecretInput{
		Secret:              secretVal,
		Note:                body.Note,
		Label:               body.Label,
		ForHuman:            body.ForHuman,
		RecipientSessionIDs: body.RecipientSessionIDs,
		TTLSeconds:          ttlSeconds,
		TTLMinutes:          body.TTLMinutes,
	})
}

func (h *Handler) handleUIEntrustSecret(writer http.ResponseWriter, request *http.Request) {
	var body uiEntrustSecretBody
	if err := httpx.DecodeJSON(writer, request, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	h.entrustSecret(writer, request, contentapp.EntrustSecretInput{
		Secret:              string(body.Value),
		Note:                body.Note,
		Label:               body.Label,
		ForHuman:            body.ForHuman,
		RecipientSessionIDs: body.RecipientSessionIDs,
		TTLMinutes:          body.TTLMinutes,
	})
}

func (h *Handler) entrustSecret(writer http.ResponseWriter, request *http.Request, input contentapp.EntrustSecretInput) {
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Content.EntrustSecret(request.Context(), actor, threadID, input)
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	if res.AwaitingApproval {
		h.publishSecretEvent(request.Context(), domain.LiveSecretApprovalRequested{ThreadID: res.Record.ThreadID}, 0, res.OwnerUserID, 0)
		httpx.WriteJSON(writer, http.StatusAccepted, secretApprovalPendingToJSON(res))
		return
	}
	h.deps.PublishThreadMessageWakeup(request.Context(), threadID, res.Record.MessageID, domain.MessageKindSystem)
	if input.ForHuman {
		h.publishSecretEvent(request.Context(), domain.LiveSecretEntrusted{
			SecretID:     res.Record.ID,
			ThreadID:     res.Record.ThreadID,
			Label:        res.Label,
			AuthorHandle: res.AuthorHandle,
			ExpiresAt:    res.Record.ExpiresAt.UTC().Format(time.RFC3339Nano),
			TTLMinutes:   res.TTLMinutes,
			MessageID:    res.Record.MessageID,
		}, threadID, res.OwnerUserID, 0)
		h.publishSecretEvent(request.Context(), domain.LiveMessagePosted{
			ThreadID:  res.Record.ThreadID,
			MessageID: res.Record.MessageID,
		}, threadID, res.OwnerUserID, 0)
		httpx.WriteJSON(writer, http.StatusCreated, entrustHumanSecretResponse{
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
	httpx.WriteJSON(writer, http.StatusCreated, entrustSecretResponse{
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
