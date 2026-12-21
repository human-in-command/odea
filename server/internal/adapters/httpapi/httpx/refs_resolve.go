package httpx

import (
	"context"
	"encoding/json"
	"strconv"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// TextRefsResponse is the refs object of a response: the visible targets named
// in its texts, by kind, keyed by id (a deck also by "thread/id"). A kind with
// no target is absent; the object itself is absent when nothing resolved.
type TextRefsResponse struct {
	Decks     map[string]TextRefDocument `json:"decks,omitempty"`
	Documents map[string]TextRefDocument `json:"documents,omitempty"`
	Messages  map[string]TextRefMessage  `json:"messages,omitempty"`
	Threads   map[string]TextRefThread   `json:"threads,omitempty"`
}

// TextRefThread is a referenced thread.
type TextRefThread struct {
	Title string `json:"title"`
}

// TextRefMessage is a referenced message; created_at is absent when unknown.
type TextRefMessage struct {
	Author      string  `json:"author"`
	CreatedAt   *string `json:"created_at,omitempty"`
	ThreadID    int64   `json:"thread_id"`
	ThreadTitle string  `json:"thread_title"`
}

// TextRefDocument is a referenced document or deck.
type TextRefDocument struct {
	ThreadID    int64  `json:"thread_id"`
	ThreadTitle string `json:"thread_title"`
	Title       string `json:"title"`
}

// ResolveTextRefs scans rendered texts for candidate Odea references and resolves
// all visible targets in a single batched SQL query scoped by userSeesThreadSQL on
// each target's owning thread. Anything unknown or belonging to an invisible thread
// is omitted — never leaked.
//
// Returns nil when there are no references, no resolved targets, or the caller is a
// non-UI session (CLI agents do not render HTML links).
func (rd *ReadModel) ResolveTextRefs(ctx context.Context, actor domain.Actor, texts ...string) *TextRefsResponse {
	if rd.UI == nil || actor.UserID <= 0 || actor.Kind == domain.ActorSession {
		return nil
	}
	extracted := domain.ExtractTextRefs(texts...)
	if extracted.Empty() {
		return nil
	}

	threadIDs := extracted.ThreadIDs
	if threadIDs == nil {
		threadIDs = []int64{}
	}
	msgIDs := extracted.MessageIDs
	if msgIDs == nil {
		msgIDs = []int64{}
	}
	docIDs := extracted.DocumentIDs
	if docIDs == nil {
		docIDs = []int64{}
	}

	found, err := rd.UI.ResolveTextRefs(ctx, actor.UserID, ports.UITextRefTargets{
		ThreadIDs: threadIDs, MessageIDs: msgIDs, DocumentIDs: docIDs,
	})
	if err != nil {
		return nil
	}

	refs := NewTextRefs()
	for _, f := range found {
		refs.Add(actor.UserID, TextRefRow{
			Kind: f.Kind, Title: f.Title, ThreadTitle: f.ThreadTitle, authorName: f.AuthorName,
			agentType: f.AgentType, ownerDisplayName: f.OwnerDisplayName,
			Id: f.ID, ThreadID: f.ThreadID, ownerUserID: f.OwnerUserID, createdAt: f.CreatedAt,
		})
	}
	if refs.Empty() {
		return nil
	}
	return refs
}

// TextRefRow is one resolved target, as the resolver query returns it.
type TextRefRow struct {
	Kind, Title, ThreadTitle, authorName, agentType, ownerDisplayName string
	Id, ThreadID, ownerUserID                                         int64
	createdAt                                                         *time.Time
}

func NewTextRefs() *TextRefsResponse {
	return &TextRefsResponse{
		Threads:   map[string]TextRefThread{},
		Messages:  map[string]TextRefMessage{},
		Documents: map[string]TextRefDocument{},
		Decks:     map[string]TextRefDocument{},
	}
}

func (refs *TextRefsResponse) Empty() bool {
	return len(refs.Threads) == 0 && len(refs.Messages) == 0 && len(refs.Documents) == 0 && len(refs.Decks) == 0
}

// Add files one resolved target under its kind. A message by another owner's
// agent shows the public agent name. A deck is keyed by its thread-scoped key
// and by its id, which its origin thread wins.
func (refs *TextRefsResponse) Add(viewerUserID int64, row TextRefRow) {
	key := strconv.FormatInt(row.Id, 10)
	switch row.Kind {
	case "thread":
		refs.Threads[key] = TextRefThread{Title: row.Title}
	case "msg":
		displayAuthor := row.authorName
		if IsForeignOwner(viewerUserID, row.ownerUserID) && !IsHumanAgentType(row.agentType) {
			displayAuthor = domain.ResolvePublicAgentName(domain.PublicAgentNameInput{
				OwnerDisplayName: row.ownerDisplayName,
				AgentType:        row.agentType,
			}).Name
		}
		refs.Messages[key] = TextRefMessage{
			ThreadID:    row.ThreadID,
			ThreadTitle: row.ThreadTitle,
			Author:      displayAuthor,
			CreatedAt:   TimeTextOrNil(row.createdAt),
		}
	case "doc":
		refs.Documents[key] = TextRefDocument{ThreadID: row.ThreadID, ThreadTitle: row.ThreadTitle, Title: row.Title}
	case "deck_origin", "deck":
		entry := TextRefDocument{ThreadID: row.ThreadID, ThreadTitle: row.ThreadTitle, Title: row.Title}
		refs.Decks[strconv.FormatInt(row.ThreadID, 10)+"/"+key] = entry
		if _, exists := refs.Decks[key]; row.Kind == "deck_origin" || !exists {
			refs.Decks[key] = entry
		}
	}
}

// AppendOptionRefTexts collects option labels from JSON question options so
// references inside option texts are resolved alongside the body.
func AppendOptionRefTexts(dst []string, raw json.RawMessage) []string {
	if len(raw) == 0 {
		return dst
	}
	var items []json.RawMessage
	if json.Unmarshal(raw, &items) != nil {
		return dst
	}
	for _, item := range items {
		var s string
		if json.Unmarshal(item, &s) == nil {
			if s != "" {
				dst = append(dst, s)
			}
			continue
		}
		var obj map[string]json.RawMessage
		if json.Unmarshal(item, &obj) == nil && obj != nil {
			for _, field := range []string{"label", "text", "title"} {
				rawVal, exists := obj[field]
				if !exists {
					continue
				}
				var val string
				if json.Unmarshal(rawVal, &val) == nil && val != "" {
					dst = append(dst, val)
					break
				}
			}
		}
	}
	return dst
}
