package v3fake

import "odea/shared/apiv3"

// The builders of the operations tests: each one returns the shared type of
// its route, the fields the tests read completed.

// Upload is the reply to the deposit of a file in thread 88.
func Upload(id int64, name, typ string, size int64) apiv3.AttachmentUploadResponse {
	return apiv3.AttachmentUploadResponse{Attachment: apiv3.AttachmentResponse{ID: id, ThreadID: 88, Name: name,
		Type: typ, ContentType: typ, Size: size, Author: Actor("nexus@host"), CreatedAt: "2026-10-09T18:05:00Z"}}
}

// ArchivedDocument is the document `id` of thread 88 as the server returns it,
// archived at `at`, or live when `at` is empty.
func ArchivedDocument(id int64, title, at string) apiv3.DocumentResponse {
	doc := Document(id, 1, title, "") // no audience, as the fixtures of the tests had it
	if at != "" {
		doc.ArchivedAt = &at
	}
	return doc
}

// ArchivedDeck is the deck `id` of thread 88 as the server returns it, archived
// at `at`, or live when `at` is empty.
func ArchivedDeck(id int64, title, at string) apiv3.DeckResponse {
	deck := apiv3.DeckResponse{ID: id, ThreadID: 88, Title: title, Owner: Actor("nexus@host")}
	if at != "" {
		deck.ArchivedAt = &at
	}
	return deck
}

// PinnedDocument is a document of thread 88 as the server returns it, pinned
// at `at`, or not pinned when `at` is empty.
func PinnedDocument(id int64, title, at string) apiv3.DocumentResponse {
	doc := ArchivedDocument(id, title, "")
	if at != "" {
		doc.PinnedAt = &at
	}
	return doc
}

// PinnedDeck is the deck `id` of thread 88 as the server returns it, pinned at
// `at`, or not pinned when `at` is empty.
func PinnedDeck(id int64, title, at string) apiv3.DeckResponse {
	deck := ArchivedDeck(id, title, "")
	if at != "" {
		deck.PinnedAt = &at
	}
	return deck
}
