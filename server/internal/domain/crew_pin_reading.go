package domain

import (
	"slices"
	"time"
)

type CrewPinReading struct {
	DocumentID     int64
	SourceThreadID int64
	PinnedAt       time.Time
	Origin         StructureOrigin
	Audience       CrewAudience
	IsKept         bool
	IsReadByOwner  bool
	TakesPart      bool
}

func (reading CrewPinReading) IsOpenTo(actor Actor) bool {
	return reading.IsKept && reading.IsReadByOwner && reading.Audience.Includes(actor) &&
		(actor.Kind == ActorOperator || reading.TakesPart)
}

func OpenCrewPins(readings []CrewPinReading, actor Actor) []CrewPinReading {
	var open []CrewPinReading
	for _, reading := range readings {
		isListed := slices.ContainsFunc(open, func(listed CrewPinReading) bool { return listed.DocumentID == reading.DocumentID })
		if !isListed && reading.IsOpenTo(actor) {
			open = append(open, reading)
		}
	}
	return open
}

func BlocksCarryAttachment(blocks []Block, attachmentID int64) bool {
	return slices.ContainsFunc(blocks, func(block Block) bool {
		return block.ArchivedAt == nil && block.AttachmentID != nil && *block.AttachmentID == attachmentID
	})
}

func (reading CrewPinReading) AsReadOnly(deck Deck) Deck {
	pinnedAt, origin := reading.PinnedAt, reading.Origin
	deck.IsOrigin, deck.AccessMode = false, DeckAccessModeRead
	deck.PinnedAt, deck.PinnedBy, deck.StructureOrigin = &pinnedAt, "", &origin
	return deck
}

func (reading CrewPinReading) HideSource(deck Deck, threadID int64) Deck {
	deck.ThreadID, deck.OriginThreadID, deck.OriginThreadSubject = threadID, threadID, ""
	deck.OriginHasActiveGateway = false
	deck.Blocks = slices.Clone(deck.Blocks)
	for index := range deck.Blocks {
		deck.Blocks[index].ThreadID = threadID
	}
	return deck
}
