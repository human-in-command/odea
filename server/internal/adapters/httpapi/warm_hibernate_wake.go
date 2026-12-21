package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// wakeHibernatedThread atomically wakes any hibernated handoffs participating
// in threadID after a human or guest posts a message, answers a question,
// uploads an attachment, or sends document review feedback.
func (rt *Router) wakeHibernatedThread(ctx context.Context, threadID int64) {
	if rt == nil || rt.deps.Orchestration == nil || threadID <= 0 {
		return
	}
	if _, err := rt.deps.Orchestration.WakeHibernatedHandoffsForThread(ctx, threadID, nil); err != nil {
		logger := rt.deps.Logger
		if logger == nil {
			logger = slog.Default()
		}
		logger.Warn("wake hibernated handoffs after UI/content event failed",
			slog.Int64("thread_id", threadID),
			slog.String("error", err.Error()),
		)
	}
}

func (rt *Router) publishThreadMessageWakeup(ctx context.Context, threadID, messageID int64, kind string) {
	if threadID <= 0 {
		return
	}
	if kind == "" {
		kind = domain.MessageKindMessage
	}
	if kind != domain.MessageKindSystem {
		rt.wakeHibernatedThread(ctx, threadID)
	}
	if rt.deps.EventBus == nil {
		return
	}
	now := time.Now().UTC()
	if rt.deps.Clock != nil {
		now = rt.deps.Clock.Now().UTC()
	}
	payload := contenthttp.ThreadMessageWakeupEvent{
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
	channels := rt.collectThreadWakeupChannels(ctx, threadID)

	for _, ch := range channels {
		_ = rt.deps.EventBus.Publish(ctx, ch, ports.Event{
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
func (rt *Router) collectThreadWakeupChannels(ctx context.Context, threadID int64) []string {
	if rt.deps.Content == nil {
		return []string{fmt.Sprintf("thread_%d", threadID)}
	}
	return rt.deps.Content.CollectThreadWakeupChannels(ctx, threadID)
}
