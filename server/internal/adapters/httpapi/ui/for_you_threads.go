package ui

import (
	"context"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// forYouThreadJSON is an open thread of the viewer in For You. Fields follow
// the sorted JSON names, the order the former map encoder used.
type forYouThreadJSON struct {
	httpx.ForYouThreadContext
	BackgroundJobAgents  []string            `json:"background_job_agents"`
	Excerpts             []forYouExcerpt     `json:"excerpts"`
	Goal                 *string             `json:"goal"`
	HasBackgroundJob     bool                `json:"has_background_job"`
	HasWorkingAgent      bool                `json:"has_working_agent"`
	LastActivityAt       string              `json:"last_activity_at"`
	LastMessageAuthor    *string             `json:"last_message_author"`
	LastMessageID        int64               `json:"last_message_id"`
	LastMessageKind      *domain.MessageKind `json:"last_message_kind"`
	LastMessageSilent    bool                `json:"last_message_silent"`
	LastVisibleMessageID int64               `json:"last_visible_message_id"`
	Mark                 *ForYouThreadMark   `json:"mark"`
	MeParticipant        bool                `json:"me_participant"`
	NextWakeup           *forYouNextWakeup   `json:"next_wakeup"`
	Pinned               bool                `json:"pinned"`
	Scope                string              `json:"scope"`
	State                domain.ThreadState  `json:"state"`
	Subject              string              `json:"subject"`
	ThreadID             int64               `json:"thread_id"`
	WorkingAgents        []string            `json:"working_agents"`
	WorkingVia           *string             `json:"working_via"`
}

// ForYouThreadMark is the pin or other mark the viewer put on a thread.
type ForYouThreadMark struct {
	Kind  domain.ThreadMarkKind `json:"kind"`
	Note  *string               `json:"note"`
	Since string                `json:"since"`
}

// forYouNextWakeup is the next active wakeup of a thread.
type forYouNextWakeup struct {
	At        string `json:"at"`
	Body      string `json:"body"`
	Recurring bool   `json:"recurring"`
}

// forYouExcerpt is one of the latest messages of a thread card. A foreign
// author shows under a public name, without session code nor repository.
type forYouExcerpt struct {
	Author            string  `json:"author"`
	AuthorRepo        string  `json:"author_repo"`
	AuthorType        string  `json:"author_type"`
	AuthorSessionCode *string `json:"author_session_code"`
	AuthorSessionRole *string `json:"author_session_role"`
	CreatedAt         string  `json:"created_at"`
	Excerpt           string  `json:"excerpt"`
	External          bool    `json:"external,omitempty"`
	// ReplyTo and ReplyToFile are set when the message answers a file the viewer sees.
	ReplyTo          *int64           `json:"reply_to,omitempty"`
	ReplyToFile      *apiv3.ReplyFile `json:"reply_to_file,omitempty"`
	PublicNameSource *string          `json:"public_name_source,omitempty"`
	// Automatic and RequestID are set only for the signed-in person: the message is an
	// automatic answer that left, and RequestID is its card (the correction's route key).
	Automatic *bool  `json:"automatic,omitempty"`
	RequestID *int64 `json:"request_id,omitempty"`
}

// forYouThreads lists the viewer's open threads, latest activity first, with
// their wakeup, last visible message, excerpts and working state.
func (h *Handler) forYouThreads(ctx context.Context, actor domain.Actor) []forYouThreadJSON {
	out := make([]forYouThreadJSON, 0)
	raw := h.loadOpenThreadCards(ctx, actor.UserID)
	if len(raw.Threads) == 0 {
		return out
	}
	ids := make([]int64, 0, len(raw.Threads))
	for _, row := range raw.Threads {
		ids = append(ids, row.ID)
	}
	cards := h.buildThreadCardData(ctx, actor, ids, raw)
	for _, row := range raw.Threads {
		out = append(out, threadCardOf(row, cards))
	}
	return out
}

// loadOpenThreadCards reads the viewer's open threads and their card details in one batch.
func (h *Handler) loadOpenThreadCards(ctx context.Context, userID int64) uiports.UIForYouOpenThreadCardsData {
	if h.deps.UI == nil {
		return uiports.UIForYouOpenThreadCardsData{}
	}
	data, err := h.deps.UI.ListForYouOpenThreadCards(ctx, userID)
	if err != nil {
		return uiports.UIForYouOpenThreadCardsData{}
	}
	return data
}

// threadCardData is what the cards of a batch of threads read beyond the
// thread rows.
type threadCardData struct {
	wakeups  map[int64]forYouNextWakeup
	lastVis  map[int64]lastVisibleMessage
	excerpts map[int64][]forYouExcerpt
	working  map[int64]httpx.ThreadWorkingState
}

func (h *Handler) buildThreadCardData(ctx context.Context, actor domain.Actor, ids []int64, raw uiports.UIForYouOpenThreadCardsData) threadCardData {
	var working map[int64]httpx.ThreadWorkingState
	if h.deps.ComputeThreadsWorkingState != nil {
		working = h.deps.ComputeThreadsWorkingState(ctx, actor.UserID, ids, false)
	}
	d := threadCardData{
		wakeups:  make(map[int64]forYouNextWakeup, len(ids)),
		lastVis:  make(map[int64]lastVisibleMessage, len(ids)),
		excerpts: make(map[int64][]forYouExcerpt, len(ids)),
		working:  working,
	}
	if len(ids) == 0 {
		return d
	}
	for tid, row := range raw.NextWakeups {
		d.wakeups[tid] = forYouNextWakeup{
			At:        row.At.UTC().Format(time.RFC3339Nano),
			Body:      row.Body,
			Recurring: row.Recurring,
		}
	}
	pub := h.resolveThreadCardPublicNames(ctx, actor.UserID, raw.LastVisible, raw.Excerpts)
	applyLastVisibleMessages(actor.UserID, raw.LastVisible, pub, d.lastVis)
	applyThreadExcerpts(actor, raw.Excerpts, pub, d.excerpts)
	return d
}

func threadCardOf(row uiports.UIForYouOpenThreadRow, d threadCardData) forYouThreadJSON {
	card := forYouThreadJSON{
		Excerpts:             d.excerpts[row.ID],
		Goal:                 httpx.OptionalString(row.Goal),
		LastActivityAt:       row.LastActivity.UTC().Format(time.RFC3339Nano),
		LastMessageID:        row.LastMessageID,
		LastVisibleMessageID: row.LastMessageID,
		MeParticipant:        row.MeParticipant,
		Scope:                row.Scope,
		State:                row.State,
		Subject:              row.Subject,
		ThreadID:             row.ID,
	}
	if card.Excerpts == nil {
		card.Excerpts = make([]forYouExcerpt, 0)
	}
	if row.PinKind != nil && row.PinnedAt != nil {
		card.Mark = &ForYouThreadMark{Kind: domain.ThreadMarkKind(*row.PinKind), Note: row.PinNote, Since: row.PinnedAt.UTC().Format(time.RFC3339Nano)}
		card.Pinned = *row.PinKind == "pin"
	}
	if nw, ok := d.wakeups[row.ID]; ok {
		card.NextWakeup = &nw
	}
	if lv, ok := d.lastVis[row.ID]; ok {
		card.LastVisibleMessageID = lv.id
		card.LastMessageKind = httpx.NullableMessageKindPtr(string(lv.kind))
		card.LastMessageAuthor = lv.author
		card.LastMessageSilent = row.LastMessageID > 0 && lv.id > 0 && row.LastMessageID > lv.id
	}
	w := d.working[row.ID]
	card.HasWorkingAgent = w.HasWorkingAgent
	card.WorkingVia = httpx.OptionalString(w.Via)
	card.WorkingAgents = httpx.NonNilStrings(w.WorkingAgents)
	card.HasBackgroundJob = w.HasBackgroundJob
	card.BackgroundJobAgents = httpx.NonNilStrings(w.BackgroundJobAgents)
	return card
}
