package v3fake

import "odea/shared/apiv3"

// The default answers: a test takes one and completes its fields, so that a
// field renamed in the shared type stops the test from compiling.

// Actor is the identity of an agent known by its handle.
func Actor(handle string) apiv3.ActorIdentity {
	return apiv3.ActorIdentity{Handle: &handle}
}

// Block is a text block of deck 7 in thread 88.
func Block(id, version int64) apiv3.BlockResponse {
	content := "## Besoin\nUn texte."
	return apiv3.BlockResponse{ID: id, DocumentID: 7, ThreadID: 88, Position: 2, Type: apiv3.BlockTypeText,
		Content: &content, Version: int(version), Owner: Actor("nexus@host"),
		ModifiedBy: Actor("nexus@host"), ModifiedAt: "2026-10-09T18:05:00Z"}
}

// BlockCreated is the reply to the addition of a block.
func BlockCreated(block apiv3.BlockResponse) apiv3.BlockCreatedResponse {
	return apiv3.BlockCreatedResponse{Block: block, ID: block.ID, DocumentID: block.DocumentID,
		Position: block.Position, Round: block.Round, Type: block.Type, Version: block.Version}
}

// Document is a document of thread 88.
func Document(id, version int64, title string, audience apiv3.DocumentAudience) apiv3.DocumentResponse {
	return apiv3.DocumentResponse{ID: id, ThreadID: 88, Title: title, Version: int(version),
		Audience: audience, Author: Actor("nexus@host"), CreatedAt: "2026-10-09T18:05:00Z"}
}

// Session is a session as the server lists it for its connector.
func Session(id int64, code, key string) apiv3.Session {
	return apiv3.Session{ID: id, SessionID: id, Code: code, SessionKey: &key, AgentType: "claude-code"}
}
