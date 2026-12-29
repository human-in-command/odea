package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type draftEditStub struct {
	contentports.BlockEditWriteRepository
	contentports.BlockPanelRepository
	written  *string
	panel    contentports.BlockPanel
	reopened []int64
}

func (r *draftEditStub) UpdateBlockEdit(_ context.Context, u contentports.BlockEditUpdate) error {
	r.written = u.Status
	return nil
}

func (r *draftEditStub) InsertBlockEditVersion(context.Context, contentports.BlockEditUpdate, int, int, bool) error {
	return nil
}

func (r *draftEditStub) LockBlockPanel(context.Context, int64) (contentports.BlockPanel, error) {
	if r.panel.ID == 0 {
		return contentports.BlockPanel{}, domain.ErrNotFound
	}
	return r.panel, nil
}

func (r *draftEditStub) ReopenBlockPanel(_ context.Context, panelID int64, _ *string, _ int64, _ *int64, _ time.Time) error {
	r.reopened = append(r.reopened, panelID)
	return nil
}

func editInTheNextDraft(t *testing.T, repo *draftEditStub, status *string) {
	t.Helper()
	svc := &Service{stores: Stores{DeckLifecycle: draftLifecycleStub{}, BlockEditWrites: repo, BlockPanels: repo, PanelClaims: unclaimedPanels{}}}
	err := svc.writeBlockEdit(context.Background(), blockEditWrite{
		actor:   domain.Actor{Kind: domain.ActorSession},
		row:     contentports.BlockEditRow{DeckState: string(domain.DeckStateDraft), DeckRound: 2, Status: status},
		choices: []domain.DeckChoice{{Key: "kept", Label: "Kept"}},
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAPanelEditedInTheNextDraftIsAskedAgain(t *testing.T) {
	t.Parallel()
	kept := "kept"
	repo := &draftEditStub{}
	editInTheNextDraft(t, repo, &kept)
	if domain.IsBlockDecided(repo.written) {
		t.Errorf("the answer of version 1 stayed on the new wording: %v", *repo.written)
	}
}

func TestAContentEditedInTheNextDraftAsksItsPanelAgain(t *testing.T) {
	t.Parallel()
	kept := "kept"
	repo := &draftEditStub{panel: contentports.BlockPanel{ID: 3, Status: &kept}}
	editInTheNextDraft(t, repo, nil)
	if len(repo.reopened) != 1 || repo.reopened[0] != 3 {
		t.Errorf("panels asked again: %v", repo.reopened)
	}
}
