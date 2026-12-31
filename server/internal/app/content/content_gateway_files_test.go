package content

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type guestFilesRepo struct {
	contentports.AttachmentRepository
	contentports.GatewayMessageRepository
	contentports.GatewayRuntimeRepository
	docs    *guestDocsRepo
	gw      domain.GatewayRecord
	files   map[int64]domain.Attachment
	carried map[int64]bool
}

func (r *guestFilesRepo) GetAttachment(_ context.Context, _, attID int64) (domain.Attachment, error) {
	att, ok := r.files[attID]
	if !ok {
		return domain.Attachment{}, domain.ErrNotFound
	}
	return att, nil
}

func (r *guestFilesRepo) GatewayFileInReadableMessage(_ context.Context, _, attID int64, _ *int64) (bool, error) {
	return r.carried[attID], nil
}

func (r *guestFilesRepo) ListGatewayFileDeckIDs(_ context.Context, _, attID int64) ([]int64, error) {
	var ids []int64
	for id, deck := range r.docs.decks {
		for _, b := range deck.Blocks {
			if b.AttachmentID != nil && *b.AttachmentID == attID {
				ids = append(ids, id)
			}
		}
	}
	return ids, nil
}

func (r *guestFilesRepo) GetGatewayByID(context.Context, int64) (domain.GatewayRecord, error) {
	return r.gw, nil
}

func guestFileDeck(id, attID int64, edit func(*domain.Deck)) domain.Deck {
	deck := guestTestDeck(id, "text")
	deck.Blocks = append(deck.Blocks, domain.Block{ID: id*10 + 1, DeckID: id, Type: "attachment", AttachmentID: &attID, Version: 1})
	if edit != nil {
		edit(&deck)
	}
	return deck
}

func TestGuestFileFollowsTheVisibilityOfWhatHoldsIt(t *testing.T) {
	t.Parallel()
	const attID = int64(5)
	archived := guestTestAfter
	rowID := int64(900)
	cases := []struct {
		name     string
		deck     func(*domain.Deck)
		row      *domain.Document
		noDeck   bool
		carried  bool
		archived bool
		missing  bool
		readable bool
	}{
		{name: "carried by a readable message", noDeck: true, carried: true, readable: true},
		{name: "held by a readable document", readable: true},
		{name: "held by a readable document with a row", deck: func(d *domain.Deck) { d.LegacyDocumentID = &rowID },
			row: &domain.Document{ID: rowID, ThreadID: guestTestThread, Audience: "human", CreatedAt: guestTestAfter}, readable: true},
		{name: "nothing holds it", noDeck: true},
		{name: "nonexistent", carried: true, missing: true},
		{name: "archived file", carried: true, archived: true},
		{name: "draft", deck: func(d *domain.Deck) { d.State = "draft" }},
		{name: "document for agents", deck: func(d *domain.Deck) { d.Audience = "agents" }},
		{name: "older than the entry", deck: func(d *domain.Deck) { d.CreatedAt = guestTestBefore }},
		{name: "another thread", deck: func(d *domain.Deck) { d.ThreadID, d.OriginThreadID = 99, 99 }},
		{name: "archived document", deck: func(d *domain.Deck) { d.ArchivedAt = &archived }},
		{name: "archived panel", deck: func(d *domain.Deck) { d.Blocks[1].ArchivedAt = &archived }},
		{name: "row the guest may not see", deck: func(d *domain.Deck) { d.LegacyDocumentID = &rowID },
			row: &domain.Document{ID: rowID, ThreadID: guestTestThread, Audience: "agents", CreatedAt: guestTestAfter}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			docs := &guestDocsRepo{rows: map[int64]domain.Document{}, decks: map[int64]domain.Deck{}}
			if !tc.noDeck {
				deck := guestFileDeck(3, attID, tc.deck)
				docs.decks[deck.ID] = deck
				if tc.row != nil {
					row := *tc.row
					row.DeckID = &deck.ID
					docs.rows[row.ID] = row
				}
			}
			repo := &guestFilesRepo{docs: docs, files: map[int64]domain.Attachment{}, carried: map[int64]bool{attID: tc.carried}}
			if !tc.missing {
				att := domain.Attachment{ID: attID, ThreadID: guestTestThread, Name: "a.png"}
				if tc.archived {
					att.ArchivedAt = &archived
				}
				repo.files[attID] = att
			}
			svc := NewService(nil, Stores{Documents: docs, Decks: docs, Attachments: repo, GatewayMessages: repo}, nil, nil, domain.SecretKeyRing{})
			_, err := svc.guestReadableAttachment(context.Background(), guestTestGateway(), attID)
			if tc.readable && err != nil {
				t.Fatalf("err = %v, want readable", err)
			}
			if !tc.readable && !errors.Is(err, errGuestFileNotFound) {
				t.Fatalf("err = %v, want the one refusal", err)
			}
		})
	}
}

func TestGuestFileNeedsALiveGatewayThatReads(t *testing.T) {
	t.Parallel()
	now := guestTestAfter
	revoked := guestTestAfter.Add(-time.Minute)
	for _, tc := range []struct {
		name   string
		edit   func(*domain.GatewayRecord)
		status int
	}{
		{"revoked", func(g *domain.GatewayRecord) { g.RevokedAt = &revoked }, http.StatusUnauthorized},
		{"expired", func(g *domain.GatewayRecord) { g.ExpiresAt = revoked }, http.StatusUnauthorized},
		{"write only", func(g *domain.GatewayRecord) { g.Permissions = domain.GatewayPermissionWriteOnly }, http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			gateway := guestTestGateway()
			gateway.ExpiresAt = now.Add(time.Hour)
			tc.edit(&gateway)
			repo := &guestFilesRepo{gw: gateway}
			svc := NewService(nil, Stores{GatewayRuntime: repo}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
			_, _, err := svc.OpenGatewayAttachment(context.Background(), domain.Actor{Kind: domain.ActorGateway, GatewayID: gateway.ID}, 5)
			var ref *domain.Refusal
			if !errors.As(err, &ref) || ref.Status != tc.status {
				t.Fatalf("err = %v, want status %d", err, tc.status)
			}
		})
	}
}
