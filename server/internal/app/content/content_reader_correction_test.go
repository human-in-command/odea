package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
	"odea/shared/apiv3"
)

type correctedPanel struct {
	*panelStub
	claimedPanel
	row      contentports.BlockEditRow
	versions []contentports.BlockEditUpdate
	rounds   []int
}

func (r *correctedPanel) LockBlockDeckForEdit(context.Context, int64, int64) (contentports.LockedBlockDeck, error) {
	return contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true}, nil
}

func (r *correctedPanel) LoadBlockEditRow(context.Context, int64) (contentports.BlockEditRow, error) {
	return r.row, nil
}

func (r *correctedPanel) BlockAttachmentVisible(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *correctedPanel) UpdateBlockEdit(_ context.Context, u contentports.BlockEditUpdate) error {
	r.row.Version, r.row.Status, r.row.Content = u.Version, u.Status, u.Content
	return nil
}

func (r *correctedPanel) InsertBlockEditVersion(_ context.Context, u contentports.BlockEditUpdate, round, _ int, _ bool) error {
	r.versions, r.rounds = append(r.versions, u), append(r.rounds, round)
	return nil
}

func (r *correctedPanel) SetBlockBeside(context.Context, int64, bool) error { return nil }

func correctionService(t *testing.T) (*Service, *correctedPanel) {
	t.Helper()
	kept, content := "kept", "Before"
	panel := &correctedPanel{panelStub: &panelStub{}, row: contentports.BlockEditRow{
		Version: 1, BlockType: "text", Content: &content, Status: &kept,
		DeckState: string(domain.DeckStateReviewed), DeckRound: 1,
	}}
	svc := panelService(panel.panelStub)
	svc.stores.BlockEditReads, svc.stores.BlockEditWrites, svc.stores.PanelClaims = panel, panel, &panel.claimedPanel
	svc.stores.DeckLifecycle = &roundOpenerStub{version: contentports.DeckVersion{State: domain.DeckStateReviewed, Round: 1}}
	svc.stores.Threads = personalThreads{ownerUserID: 1}
	return svc, panel
}

func correct(svc *Service, actor domain.Actor, sessionID *int64, version int, text string) error {
	return svc.EditBlock(context.Background(), actor, EditBlockInput{ThreadID: 10, BlockID: 3, AgentID: 7, SessionID: sessionID, Version: version, Content: &text})
}

var theReader = domain.Actor{Kind: domain.ActorOperator, UserID: 1}

func TestACorrectionByTheReaderKeepsTheVersionAndTheirChoice(t *testing.T) {
	t.Parallel()
	svc, panel := correctionService(t)
	if err := correct(svc, theReader, nil, 1, "After"); err != nil {
		t.Fatal(err)
	}
	if *panel.row.Status != "kept" || panel.row.Version != 2 || *panel.row.Content != "After" {
		t.Errorf("panel: %v v%d %v", *panel.row.Status, panel.row.Version, *panel.row.Content)
	}
	if len(panel.versions) != 1 || panel.rounds[0] != 1 || panel.versions[0].SessionID != nil || panel.versions[0].AgentID != 7 {
		t.Errorf("history: %+v in rounds %v", panel.versions, panel.rounds)
	}
	if opened := svc.stores.DeckLifecycle.(*roundOpenerStub).advanced; opened != 0 {
		t.Errorf("versions opened: %d", opened)
	}
	if len(panel.reopened) != 0 {
		t.Errorf("panels asked again: %v", panel.reopened)
	}
}

func TestTheWriterOfACorrectedPanelIsStaleAndKeepsItsClaim(t *testing.T) {
	t.Parallel()
	svc, panel := correctionService(t)
	session, since := int64(4), time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)
	panel.claim = domain.PanelClaim{SessionID: &session, Since: &since}
	if err := correct(svc, theReader, nil, 1, "After"); err != nil {
		t.Fatal(err)
	}
	if panel.claim.SessionID == nil || *panel.claim.SessionID != session {
		t.Errorf("claim: %+v", panel.claim)
	}
	err := correct(svc, domain.Actor{Kind: domain.ActorSession, UserID: 1, SessionID: session}, &session, 1, "Mine")
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeStaleVersion {
		t.Errorf("write from the older version: %v", err)
	}
}
