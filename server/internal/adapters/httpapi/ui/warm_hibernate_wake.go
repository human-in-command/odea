package ui

import (
	"context"
	"fmt"
	"log/slog"
	"time"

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

func (h *Handler) WakeHibernatedLine(ctx context.Context, threadID, sessionID int64) {
	if h == nil || h.deps.WakeHibernatedLineOfSession == nil || threadID <= 0 || sessionID <= 0 {
		return
	}
	if err := h.deps.WakeHibernatedLineOfSession(ctx, threadID, sessionID); err != nil {
		logger := h.deps.Logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.Warn("wake hibernated session line after document feedback failed",
			slog.Int64("thread_id", threadID),
			slog.Int64("session_id", sessionID),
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
	created := domain.LiveMessageCreated{
		ThreadID: threadID,
		Kind:     kind,
	}
	if messageID > 0 {
		created.MessageID = messageID
	}
	ev, err := ports.NewEvent(created, "", now)
	if err != nil || len(ev.Payload) > apiv3.EventPayloadMaxBytes {
		return
	}
	channels := h.collectThreadWakeupChannels(ctx, threadID)

	for _, ch := range channels {
		ev.Channel = ch
		_ = h.deps.EventBus.Publish(ctx, ch, ev)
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
