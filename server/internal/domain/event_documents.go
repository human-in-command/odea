package domain

import "strings"

// DocumentEvent records a document or deck lifecycle event.
type DocumentEvent struct {
	AccessMode          string                `json:"access_mode,omitempty"`
	Action              DocumentAction        `json:"action,omitempty"`
	Actor               EventActor            `json:"actor"`
	ArchiveAction       DocumentArchiveAction `json:"archive_action,omitempty"`
	ArchiveRaw          string                `json:"-"`
	Audience            string                `json:"audience,omitempty"`
	BlockCount          int                   `json:"block_count,omitempty"`
	Blocks              []int64               `json:"blocks,omitempty"`
	Deck                bool                  `json:"deck,omitempty"`
	DeckID              int64                 `json:"deck_id,omitempty"`
	Deleted             bool                  `json:"deleted,omitempty"`
	Detail              string                `json:"detail,omitempty"`
	DocumentID          int64                 `json:"document_id,omitempty"`
	Done                bool                  `json:"done,omitempty"`
	EffectiveAccessMode string                `json:"effective_access_mode,omitempty"`
	Feedback            bool                  `json:"feedback,omitempty"`
	Filed               bool                  `json:"filed,omitempty"`
	Files               int                   `json:"files,omitempty"`
	LastAt              string                `json:"last_at,omitempty"`
	Nature              string                `json:"nature,omitempty"`
	OriginThreadID      int64                 `json:"origin_thread_id,omitempty"`
	PinAction           DocumentPinAction     `json:"pin_action,omitempty"`
	PinRaw              string                `json:"-"`
	Round               int                   `json:"round,omitempty"`
	Summary             string                `json:"summary,omitempty"`
	ThreadID            int64                 `json:"thread_id,omitempty"`
	Title               string                `json:"title"`
	Updates             int                   `json:"updates,omitempty"`
	Version             *int                  `json:"version,omitempty"`
}

func (DocumentEvent) Kind() EventKind { return EventKindDocument }
func (DocumentEvent) threadEvent()    {}

// Required verifies that DocumentEvent has an actor name and a title.
func (e DocumentEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Title) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// BlockStatusEvent records a decision status set on a review deck block.
type BlockStatusEvent struct {
	Actor      EventActor          `json:"actor"`
	BlockID    int64               `json:"block_id,omitempty"`
	DocumentID int64               `json:"document_id,omitempty"`
	Excerpt    string              `json:"excerpt"`
	Label      string              `json:"label,omitempty"`
	Status     BlockDecisionStatus `json:"status,omitempty"`
	StatusRaw  string              `json:"-"`
	Title      string              `json:"title,omitempty"`
}

func (BlockStatusEvent) Kind() EventKind { return EventKindBlockStatus }
func (BlockStatusEvent) threadEvent()    {}

// Required verifies that BlockStatusEvent has an actor name and an excerpt.
func (e BlockStatusEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Excerpt) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// BlockRemarkEvent records a remark added on a review deck block.
type BlockRemarkEvent struct {
	Actor      EventActor `json:"actor"`
	BlockID    int64      `json:"block_id,omitempty"`
	DocumentID int64      `json:"document_id,omitempty"`
	Excerpt    string     `json:"excerpt"`
	Title      string     `json:"title,omitempty"`
}

func (BlockRemarkEvent) Kind() EventKind { return EventKindBlockRemark }
func (BlockRemarkEvent) threadEvent()    {}

// Required verifies that BlockRemarkEvent has an actor name and an excerpt.
func (e BlockRemarkEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Excerpt) == "" {
		return ErrIncompleteEvent
	}
	return nil
}

// DocumentRemarkEvent records a remark added on a document as a whole.
type DocumentRemarkEvent struct {
	Actor      EventActor `json:"actor"`
	DocumentID int64      `json:"document_id,omitempty"`
	Title      string     `json:"title"`
}

func (DocumentRemarkEvent) Kind() EventKind { return EventKindDocumentRemark }
func (DocumentRemarkEvent) threadEvent()    {}

// Required verifies that DocumentRemarkEvent has an actor name and a title.
func (e DocumentRemarkEvent) Required() error {
	if strings.TrimSpace(e.Actor.Name) == "" || strings.TrimSpace(e.Title) == "" {
		return ErrIncompleteEvent
	}
	return nil
}
