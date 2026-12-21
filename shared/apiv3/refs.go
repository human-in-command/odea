package apiv3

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

// NewTextRefs allocates an empty TextRefsResponse with initialized maps.
func NewTextRefs() *TextRefsResponse {
	return &TextRefsResponse{
		Threads:   map[string]TextRefThread{},
		Messages:  map[string]TextRefMessage{},
		Documents: map[string]TextRefDocument{},
		Decks:     map[string]TextRefDocument{},
	}
}

// Empty reports whether refs holds no resolved targets of any kind.
func (refs *TextRefsResponse) Empty() bool {
	return len(refs.Threads) == 0 && len(refs.Messages) == 0 && len(refs.Documents) == 0 && len(refs.Decks) == 0
}
