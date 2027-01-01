package v3fake

import "odea/shared/apiv3"

func Upload(id int64, name, typ string, size int64) apiv3.AttachmentUploadResponse {
	return apiv3.AttachmentUploadResponse{Attachment: apiv3.AttachmentResponse{ID: id, ThreadID: 88, Name: name,
		Type: typ, ContentType: typ, Size: size, Author: Actor("nexus@host"), CreatedAt: "2026-10-09T18:05:00Z"}}
}

func ArchivedDocument(id int64, title, at string) apiv3.DocumentResponse {
	doc := Document(id, 1, title, "")
	if at != "" {
		doc.ArchivedAt = &at
	}
	return doc
}

func ArchivedDeck(id int64, title, at string) apiv3.DeckResponse {
	deck := apiv3.DeckResponse{ID: id, ThreadID: 88, Title: title, Owner: Actor("nexus@host")}
	if at != "" {
		deck.ArchivedAt = &at
	}
	return deck
}

func PinnedDocument(id int64, title, at string) apiv3.DocumentResponse {
	doc := ArchivedDocument(id, title, "")
	if at != "" {
		doc.PinnedAt = &at
	}
	return doc
}

func PinnedDeck(id int64, title, at string) apiv3.DeckResponse {
	deck := ArchivedDeck(id, title, "")
	if at != "" {
		deck.PinnedAt = &at
	}
	return deck
}
