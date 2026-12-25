package domain

import "time"

// DeckSend is one feedback gesture already posted on a deck: the version it answered
// (0 when its message names none, which covers every version) and when.
type DeckSend struct {
	Round int
	At    time.Time
}

// DeckAnswerUnsent reports whether something the human wrote on version `round` at
// `at` has yet to leave. A send of version V takes what was written before it on the
// versions up to V, never what was written on a later one.
func DeckAnswerUnsent(round int, at time.Time, sends []DeckSend) bool {
	for _, s := range sends {
		if (s.Round == 0 || s.Round >= round) && !at.After(s.At) {
			return false
		}
	}
	return true
}

// DeckVersionOpened is what tells that the human has a delivered version in hand.
type DeckVersionOpened struct {
	// ForAgents: a deck for agents is never in the human's hand, even read by one.
	ForAgents bool
	// Read: a visit of this version is recorded after its delivery.
	Read        bool
	HasChoice   bool
	HasHumanRem bool
}

// Opened follows the rule that refuses to withdraw a delivery: opened, answered or
// commented on.
func (o DeckVersionOpened) Opened() bool {
	return !o.ForAgents && (o.Read || o.HasChoice || o.HasHumanRem)
}

// AuthorChangeOpensVersion reports whether a change by an author goes to a new
// version, in draft, instead of the one the deck carries: the version was answered,
// or the human has it in hand. A draft already is the next version.
func AuthorChangeOpensVersion(state DeckState, opened bool) bool {
	return state == DeckStateReviewed || (state == DeckStateReady && opened)
}

// ReaderRound returns the version a gesture of the reader bears on: the one the call
// names, else the one the reader reads. A screen never names a version ahead of it.
func ReaderRound(state string, round int, named *int) int {
	read := max(DeckRoundForHuman(state, round, round), 1)
	if named == nil || *named <= 0 || *named > read {
		return read
	}
	return *named
}

// AnsweredRoundAfter is the last answered version once version `sent` is answered: it
// never goes back.
func AnsweredRoundAfter(previous *int, sent int) int {
	if previous != nil && *previous > sent {
		return *previous
	}
	return sent
}

// GestureMovesDeck reports whether a send or a filing of version `sent` may change the
// deck itself (its state, its filing, its read marks): not once a later version has
// been delivered to the reader.
func GestureMovesDeck(state string, round, sent int) bool {
	return sent >= max(DeckRoundForHuman(state, round, round), 1)
}
