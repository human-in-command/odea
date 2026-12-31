package domain

// The two kinds of document are numbered by two separate sequences, so a number alone could name one of each in the same thread.

// Added to the number of a deck made in the guest's own thread without a documents row,
// so that it can never be taken for a row.
const GuestDeckNumberShift int64 = 1 << 32

func GuestSeesDocument(gw GatewayRecord, doc Document, deckState string) bool {
	if doc.ArchivedAt != nil {
		return false
	}
	if doc.Audience == "agents" {
		return false
	}
	if deckState == "draft" {
		return false
	}
	effectiveAt := doc.CreatedAt
	if doc.AttachedAt != nil && doc.AttachedAt.After(effectiveAt) {
		effectiveAt = *doc.AttachedAt
	}
	if !gw.IncludeHistory && effectiveAt.Before(gw.CreatedAt) {
		return false
	}
	return true
}

func DeckBackedByRow(deck Deck) bool {
	return deck.LegacyDocumentID != nil
}

// The number never depends on the other documents of the thread, so it never changes.
func GuestDeckNumber(deck Deck) int64 {
	if deck.IsOrigin {
		return deck.ID + GuestDeckNumberShift
	}
	return deck.ID
}

func SplitGuestNumber(number int64) (int64, bool) {
	if number >= GuestDeckNumberShift {
		return number - GuestDeckNumberShift, true
	}
	return number, false
}
