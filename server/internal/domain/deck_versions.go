package domain

import (
	"fmt"
	"time"
)

// Round 0: the message names no version and covers them all.
type DeckSend struct {
	Round int
	At    time.Time
}

// A send of version V takes the earlier versions too, never a later one (#2407).
func DeckAnswerUnsent(round int, at time.Time, sends []DeckSend) bool {
	for _, s := range sends {
		if (s.Round == 0 || s.Round >= round) && !at.After(s.At) {
			return false
		}
	}
	return true
}

type DeckVersionOpened struct {
	ForAgents   bool
	Read        bool
	HasChoice   bool
	HasHumanRem bool
}

func (o DeckVersionOpened) Opened() bool {
	return !o.ForAgents && (o.Read || o.HasChoice || o.HasHumanRem)
}

func AuthorChangeOpensVersion(state DeckState, opened bool) bool {
	return state == DeckStateReviewed || (state == DeckStateReady && opened)
}

func ReaderRound(state string, round int, named *int) int {
	read := max(DeckRoundForHuman(state, round, round), 1)
	if named == nil || *named <= 0 || *named > read {
		return read
	}
	return *named
}

func GestureMovesDeck(state string, round, sent int) bool {
	return sent >= max(DeckRoundForHuman(state, round, round), 1)
}

func DeckSendNote(threadID, deckID int64, sent, current int, draft bool) string {
	if current <= 1 {
		return ""
	}
	note := fmt.Sprintf("Answered on version %d.", sent)
	switch {
	case current <= sent:
		return note
	case draft:
		return note + fmt.Sprintf(" Version %d is a draft not sent yet; once all your changes are in: `odea doc ready %d %d`.", current, threadID, deckID)
	}
	return note + fmt.Sprintf(" Version %d has been delivered since.", current)
}

type DeckRoundAnswer struct {
	DeckID  int64
	Round   int
	BlockID int64
	ByAgent int64
	Status  *string
	At      time.Time
}
