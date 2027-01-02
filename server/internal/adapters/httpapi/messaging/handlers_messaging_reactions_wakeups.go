package messaging

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

var reactionAliases = map[string]string{
	"d-accord":      "👍",
	"accord":        "👍",
	"agree":         "👍",
	"ok":            "👍",
	"j-adore":       "❤️",
	"adore":         "❤️",
	"coeur":         "❤️",
	"love":          "❤️",
	"bien-joue":     "🎉",
	"fete":          "🎉",
	"well-done":     "🎉",
	"bravo":         "👏",
	"merci":         "🙏",
	"thanks":        "🙏",
	"valide":        "✅",
	"approved":      "✅",
	"je-regarde":    "👀",
	"looking":       "👀",
	"vu":            "👀",
	"a-reflechir":   "🤔",
	"thinking":      "🤔",
	"vas-y":         "🚀",
	"go":            "🚀",
	"attention":     "⚠️",
	"warning":       "⚠️",
	"pas-convaincu": "😕",
	"unsure":        "😕",
	"pas-d-accord":  "👎",
	"disagree":      "👎",
	"mort-de-rire":  "😂",
	"mdr":           "😂",
	"plie-de-rire":  "🤣",
	"bisou":         "😘",
	"bisous":        "😘",
	"canon":         "🔥",
	"feu":           "🔥",
	"bluffant":      "🤯",
	"bonne-idee":    "💡",
	"100":           "💯",
}

func resolveReactionAlias(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return trimmed
	}
	key := strings.ToLower(trimmed)
	if mapped, ok := reactionAliases[key]; ok {
		return mapped
	}
	return trimmed
}

