package content

import (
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
	own.AttachmentName = "notes.txt"
	system := guestHiddenSystemRow(3)
	system.Event, system.AuthorAgentID, system.AttachmentName = "closed", gw.AgentID, "internal.txt"

	msgs := guestReferenceLines(t, &guestDocsRepo{}, gw, own, namesake, system)
	if !msgs[0].Mine || msgs[1].Mine || msgs[2].Mine {
		t.Fatalf("mine = %v %v %v, want true false false", msgs[0].Mine, msgs[1].Mine, msgs[2].Mine)
	}
	if msgs[0].AttachmentName != "notes.txt" || msgs[2].AttachmentName != "" {
		t.Fatalf("file names = %q %q", msgs[0].AttachmentName, msgs[2].AttachmentName)
	}
}
