package ui

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// WakeHibernatedThread atomically wakes any hibernated handoffs participating
// in threadID after a human or guest posts a message, answers a question,
// uploads an attachment, or sends document review feedback.
func (h *Handler) WakeHibernatedThread(ctx context.Context, threadID int64) {
	if h == nil || h.deps.WakeHibernatedHandoffsForThread == nil || threadID <= 0 {
		return
	}
	if err := h.deps.WakeHibernatedHandoffsForThread(ctx, threadID); err != nil {
		logger := h.deps.Logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.Warn("wake hibernated handoffs after UI/content event failed",
			slog.Int64("thread_id", threadID),
			slog.String("error", err.Error()),
		)
	}
}

// PublishThreadMessageWakeup publishes a message_created wakeup event to all
// thread, owner, team, and participant channels.
func (h *Handler) PublishThreadMessageWakeup(ctx context.Context, threadID, messageID int64, kind string) {
	if threadID <= 0 {
		return
	}
	if kind == "" {
		kind = domain.MessageKindMessage
	}
	if kind != domain.MessageKindSystem {
		h.WakeHibernatedThread(ctx, threadID)
	}
	if h.deps.EventBus == nil {
		return
	}
	now := time.Now().UTC()
	if h.deps.Clock != nil {
		now = h.deps.Clock.Now().UTC()
	}
	payload := httpx.ThreadMessageWakeupEvent{
		ThreadID: threadID,
		Kind:     domain.MessageKind(kind),
	}
	if messageID > 0 {
		payload.MessageID = messageID
	}
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) > apiv3.EventPayloadMaxBytes {
		return
	}
	channels := h.collectThreadWakeupChannels(ctx, threadID)

	for _, ch := range channels {
		_ = h.deps.EventBus.Publish(ctx, ch, ports.Event{
			Channel:    ch,
			Type:       "message_created",
			Payload:    raw,
			OccurredAt: now,
		})
	}
}

// collectThreadWakeupChannels lists the channels a thread wakeup must reach:
// the thread itself, then its owner, team and participating machine or
// human user, without duplicates.
func (h *Handler) collectThreadWakeupChannels(ctx context.Context, threadID int64) []string {
	if h.deps.ContentActions == nil {
		return []string{fmt.Sprintf("thread_%d", threadID)}
	}
	return h.deps.ContentActions.CollectThreadWakeupChannels(ctx, threadID)
}