func (h *Handler) handlePutReaction(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	messageID, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.AddReaction(r.Context(), actor, messagingapp.ReactionInput{
		ThreadID:  threadID,
		MessageID: messageID,
		Emoji:     resolveReactionAlias(r.PathValue("reaction")),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, reactionResultToJSON(res))
}

func (h *Handler) handleDeleteReaction(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	messageID, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.RemoveReaction(r.Context(), actor, messagingapp.ReactionInput{
		ThreadID:  threadID,
		MessageID: messageID,
		Emoji:     resolveReactionAlias(r.PathValue("reaction")),
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, reactionResultToJSON(res))
}

func (h *Handler) handlePostReaction(w http.ResponseWriter, r *http.Request) {
	// The path is checked before the body is read, as the public route always did.
	if _, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id"); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	if _, err := httpx.ParsePositiveID(r.PathValue("message_id"), "message_id"); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body reactionBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	emoji := strings.TrimSpace(body.Emoji)
	if emoji == "" {
		emoji = strings.TrimSpace(body.Reaction)
	}
	remove := body.Remove || strings.EqualFold(strings.TrimSpace(body.Action), "remove")
	h.postReaction(w, r, emoji, remove)
}

func (h *Handler) postReaction(writer http.ResponseWriter, request *http.Request, emoji string, remove bool) {
	actor, _ := httpx.ActorFromContext(request.Context())
	threadID, err := httpx.ParsePositiveID(request.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	messageID, err := httpx.ParsePositiveID(request.PathValue("message_id"), "message_id")
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	in := messagingapp.ReactionInput{
		ThreadID:  threadID,
		MessageID: messageID,
		Emoji:     emoji,
	}
	var res messagingapp.ReactionResult
	if remove {
		res, err = h.deps.Messaging.RemoveReaction(request.Context(), actor, in)
	} else {
		res, err = h.deps.Messaging.AddReaction(request.Context(), actor, in)
	}
	if err != nil {
		httpx.WriteError(writer, request, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(writer, http.StatusOK, reactionResultToJSON(res))
}

func (h *Handler) handleCreateWakeup(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	var body wakeupBody
	if err := httpx.DecodeJSON(w, r, &body, httpx.DefaultMaxJSONBytes); err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.CreateWakeup(r.Context(), actor, messagingapp.CreateWakeupInput{
		ThreadID:      threadID,
		Body:          body.Body,
		In:            body.In,
		To:            body.To,
		At:            body.At,
		Every:         body.Every,
		EveryInterval: body.EveryInterval,
		Until:         body.Until,
		Times:         body.Times,
		Seats:         body.Seats,
		Self:          body.Self,
	})
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	wJSON := wakeupToJSON(res.Wakeup, h.deps.Clock.Now().UTC(), h.deps.Location)
	line := fmt.Sprintf("wake-up %d set in thread %d: %s", res.Wakeup.Number, res.Wakeup.ThreadID, wJSON.Cadence)
	httpx.WriteJSON(w, http.StatusCreated, createWakeupPayload{
		Wakeup:          wJSON,
		SystemMessageID: res.SystemMessageID,
		Line:            line,
	})
}

func (h *Handler) handleListWakeups(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	includeAll := r.URL.Query().Get("all") == "true" || r.URL.Query().Get("all") == "1"
	list, err := h.deps.Messaging.ListWakeups(r.Context(), actor, threadID, includeAll)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	now := h.deps.Clock.Now().UTC()
	agentIDs := make([]int64, 0, 2*len(list))
	for _, wk := range list {
		agentIDs = append(agentIDs, wk.SetByAgent, wk.WithdrawnByAgent)
	}
	agentsMap, _ := h.reads().LookupAgentIdentities(r.Context(), actor.UserID, httpx.DedupePositiveIDsHTTP(agentIDs), nil)
	items := make([]wakeupJSON, 0, len(list))
	for _, wk := range list {
		items = append(items, wakeupListItem(wk, actor.UserID, now, agentsMap, h.deps.Location))
	}
	httpx.WriteJSON(w, http.StatusOK, listWakeupsPayload{
		ThreadID: threadID,
		Items:    items,
	})
}

func (h *Handler) handleDeleteWakeup(w http.ResponseWriter, r *http.Request) {
	actor, _ := httpx.ActorFromContext(r.Context())
	threadID, err := httpx.ParsePositiveID(r.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	number, err := httpx.ParsePositiveInt(r.PathValue("number"), "number")
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.DeleteWakeup(r.Context(), actor, threadID, number)
	if err != nil {
		httpx.WriteError(w, r, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, deleteWakeupPayload{
		ThreadID:        res.ThreadID,
		Number:          res.Number,
		Removed:         true,
		SystemMessageID: res.SystemMessageID,
	})
}

func (h *Handler) wakeupJSONForViewer(ctx context.Context, viewerUserID int64, wakeup domain.Wakeup) wakeupJSON {
	now := h.deps.Clock.Now().UTC()
	var agentsMap map[int64]httpx.AgentIdentityRow
	if reads := h.reads(); reads != nil {
		agentsMap, _ = reads.LookupAgentIdentities(ctx, viewerUserID, httpx.DedupePositiveIDsHTTP([]int64{wakeup.SetByAgent, wakeup.WithdrawnByAgent}), nil)
	}
	return wakeupListItem(wakeup, viewerUserID, now, agentsMap, h.deps.Location)
}

func (h *Handler) handlePauseWakeup(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	threadID, err := httpx.ParsePositiveID(req.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	number, err := httpx.ParsePositiveInt(req.PathValue("number"), "number")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	wakeup, err := h.deps.Messaging.PauseWakeup(req.Context(), actor, threadID, number)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, pauseWakeupPayload{
		Wakeup: h.wakeupJSONForViewer(req.Context(), actor.UserID, wakeup),
	})
}

func (h *Handler) handleResumeWakeup(resp http.ResponseWriter, req *http.Request) {
	actor, _ := httpx.ActorFromContext(req.Context())
	threadID, err := httpx.ParsePositiveID(req.PathValue("thread_id"), "thread_id")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	number, err := httpx.ParsePositiveInt(req.PathValue("number"), "number")
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	res, err := h.deps.Messaging.ResumeWakeup(req.Context(), actor, threadID, number)
	if err != nil {
		httpx.WriteError(resp, req, h.deps.Logger, err)
		return
	}
	httpx.WriteJSON(resp, http.StatusOK, pauseWakeupPayload{
		Wakeup:                h.wakeupJSONForViewer(req.Context(), actor.UserID, res.Wakeup),
		MissedReportMessageID: res.MissedReportMessageID,
	})
}

type wakeupPresentation = domain.WakeupPresentation

type optionalInt64 struct {
	Set   bool
	Value *int64
}

func (o *optionalInt64) UnmarshalJSON(data []byte) error {
	o.Set = true
	trimmed := strings.TrimSpace(string(data))
	if trimmed == "null" {
		o.Value = nil
		return nil
	}
	var v int64
	if err := json.Unmarshal(data, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

func buildWakeupPresentation(now, firstAt time.Time, endsAt *time.Time, intervalSec *int, days string, nextAt, finishedAt *time.Time, loc *time.Location) wakeupPresentation {
	return domain.BuildWakeupPresentation(now, firstAt, endsAt, intervalSec, days, nextAt, finishedAt, loc)
}

type wakeupJSON = apiv3.Wakeup

type createWakeupPayload = apiv3.CreateWakeupResponse

type listWakeupsPayload = apiv3.ListWakeupsResponse

type deleteWakeupPayload = apiv3.DeleteWakeupResponse

type pauseWakeupPayload = apiv3.PauseWakeupResponse
