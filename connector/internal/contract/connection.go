package contract

import "time"

// Common to all tools. Never a token nor an e-mail address: only a state, since when, and why.

const (
	Connected    = "connected"
	Disconnected = "disconnected"
	Unknown      = "unknown"
)

type ConnectionState struct {
	State     string
	Since     time.Time
	Reason    string
	Source    string
	ExpiresAt time.Time
	Pending   int
}

// Called at each heartbeat (every few seconds): an expensive read must space itself out.
type Connection interface {
	Connection() ConnectionState
}

// Called when the connection comes back: a model list read while it was cut is only a fallback, so the next declaration reads it again.
type ModelsRefresher interface {
	RefreshModels()
}

// The login's output never leaves the machine: it can carry the account's e-mail address. A token stays on the machine too.

type Login interface {
	Link() string
	UserCode() string
	AwaitsCode() bool
	Paste(code string) error
	Finish() <-chan LoginOutcome
	Abandon()
}

// Message: a sentence written by the adapter for the card, never the raw output of the tool.
type LoginOutcome struct {
	Connected bool
	Message   string
}

type Reconnection interface {
	// Returns as soon as the link is known, or an error in plain words, without any secret.
	Reconnect() (Login, error)
}
