package httpapi

import (
	"context"
	"strconv"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// loadMessageDelivery computes the delivery digest of the operator's own
// messages: whether each one was handed over, read, or is waiting for a busy
// recipient.
func (rt *Router) loadMessageDelivery(ctx context.Context, actor domain.Actor, threadID int64, page app.MessagePage, d *messagesPageData) {
	if actor.Kind == domain.ActorSession || actor.UserID <= 0 {
		return
	}
	humanMsgs := rt.loadRecentHumanMessages(ctx, threadID, actor.UserID)
	humanMsgs = appendPageHumanMessages(humanMsgs, page.Items, d.agentsMap)
	byAuthor := make(map[int64][]int64)
	for _, hm := range humanMsgs {
		byAuthor[hm.AuthorAgent] = append(byAuthor[hm.AuthorAgent], hm.ID)
	}
	for authorID, mids := range byAuthor {
		receipts := rt.loadThreadReceipts(ctx, threadID, authorID)
		boxes := rt.loadRecipientBoxes(ctx, threadID, authorID)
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

// loadRecentHumanMessages loads the last messages written by the viewer's own
// human agents in the thread.
func (rt *Router) loadRecentHumanMessages(ctx context.Context, threadID, userID int64) []ports.HumanMessageRef {
	if rt.deps.Messaging == nil {
		return nil
	}
	rows, err := rt.deps.Messaging.ListRecentHumanMessages(ctx, threadID, userID)
	if err != nil {
		return nil
	}
	return rows
}

// appendPageHumanMessages adds the messages of the page written by a human
// agent that the recent messages did not already hold.
func appendPageHumanMessages(humanMsgs []ports.HumanMessageRef, items []domain.Message, agentsMap map[int64]httpx.AgentIdentityRow) []ports.HumanMessageRef {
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
			humanMsgs = append(humanMsgs, ports.HumanMessageRef{ID: m.ID, AuthorAgent: *m.AuthorAgent})
			seen[m.ID] = struct{}{}
		}
	}
	return humanMsgs
}

// loadThreadReceipts loads how far each other session has received the thread.
func (rt *Router) loadThreadReceipts(ctx context.Context, threadID, authorID int64) []ports.ReceiptRow {
	if rt.deps.Messaging == nil {
		return nil
	}
	rows, err := rt.deps.Messaging.ListThreadReceipts(ctx, threadID, authorID)
	if err != nil {
		return nil
	}
	return rows
}

// loadRecipientBoxes loads the live sessions that receive the thread, with
// whether each is at work: a recipient at work reads the message later, said
// next to "delivered".
func (rt *Router) loadRecipientBoxes(ctx context.Context, threadID, authorID int64) []boxDelivery {
	if rt.deps.Messaging == nil {
		return nil
	}
	raws, err := rt.deps.Messaging.ListRecipientBoxes(ctx, threadID, authorID)
	var boxes []boxDelivery
	if err == nil {
		boxes = make([]boxDelivery, len(raws))
		for i, r := range raws {
			boxes[i] = boxDelivery{sessionID: r.SessionID, boxUpto: r.BoxUpto, readsFrom: r.ReadsFrom}
		}
	}
	if rt.deps.Orchestration == nil || len(boxes) == 0 {
		return boxes
	}
	sids := make([]int64, len(boxes))
	for i, br := range boxes {
		sids[i] = br.sessionID
	}
	presences := httpx.GetSessionPresences(ctx, rt.deps.Ephemeral, sids)
	for i := range boxes {
		if p, ok := presences[boxes[i].sessionID]; ok {
			_, boxes[i].busy = httpx.BuildSessionActivityView(time.Now().UTC(), nil, &p, nil)
		}
	}
	return boxes
}

// messageIsRead tells whether a session that reads the message has received it.
func messageIsRead(mid int64, receipts []ports.ReceiptRow) bool {
	for _, rr := range receipts {
		if rr.Upto >= mid && mid >= rr.ReadsFrom {
			return true
		}
	}
	return false
}
