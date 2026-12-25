package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

// panelStub is a deck delivered in version 1, whose panel 3 has its answer.
type panelStub struct {
	contentports.BlockPanelRepository
	contentports.BlockArchiveRepository
	contentports.BlockCoreRepository
	contentports.DeckReadRepository
	contentports.DeckThreadLinkRepository
	contentports.DeckThreadPolicyRepository
	contentports.ThreadAgentRepository
	contentports.DeckMetadataRepository
	reopened []int64
}

func (r *panelStub) LockBlockPanel(context.Context, int64) (contentports.BlockPanel, error) {
	kept := "kept"
	return contentports.BlockPanel{ID: 3, Status: &kept}, nil
}

func (r *panelStub) ReopenBlockPanel(_ context.Context, panelID int64, _ *string, _ int64, _ *int64, _ time.Time) error {
	r.reopened = append(r.reopened, panelID)
	return nil
}

func (r *panelStub) ArchivePanelContents(context.Context, int64, int64, *int64, time.Time) error {
	return nil
}

func (r *panelStub) RestorePanelContents(context.Context, int64, int64, *int64, time.Time, time.Time) error {
	return nil
}

func (r *panelStub) LockArchivedBlockDeck(context.Context, int64, int64) (contentports.LockedBlockDeck, error) {
	return contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true}, nil
}

func (r *panelStub) LoadBlockArchiveState(context.Context, int64) (contentports.BlockArchiveState, error) {
	at := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	return contentports.BlockArchiveState{Version: 1, DeckRound: 1, Archived: &at}, nil
}

func (r *panelStub) UpdateBlockArchiveState(context.Context, int64, *time.Time, *int64, int, int64, *int64, time.Time) error {
	return nil
}

func (r *panelStub) InsertBlockArchiveVersion(context.Context, int64, int, int, string, contentports.BlockArchiveState, bool, int64, *int64, time.Time) error {
	return nil
}

func (r *panelStub) GetDeck(context.Context, int64, int64, bool) (domain.Deck, error) {
	choices := []domain.DeckChoice{{Key: "kept", Label: "Kept"}, {Key: "no", Label: "No"}}
	return domain.Deck{ID: 5, ThreadID: 10, Blocks: []domain.Block{{ID: 3, Type: "text", Choices: choices}}}, nil
}

func (r *panelStub) GetDeckThreadLink(context.Context, int64, int64) (domain.DeckThreadLink, error) {
	return domain.DeckThreadLink{IsOrigin: true}, nil
}

func (r *panelStub) GetDeckThreadLinkForUpdate(context.Context, int64, int64) (domain.DeckThreadLink, error) {
	return domain.DeckThreadLink{IsOrigin: true}, nil
}

func (r *panelStub) GetDeckThreadLinkForShare(context.Context, int64, int64) (domain.DeckThreadLink, error) {
	return domain.DeckThreadLink{IsOrigin: true}, nil
}

func (r *panelStub) GetDeckPolicyInfo(context.Context, int64, time.Time) (contentports.DeckPolicyInfo, error) {
	return contentports.DeckPolicyInfo{}, nil
}

func (r *panelStub) GetAgentOwnerUserID(context.Context, int64) (int64, error) { return 1, nil }

func (r *panelStub) GetBlock(context.Context, int64, int64) (domain.Block, error) {
	return domain.Block{ID: 3, DeckID: 5, Type: "text"}, nil
}

func (r *panelStub) CreateBlock(_ context.Context, b domain.Block, _ time.Time) (domain.Block, error) {
	b.ID = 9
	return b, nil
}

func (r *panelStub) RefreshDeckNature(context.Context, int64) error { return nil }

func deliveredDeck() contentports.DeckLifecycleRepository {
	return &roundOpenerStub{version: contentports.DeckVersion{State: domain.DeckStateReady, Round: 1}}
}

func panelService(repo *panelStub) *Service {
	return NewService(&deckInsertStubTx{}, Stores{
		DeckLifecycle: deliveredDeck(), BlockPanels: repo, BlockArchives: repo, Blocks: repo, Decks: repo,
		DeckThreadLinks: repo, DeckThreadPolicies: repo, ThreadAgents: repo, DeckMetadata: repo,
	}, nil, ports.NewFakeClock(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)), domain.SecretKeyRing{})
}

var theAuthor = domain.Actor{Kind: domain.ActorSession, UserID: 1}

func askedAgain(t *testing.T, repo *panelStub, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
	if len(repo.reopened) != 1 || repo.reopened[0] != 3 {
		t.Errorf("panels asked again: %v", repo.reopened)
	}
}

func addContent(svc *Service, actor domain.Actor) error {
	panel, text := int64(3), "More"
	_, err := svc.addBlockInTx(context.Background(), actor, 10, 5, AddBlockInput{Panel: &panel}, "text", nil, &text, nil, nil, 7, nil, time.Time{})
	return err
}

func TestAContentAddedByTheAuthorAsksItsPanelAgain(t *testing.T) {
	t.Parallel()
	repo := &panelStub{}
	askedAgain(t, repo, addContent(panelService(repo), theAuthor))
}

func TestAFileAddedByTheAuthorAsksItsPanelAgain(t *testing.T) {
	t.Parallel()
	repo := &panelStub{}
	files := &deckInsertStubRepo{
		lock:      contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true},
		deckState: string(domain.DeckStateReady), deckRound: 1, insertedFileID: 9,
	}
	svc := panelService(repo)
	svc.stores.DeckSectionInserts, svc.stores.DeckFileInserts = files, files
	svc.stores.DeckFileMessages, svc.stores.ThreadMessages = files, files
	panel := int64(3)
	_, err := svc.DepositDeckFile(context.Background(), DepositDeckFileInput{
		Actor: theAuthor, Thread: domain.ThreadSummary{ID: 10}, ThreadID: 10,
		Deck: domain.Deck{ID: 5, ThreadID: 10, Title: "Spec"}, AgentID: 7, WhoName: "Dev", AttachmentID: 300, PanelID: &panel,
	})
	askedAgain(t, repo, err)
}

func TestAContentArchivedByTheAuthorAsksItsPanelAgain(t *testing.T) {
	t.Parallel()
	repo := &panelStub{}
	svc := panelService(repo)
	svc.stores.BlockArchives = liveBlock{repo}
	askedAgain(t, repo, svc.ToggleBlockArchive(context.Background(), theAuthor, 10, 9, true, 0, 7, nil))
}

type liveBlock struct{ *panelStub }

func (liveBlock) LoadBlockArchiveState(context.Context, int64) (contentports.BlockArchiveState, error) {
	return contentports.BlockArchiveState{Version: 1, DeckRound: 1}, nil
}

func TestAContentRestoredByTheAuthorAsksItsPanelAgain(t *testing.T) {
	t.Parallel()
	repo := &panelStub{}
	askedAgain(t, repo, panelService(repo).ToggleBlockArchive(context.Background(), theAuthor, 10, 9, false, 0, 7, nil))
}

func TestTheReadersOwnGestureKeepsTheirChoice(t *testing.T) {
	t.Parallel()
	repo := &panelStub{}
	svc := panelService(repo)
	reader := domain.Actor{Kind: domain.ActorOperator, UserID: 1}
	if err := addContent(svc, reader); err != nil {
		t.Fatal(err)
	}
	if err := svc.ToggleBlockArchive(context.Background(), reader, 10, 9, false, 0, 7, nil); err != nil {
		t.Fatal(err)
	}
	if len(repo.reopened) != 0 {
		t.Errorf("panels asked again: %v", repo.reopened)
	}
}
