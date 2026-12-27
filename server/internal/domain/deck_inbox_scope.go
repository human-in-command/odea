package domain

// DeckInboxScope names the deck inbox rows a read asks the store for. A scope
// only narrows what is fetched: the screen's own judge still decides what it
// shows, so a scope never changes a result, only the work done to find it.
type DeckInboxScope string

const (
	// DeckInboxScopeAll is every visible deck inbox row: the Documents screen.
	DeckInboxScopeAll DeckInboxScope = "all"
	// DeckInboxScopeForYou leaves out the rows For you never shows: archived,
	// agent audience, and reviewed unless taken out unanswered. A filed deck stays.
	DeckInboxScopeForYou DeckInboxScope = "for_you"
	DeckInboxScopeReader DeckInboxScope = "reader"
)
