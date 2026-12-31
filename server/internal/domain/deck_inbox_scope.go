package domain

// A scope only narrows what is fetched: the screen's own judge still decides what it shows, so a scope never changes a result.
type DeckInboxScope string

const (
	DeckInboxScopeAll    DeckInboxScope = "all"
	DeckInboxScopeForYou DeckInboxScope = "for_you"
	DeckInboxScopeReader DeckInboxScope = "reader"
)
