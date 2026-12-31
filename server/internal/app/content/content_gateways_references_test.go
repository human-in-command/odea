package content

import (
	"bytes"
	"context"
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

func guestReferenceLines(t *testing.T, docs *guestDocsRepo, gw domain.GatewayRecord, rows ...contentports.GatewayMessageRow) []domain.GatewayMessage {
	t.Helper()
	lines := &guestPaginationRepo{rows: rows}
	svc := NewService(nil, Stores{Documents: docs, Decks: docs, GatewayMessages: lines, GatewayRuntime: lines}, nil, nil, domain.SecretKeyRing{})
	msgs, _, _, err := svc.readGuestLines(context.Background(), gw, 0)
	if err != nil {
		t.Fatalf("readGuestLines: %v", err)
	}
	if len(msgs) != len(rows) {
		t.Fatalf("lines = %d, want %d", len(msgs), len(rows))
	}
	return msgs
}

func TestGuestLineNamesOnlyADocumentTheGuestSees(t *testing.T) {
	t.Parallel()
	docs := &guestDocsRepo{rows: map[int64]domain.Document{
		1: {ID: 1, ThreadID: guestTestThread, Title: "Shown", Audience: "human", CreatedAt: guestTestAfter},
		2: {ID: 2, ThreadID: guestTestThread, Title: "For agents", Audience: "agents", CreatedAt: guestTestAfter},
		3: {ID: 3, ThreadID: guestTestThread, Title: "Older", Audience: "human", CreatedAt: guestTestBefore},
		4: {ID: 4, ThreadID: guestTestThread, Title: "Archived", Audience: "human", CreatedAt: guestTestAfter, ArchivedAt: &guestTestAfter},
	}}
	var rows []contentports.GatewayMessageRow
	for i, docID := range []int64{1, 2, 3, 4, 99} {
		row := guestVisibleMessageRow(int64(i + 1))
		row.ViewingDoc = &docID
		rows = append(rows, row)
	}
	msgs := guestReferenceLines(t, docs, guestTestGateway(), rows...)
	if got := msgs[0].Document; got == nil || *got != (domain.GatewayDocumentRef{ID: 1, Title: "Shown"}) {
		t.Fatalf("visible document = %+v", got)
	}
	for _, m := range msgs[1:] {
		if m.Document != nil {
			t.Fatalf("message %d names a hidden document: %+v", m.ID, *m.Document)
		}
	}
}

func TestGuestLineRepliesOnlyToALineTheGuestReads(t *testing.T) {
	t.Parallel()
	targets := []*contentports.GatewayReplyTarget{
		{ID: 101, Kind: domain.MessageKindMessage},
		{ID: 102, Kind: domain.MessageKindSystem, Event: "closed"},
		{ID: 103, Kind: domain.MessageKindSystem, Event: "document"},
		{ID: 104, Kind: domain.MessageKindSystem, Event: "invited", EventData: json.RawMessage(`{"cause": "gateway", "gateway_id": 2}`)},
		nil, // deleted, archived or older than the guest's entry
	}
	var rows []contentports.GatewayMessageRow
	for i, target := range targets {
		row := guestVisibleMessageRow(int64(i + 1))
		row.ReplyTarget = target
		rows = append(rows, row)
	}
	msgs := guestReferenceLines(t, &guestDocsRepo{}, guestTestGateway(), rows...)
	want := []int64{101, 102, 0, 0, 0}
	for i, m := range msgs {
		got := int64(0)
		if m.ReplyTo != nil {
			got = *m.ReplyTo
		}
		if got != want[i] {
			t.Errorf("message %d reply = %d, want %d", m.ID, got, want[i])
		}
	}
}

func TestGuestLineIsMineByAuthorNotByName(t *testing.T) {
	t.Parallel()
	gw := guestTestGateway()
	gw.Name = "Ann"
	own, namesake := guestVisibleMessageRow(1), guestVisibleMessageRow(2)
	own.AuthorAgentID, namesake.AuthorAgentID = gw.AgentID, gw.AgentID+1
	own.Message.Author, namesake.Message.Author = "Ann", "Anna"
	own.Attachments = []contentports.GatewayMessageFile{{ID: 7, Name: "notes.txt", ContentType: "text/plain"}}
	system := guestHiddenSystemRow(3)
	system.Event, system.AuthorAgentID = "closed", gw.AgentID
	system.Attachments = []contentports.GatewayMessageFile{{ID: 8, Name: "internal.txt", ContentType: "text/plain"}}

	msgs := guestReferenceLines(t, &guestDocsRepo{}, gw, own, namesake, system)
	if !msgs[0].Mine || msgs[1].Mine || msgs[2].Mine {
		t.Fatalf("mine = %v %v %v, want true false false", msgs[0].Mine, msgs[1].Mine, msgs[2].Mine)
	}
	if len(msgs[0].Attachments) != 1 || msgs[0].Attachments[0].Name != "notes.txt" {
		t.Fatalf("own files = %+v, want notes.txt", msgs[0].Attachments)
	}
	if len(msgs[2].Attachments) != 0 {
		t.Fatalf("a system line lists %d files, want none", len(msgs[2].Attachments))
	}
}

func TestGuestLineReadsEveryFileNameOfItsMessage(t *testing.T) {
	t.Parallel()
	ring, err := domain.NewSecretKeyRing("guest-files", bytes.Repeat([]byte{3}, domain.SecretKeySizeBytes))
	if err != nil {
		t.Fatal(err)
	}
	gateway := guestTestGateway()
	row := guestVisibleMessageRow(1)
	var files []contentports.GatewayMessageFile
	for i, name := range []string{"first.txt", "second.txt"} {
		stored, keyID, err := domain.EncryptAttachmentName(domain.ContentEncryptionOn, ring, gateway.ThreadID, name)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, contentports.GatewayMessageFile{ID: int64(i + 1), Name: stored, ContentType: "text/plain", ContentKeyID: keyID})
	}
	row.Attachments = files
	repo := &guestPaginationRepo{rows: []contentports.GatewayMessageRow{row}}
	svc := NewService(nil, Stores{GatewayMessages: repo, GatewayRuntime: repo}, nil, nil, ring)
	msgs, _, _, err := svc.readGuestLines(context.Background(), gateway, 0)
	if err != nil {
		t.Fatalf("readGuestLines: %v", err)
	}
	if len(msgs) != 1 {
		t.Fatalf("lines = %d, want 1", len(msgs))
	}
	var names []string
	for _, f := range msgs[0].Attachments {
		names = append(names, f.Name)
	}
	if len(names) != 2 || names[0] != "first.txt" || names[1] != "second.txt" {
		t.Fatalf("file names = %q, want first.txt then second.txt", names)
	}
}
