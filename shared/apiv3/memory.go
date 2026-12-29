package apiv3

// Paths of the memory routes, both read with GET.
const (
	MemorySearchPath = "/api/v3/search"
	MemoryRecallPath = "/api/v3/threads/{thread_id}/recall"
)

// MemorySearchScope narrows a memory search to one kind of object. The empty
// scope searches every kind.
type MemorySearchScope string

// Memory search scopes.
const (
	MemorySearchScopeThreads   MemorySearchScope = "threads"
	MemorySearchScopeMessages  MemorySearchScope = "messages"
	MemorySearchScopeDocuments MemorySearchScope = "documents"
	MemorySearchScopeDecisions MemorySearchScope = "decisions"
)

// AllMemorySearchScopes returns every memory search scope.
func AllMemorySearchScopes() []MemorySearchScope {
	return []MemorySearchScope{
		MemorySearchScopeThreads,
		MemorySearchScopeMessages,
		MemorySearchScopeDocuments,
		MemorySearchScopeDecisions,
	}
}

// Valid reports whether s is one of the closed list.
func (s MemorySearchScope) Valid() bool {
	switch s {
	case MemorySearchScopeThreads, MemorySearchScopeMessages, MemorySearchScopeDocuments, MemorySearchScopeDecisions:
		return true
	default:
		return false
	}
}

// MemoryResultKind is the kind of object a memory search result points to.
type MemoryResultKind string

// Memory result kinds.
const (
	MemoryResultKindThread   MemoryResultKind = "thread"
	MemoryResultKindMessage  MemoryResultKind = "message"
	MemoryResultKindDocument MemoryResultKind = "document"
	MemoryResultKindDecision MemoryResultKind = "decision"
)

// AllMemoryResultKinds returns every memory result kind.
func AllMemoryResultKinds() []MemoryResultKind {
	return []MemoryResultKind{
		MemoryResultKindThread,
		MemoryResultKindMessage,
		MemoryResultKindDocument,
		MemoryResultKindDecision,
	}
}

// Valid reports whether k is one of the closed list.
func (k MemoryResultKind) Valid() bool {
	switch k {
	case MemoryResultKindThread, MemoryResultKindMessage, MemoryResultKindDocument, MemoryResultKindDecision:
		return true
	default:
		return false
	}
}

// MemoryDecisionSource says where a decision is read from: an answered card,
// or a decision entry of the thread's register.
type MemoryDecisionSource string

// Memory decision sources.
const (
	MemoryDecisionSourceCard     MemoryDecisionSource = "card"
	MemoryDecisionSourceRegister MemoryDecisionSource = "register"
)

// AllMemoryDecisionSources returns every memory decision source.
func AllMemoryDecisionSources() []MemoryDecisionSource {
	return []MemoryDecisionSource{MemoryDecisionSourceCard, MemoryDecisionSourceRegister}
}

// Valid reports whether s is one of the closed list.
func (s MemoryDecisionSource) Valid() bool {
	switch s {
	case MemoryDecisionSourceCard, MemoryDecisionSourceRegister:
		return true
	default:
		return false
	}
}

// MemoryRecallBlock names one block of a thread recall, in reading order.
type MemoryRecallBlock string

// Memory recall blocks.
const (
	MemoryRecallBlockHeader           MemoryRecallBlock = "header"
	MemoryRecallBlockThreadDecisions  MemoryRecallBlock = "thread_decisions"
	MemoryRecallBlockProjectDecisions MemoryRecallBlock = "project_decisions"
	MemoryRecallBlockPinnedDocuments  MemoryRecallBlock = "pinned_documents"
	MemoryRecallBlockOpenRequests     MemoryRecallBlock = "open_requests"
	MemoryRecallBlockMessages         MemoryRecallBlock = "messages"
	MemoryRecallBlockContinuation     MemoryRecallBlock = "continuation"
)

// AllMemoryRecallBlocks returns every memory recall block, in reading order.
func AllMemoryRecallBlocks() []MemoryRecallBlock {
	return []MemoryRecallBlock{
		MemoryRecallBlockHeader,
		MemoryRecallBlockThreadDecisions,
		MemoryRecallBlockProjectDecisions,
		MemoryRecallBlockPinnedDocuments,
		MemoryRecallBlockOpenRequests,
		MemoryRecallBlockMessages,
		MemoryRecallBlockContinuation,
	}
}

// Valid reports whether b is one of the closed list.
func (b MemoryRecallBlock) Valid() bool {
	switch b {
	case MemoryRecallBlockHeader,
		MemoryRecallBlockThreadDecisions,
		MemoryRecallBlockProjectDecisions,
		MemoryRecallBlockPinnedDocuments,
		MemoryRecallBlockOpenRequests,
		MemoryRecallBlockMessages,
		MemoryRecallBlockContinuation:
		return true
	default:
		return false
	}
}

// MemorySearchResult is one line of a memory search: what was found, where,
// when, by whom, a short excerpt and the command that opens it.
type MemorySearchResult struct {
	Kind          MemoryResultKind `json:"kind"`
	ID            int64            `json:"id"`
	ThreadID      int64            `json:"thread_id"`
	ThreadSubject string           `json:"thread_subject"`
	At            string           `json:"at"`
	Author        string           `json:"author,omitempty"`
	Excerpt       string           `json:"excerpt"`
	Open          string           `json:"open"`
	// The fields below belong to a decision result only, and are omitted for
	// the others. Question is absent for a register entry; Answer is the chosen
	// options, one per line, or the entry's text; AnswerText is the words the
	// person wrote; Automatic is true when Odea sent the answer. Each text is
	// cut to its limit with an ellipsis.
	Question   string `json:"question,omitempty"`
	Answer     string `json:"answer,omitempty"`
	AnswerText string `json:"answer_text,omitempty"`
	Automatic  bool   `json:"automatic,omitempty"`
}

// MemoryJoinableThread is a thread the caller may join where the search found
// matches: its subject, the number of matches and the command to join it.
type MemoryJoinableThread struct {
	ThreadID int64  `json:"thread_id"`
	Subject  string `json:"subject"`
	Matches  int    `json:"matches"`
	Join     string `json:"join"`
}

// MemorySearchResponse is a page of memory search results, most recent first;
// Next is the cursor of the following page, empty on the last one.
type MemorySearchResponse struct {
	Results  []MemorySearchResult   `json:"results"`
	Joinable []MemoryJoinableThread `json:"joinable"`
	Next     string                 `json:"next,omitempty"`
}

// MemoryRecallResponse is the bounded recall of one thread: its text, and the
// blocks that were cut to fit.
type MemoryRecallResponse struct {
	ThreadID int64               `json:"thread_id"`
	Text     string              `json:"text"`
	Cut      []MemoryRecallBlock `json:"cut"`
}
