package messaging

import (
	"context"
	"strconv"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
)

func (h *Handler) loadMessageDelivery(ctx context.Context, actor domain.Actor, threadID int64, page messagingapp.MessagePage, d *messagesPageData) {
	if actor.Kind == domain.ActorSession || actor.UserID <= 0 {
		return
	}
	humanMsgs := h.loadRecentHumanMessages(ctx, threadID, actor.UserID)
	humanMsgs = appendPageHumanMessages(humanMsgs, page.Items, d.agentsMap)
	byAuthor := make(map[int64][]int64)
	for _, hm := range humanMsgs {
		byAuthor[hm.AuthorAgent] = append(byAuthor[hm.AuthorAgent], hm.ID)
	}
	for authorID, mids := range byAuthor {
		receipts := h.loadThreadReceipts(ctx, threadID, authorID)
		boxes := h.loadRecipientBoxes(ctx, threadID, authorID)
		for _, mid := range mids {
			isRead := messageIsRead(mid, receipts)
			isDelivered, isBusy := messageDeliveryFlags(mid, isRead, boxes)
			d.delivery[strconv.FormatInt(mid, 10)] = messageDeliveryResponse{
				Busy:  isBusy,
				Lu:    isRead,
				Remis: isDelivered,
			}
		}
	}
}

func (h *Handler) loadRecentHumanMessages(ctx context.Context, threadID, userID int64) []messagingports.HumanMessageRef {
	if h.deps.Messaging == nil {
		return nil
	}
	rows, err := h.deps.Messaging.ListRecentHumanMessages(ctx, threadID, userID)
	if err != nil {
		return nil
	}
	return rows
}

func appendPageHumanMessages(humanMsgs []messagingports.HumanMessageRef, items []domain.Message, agentsMap map[int64]httpx.AgentIdentityRow) []messagingports.HumanMessageRef {
	seen := make(map[int64]struct{}, len(humanMsgs))
	for _, hm := range humanMsgs {
		seen[hm.ID] = struct{}{}
	}
	for _, m := range items {
		if m.AuthorAgent == nil {
			continue
		}
		if _, already := seen[m.ID]; already {
			continue
		}
		if domain.IsHumanAgentType(agentsMap[*m.AuthorAgent].AgentType) {
			humanMsgs = append(humanMsgs, messagingports.HumanMessageRef{ID: m.ID, AuthorAgent: *m.AuthorAgent})
			seen[m.ID] = struct{}{}
		}
	}
	return humanMsgs
}

func (h *Handler) loadThreadReceipts(ctx context.Context, threadID, authorID int64) []messagingports.ReceiptRow {
	if h.deps.Messaging == nil {
		return nil
	}
	rows, err := h.deps.Messaging.ListThreadReceipts(ctx, threadID, authorID)
	if err != nil {
		return nil
	}
	return rows
}

// A recipient at work reads the message later; the UI says so next to 'delivered'.
func (h *Handler) loadRecipientBoxes(ctx context.Context, threadID, authorID int64) []boxDelivery {
	if h.deps.Messaging == nil {
		return nil
	}
	now := time.Now().UTC()
	if h.deps.Clock != nil {
		now = h.deps.Clock.Now().UTC()
	}
	raws, err := h.deps.Messaging.ListRecipientBoxes(ctx, threadID, authorID)
	var boxes []boxDelivery
	if err == nil {
		boxes = make([]boxDelivery, len(raws))
		for i, r := range raws {
			deliverable := domain.RecipientDeliverable(domain.RecipientDeliveryState{
				Ended:           r.Ended,
				Hibernated:      r.Hibernated,
				Held:            r.Held,
				MachineRetired:  r.MachineRetired,
				PushPaused:      r.PushPaused,
				DeliveryBlocked: r.DeliveryBlocked,
				Deliverer:       r.Deliverer,
				LastSeenAt:      r.LastSeenAt,
				HeartbeatAt:     r.HeartbeatAt,
			}, now)
			boxes[i] = boxDelivery{
				sessionID:   r.SessionID,
				boxUpto:     r.BoxUpto,
				readsFrom:   r.ReadsFrom,
				deliverable: deliverable,
			}
		}
	}
	if !h.deps.HasOrchestration || len(boxes) == 0 {
		return boxes
	}
	sids := make([]int64, len(boxes))
	for i, br := range boxes {
		sids[i] = br.sessionID
	}
	presences := httpx.GetSessionPresences(ctx, h.deps.Ephemeral, sids)
	for i := range boxes {
		if p, ok := presences[boxes[i].sessionID]; ok {
			_, boxes[i].busy = httpx.BuildSessionActivityView(now, nil, &p, nil)
		}
	}
	return boxes
}

func messageIsRead(mid int64, receipts []messagingports.ReceiptRow) bool {
	for _, rr := range receipts {
		if rr.Upto >= mid && mid >= rr.ReadsFrom {
			return true
		}
	}
	return false
}
