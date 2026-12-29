package content

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type audienceTestRepo struct {
	contentports.ThreadScopeRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository
	contentports.DeckThreadWriteRepository
	contentports.ThreadAgentRepository
	contentports.BreadcrumbRepository

	deck        domain.Deck
	updateErr   error
	updateCalls int
	breadcrumbs []string
}

func (r *audienceTestRepo) GetThreadSummary(_ context.Context, id int64) (domain.ThreadSummary, error) {
	owner := int64(1)
	return domain.ThreadSummary{ID: id, State: domain.ThreadStateOpen, Subject: "Review", OwnerUserID: &owner}, nil
}

func (r *audienceTestRepo) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *audienceTestRepo) EnsureHumanAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 10, nil
}

func (r *audienceTestRepo) GetDeck(context.Context, int64, int64, bool) (domain.Deck, error) {
	return r.deck, nil
}

func (r *audienceTestRepo) GetThreadDeckPolicy(context.Context, int64, time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{}, nil
}

func (r *audienceTestRepo) UpdateDeckAudience(_ context.Context, _ int64, audience string) (bool, error) {
	r.updateCalls++
	if r.updateErr != nil {
		return false, r.updateErr
	}
	r.deck.Audience = audience
	return true, nil
}

func (r *audienceTestRepo) ListAgentThreadSessions(context.Context, int64, int64) ([]*int64, error) {
	return []*int64{nil}, nil
}

func (r *audienceTestRepo) GetAgentName(context.Context, int64) (string, error) {
	return "author-agent", nil
}

func (r *audienceTestRepo) InsertDeckBreadcrumb(_ context.Context, _ int64, _ *int64, _ int64, _ int64, line string, _ time.Time) (int64, error) {
	r.breadcrumbs = append(r.breadcrumbs, line)
	return int64(len(r.breadcrumbs)), nil
}

func TestSetDeckAudienceWakesOnlyOnCommittedChange(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "operator"}
	writeErr := errors.New("update failed")

	for _, tc := range []struct {
		name      string
		deck      domain.Deck
		target    string
		updateErr error
		wantErr   bool
		wantWoken []string
	}{
		{
			name:      "changes audience and wakes owner",
			deck:      domain.Deck{ID: 5, ThreadID: 10, Title: "Spec", Nature: "read", Audience: "human", OwnerAgent: 42},
			target:    "agents",
			wantWoken: []string{"author-agent"},
		},
		{
			name:      "same audience wakes nobody",
			deck:      domain.Deck{ID: 5, ThreadID: 10, Title: "Spec", Nature: "read", Audience: "human", OwnerAgent: 42},
			target:    "human",
			wantWoken: []string{},
		},
		{
			name:    "decide deck refuses agents audience",
			deck:    domain.Deck{ID: 5, ThreadID: 10, Title: "Spec", Nature: "decide", Audience: "human", OwnerAgent: 42},
			target:  "agents",
			wantErr: true,
		},
		{
			name:      "failed write wakes nobody",
			deck:      domain.Deck{ID: 5, ThreadID: 10, Title: "Spec", Nature: "read", Audience: "human", OwnerAgent: 42},
			target:    "agents",
			updateErr: writeErr,
			wantErr:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := &audienceTestRepo{deck: tc.deck, updateErr: tc.updateErr}
			svc := NewService(&commitTx{}, Stores{
				Threads:            repo,
				ThreadAgents:       repo,
				Decks:              repo,
				DeckThreadPolicies: repo,
				DeckThreadWrites:   repo,
				Breadcrumbs:        repo,
			}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})

			updated, woken, err := svc.SetDeckAudience(context.Background(), operator, 10, 5, tc.target)
			if (err != nil) != tc.wantErr {
				t.Fatalf("SetDeckAudience error = %v, wantErr = %v", err, tc.wantErr)
			}
			if tc.wantErr {
				if len(repo.breadcrumbs) != 0 {
					t.Fatalf("breadcrumbs = %v, want none on error", repo.breadcrumbs)
				}
				return
			}
			if updated.Audience != tc.target || !slices.Equal(woken, tc.wantWoken) {
				t.Fatalf("audience=%q woken=%v, want %q %v", updated.Audience, woken, tc.target, tc.wantWoken)
			}
		})
	}
}

type archiveOrExitRepo struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository
	contentports.DeckThreadLinkRepository
	contentports.DeckMetadataRepository
	contentports.ThreadMessageRepository
	contentports.DeckReviewRepository
	contentports.RemarkReadRepository
	contentports.SupportRepository
	contentports.BreadcrumbRepository

	deck           domain.Deck
	archiveErr     error
	reviewWriteErr error
	nextMsgID      int64
	breadcrumbs    int
}

func (r *archiveOrExitRepo) GetThreadSummary(_ context.Context, id int64) (domain.ThreadSummary, error) {
	owner := int64(1)
	return domain.ThreadSummary{ID: id, State: domain.ThreadStateOpen, Subject: "Review", OwnerUserID: &owner}, nil
}

func (r *archiveOrExitRepo) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *archiveOrExitRepo) EnsureHumanAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 10, nil
}

func (r *archiveOrExitRepo) GetDeck(context.Context, int64, int64, bool) (domain.Deck, error) {
	return r.deck, nil
}

func (r *archiveOrExitRepo) AnsweredDecks(context.Context, []int64) (map[int64]bool, error) {
	return map[int64]bool{r.deck.ID: true}, nil
}

func (r *archiveOrExitRepo) GetThreadDeckPolicy(context.Context, int64, time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{}, nil
}

func (r *archiveOrExitRepo) GetDeckThreadLink(context.Context, int64, int64) (domain.DeckThreadLink, error) {
	return domain.DeckThreadLink{}, domain.ErrNotFound
}

func (r *archiveOrExitRepo) ResolveLegacyDocumentDeckID(context.Context, int64) (int64, error) {
	return 0, domain.ErrNotFound
}

func (r *archiveOrExitRepo) SetDeckArchived(context.Context, int64, *time.Time, *string) error {
	return r.archiveErr
}

func (r *archiveOrExitRepo) AppendThreadSystemMessage(context.Context, domain.ThreadSummary, *int64, *int64, string, string, json.RawMessage, time.Time) (int64, error) {
	return r.nextMsgID, nil
}

func (r *archiveOrExitRepo) ListOperatorHumanAgentIDs(context.Context, int64) ([]int64, error) {
	return []int64{10}, nil
}

func (r *archiveOrExitRepo) ListOpenHumanDeckRemarks(context.Context, int64, int64, []int64) ([]domain.BlockRemark, error) {
	return nil, nil
}

func (r *archiveOrExitRepo) ListDeckFeedbackSends(context.Context, int64, []int64) ([]domain.DeckSend, error) {
	return nil, nil
}

func (r *archiveOrExitRepo) UpsertDeckReadFiled(context.Context, int64, int64, string, bool, time.Time) error {
	return r.reviewWriteErr
}

func (r *archiveOrExitRepo) SetDeckStateOnReviewExit(context.Context, int64, int64, string, bool, time.Time) error {
	return nil
}

func (r *archiveOrExitRepo) InsertDeckSystemMessage(context.Context, domain.ThreadSummary, int64, string, string, []byte, time.Time) (int64, error) {
	return r.nextMsgID, nil
}

func (r *archiveOrExitRepo) ListAgentThreadSessions(context.Context, int64, int64) ([]*int64, error) {
	return []*int64{nil}, nil
}

func (r *archiveOrExitRepo) GetAgentName(context.Context, int64) (string, error) {
	return "deck-owner", nil
}

func (r *archiveOrExitRepo) InsertDeckBreadcrumb(context.Context, int64, *int64, int64, int64, string, time.Time) (int64, error) {
	r.breadcrumbs++
	return int64(r.breadcrumbs), nil
}

func TestArchiveOrExitDeckWakesOnlyAfterCommit(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "operator"}
	failure := errors.New("write failed")

	for _, tc := range []struct {
		name           string
		done           bool
		archiveErr     error
		reviewWriteErr error
		wantPublished  int
		wantHibernated int
		wantBread      int
	}{
		{name: "archive succeeds and publishes", done: false, wantPublished: 1},
		{name: "archive fails and publishes nothing", done: false, archiveErr: failure},
		{name: "exit succeeds and wakes", done: true, wantPublished: 1, wantHibernated: 1, wantBread: 1},
		{name: "exit fails and wakes nobody", done: true, reviewWriteErr: failure},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			repo := &archiveOrExitRepo{
				deck:           domain.Deck{ID: 5, ThreadID: 10, IsOrigin: true, Title: "Plan", Nature: "read", State: "ready", Round: 1, OwnerAgent: 42},
				archiveErr:     tc.archiveErr,
				reviewWriteErr: tc.reviewWriteErr,
				nextMsgID:      701,
			}
			svc := NewService(&commitTx{}, Stores{
				Threads:            repo,
				ThreadAgents:       repo,
				Decks:              repo,
				DeckThreadPolicies: repo,
				DeckThreadLinks:    repo,
				DeckMetadata:       repo,
				ThreadMessages:     repo,
				DeckReviews:        repo,
				DeckLifecycle:      reviewVersionStub{state: domain.DeckStateReady, round: 1},
				RemarkReads:        repo,
				Support:            repo,
				Breadcrumbs:        repo,
			}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})

			published, hibernated := 0, 0
			_, woken, err := svc.ArchiveOrExitDeck(context.Background(), DeckArchiveInput{
				Actor:        operator,
				Thread:       domain.ThreadSummary{ID: 10, State: domain.ThreadStateOpen},
				DeckID:       5,
				ActorAgentID: 10,
				WhoName:      "operator",
				Done:         tc.done,
				BuildExitMessage: func(threadID int64, deck domain.Deck, whoName string, _ []domain.BlockRemark) (string, domain.DocumentEvent, bool) {
					return "Done", domain.DocumentEvent{Actor: domain.HumanEventActor(whoName), Deck: true, DocumentID: deck.ID, ThreadID: threadID, Title: deck.Title}, true
				},
				PublishMessage: func(context.Context, int64, int64) { published++ },
				WakeHibernated: func(context.Context, int64) { hibernated++ },
			})
			wantErr := tc.archiveErr != nil || tc.reviewWriteErr != nil
			if (err != nil) != wantErr {
				t.Fatalf("ArchiveOrExitDeck error = %v, wantErr = %v", err, wantErr)
			}
			if published != tc.wantPublished || hibernated != tc.wantHibernated || repo.breadcrumbs != tc.wantBread {
				t.Fatalf("published=%d hibernated=%d breadcrumbs=%d woken=%v", published, hibernated, repo.breadcrumbs, woken)
			}
		})
	}
}

func TestAddDeckGlobalRemarkRefusesArchivedAndWakesAfterCommit(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	archived := now.Add(-time.Hour)
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "operator"}

	t.Run("archived deck is refused before write", func(t *testing.T) {
		t.Parallel()
		repo := &contentRemarksStubRepo{
			deck: domain.Deck{ID: 9, ThreadID: 10, OwnerAgent: 5, Audience: "agents", ArchivedAt: &archived},
		}
		svc := newRemarksTestService(&commitTx{}, repo, ports.NewFakeClock(now))
		_, err := svc.AddDeckGlobalRemark(context.Background(), operator, 9, 10, "hello", nil, nil)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 409 {
			t.Fatalf("expected 409 on archived deck, got %v", err)
		}
		if repo.insertedBody != "" {
			t.Fatalf("unexpected write on archived deck: %q", repo.insertedBody)
		}
	})

	t.Run("operator on human deck wakes nobody while operator on agents deck wakes owner", func(t *testing.T) {
		t.Parallel()
		for _, tc := range []struct {
			audience  string
			wantWoken int
		}{
			{audience: "human", wantWoken: 0},
			{audience: "agents", wantWoken: 1},
		} {
			repo := &contentRemarksStubRepo{
				deck:          domain.Deck{ID: 9, ThreadID: 10, OwnerAgent: 42, Audience: tc.audience},
				insertedID:    12,
				insertedRound: 1,
			}
			bread := &warningsStubRepo{}
			svc := NewService(&commitTx{}, Stores{
				DeckLifecycle:      reviewVersionStub{},
				Threads:            repo,
				ThreadAgents:       repo,
				Decks:              repo,
				DeckThreadPolicies: repo,
				RemarkWrites:       repo,
				Breadcrumbs:        bread,
			}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})

			res, err := svc.AddDeckGlobalRemark(context.Background(), operator, 9, 10, "looks good", nil, nil)
			if err != nil {
				t.Fatalf("audience=%s: unexpected error: %v", tc.audience, err)
			}
			if len(res.Woken) != tc.wantWoken {
				t.Fatalf("audience=%s: woken=%v, want len %d", tc.audience, res.Woken, tc.wantWoken)
			}
		}
	})
}

func TestSendDeckFeedbackRefusesArchivedAndWakesOnlyWhenPosted(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	archived := now.Add(-time.Hour)

	t.Run("archived deck is refused before tx", func(t *testing.T) {
		t.Parallel()
		tx := &commitTx{}
		repo := &deckReviewStubRepo{insertedMessageID: 1}
		svc, _ := newSendService(tx, repo, domain.Deck{ID: 5, IsOrigin: true, State: "ready", Round: 1, ArchivedAt: &archived}, ports.NewFakeClock(now))
		published, hibernated := 0, 0
		send := stubSend(10, domain.DocumentEvent{Actor: domain.HumanEventActor("owner"), Deck: true, DocumentID: 5, ThreadID: 10, Title: "Plan"}, nil)
		send.PublishMessage = func(context.Context, int64, int64) { published++ }
		send.WakeHibernated = func(context.Context, int64) { hibernated++ }

		_, _, _, err := svc.SendDeckFeedback(context.Background(), 2, send)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 409 {
			t.Fatalf("expected 409 on archived deck, got %v", err)
		}
		if tx.opened != 0 || published != 0 || hibernated != 0 {
			t.Fatalf("opened=%d published=%d hibernated=%d", tx.opened, published, hibernated)
		}
	})

	t.Run("posted send publishes and wakes", func(t *testing.T) {
		t.Parallel()
		tx := &commitTx{}
		repo := &deckReviewStubRepo{insertedMessageID: 88}
		svc, _ := newSendService(tx, repo, domain.Deck{ID: 5, IsOrigin: true, State: "ready", Round: 1}, ports.NewFakeClock(now))
		published, hibernated := 0, 0
		send := stubSend(10, domain.DocumentEvent{Actor: domain.HumanEventActor("owner"), Deck: true, DocumentID: 5, ThreadID: 10, Title: "Plan"}, nil)
		send.PublishMessage = func(context.Context, int64, int64) { published++ }
		send.WakeHibernated = func(context.Context, int64) { hibernated++ }

		_, msgID, _, err := svc.SendDeckFeedback(context.Background(), 2, send)
		if err != nil || msgID == nil || *msgID != 88 {
			t.Fatalf("SendDeckFeedback = %v, %v", msgID, err)
		}
		if published != 1 || hibernated != 1 {
			t.Fatalf("published=%d hibernated=%d, want 1 and 1", published, hibernated)
		}
	})
}

type proposalWarnStub struct {
	warningsStubRepo
	ownerUserID int64
}

func (r *proposalWarnStub) GetAgentOwnerUserID(_ context.Context, _ int64) (int64, error) {
	return r.ownerUserID, nil
}

func TestProposalDecisionsWakeProposerOnlyOnSuccess(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "operator"}
	otherAccount := domain.Actor{Kind: domain.ActorSession, AgentID: 7, UserID: 1}

	t.Run("reject wakes proposer on success and skips on refusal", func(t *testing.T) {
		t.Parallel()
		repo := &proposalsStubRepo{
			rejectTgt: contentports.ProposalDecisionTarget{
				State:      domain.ProposalStateOpen,
				OwnerAgent: 42,
				ThreadID:   10,
				Deck:       contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true, AccessMode: domain.DeckAccessModeEdit, OwnerAgent: 42},
			},
		}
		warn := &proposalWarnStub{
			warningsStubRepo: warningsStubRepo{proposer: contentports.ProposalProposer{ByAgent: 99, BlockID: 7}},
			ownerUserID:      2,
		}
		svc := NewService(proposalsStubTx{}, Stores{
			Threads:            warn,
			ThreadAgents:       warn,
			DeckThreadPolicies: repo,
			Proposals:          repo,
			Warnings:           warn,
			Breadcrumbs:        warn,
		}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})

		woken, err := svc.RejectBlockProposal(context.Background(), otherAccount, 10, 9, 7, nil, nil)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 403 || repo.rejected || len(woken) != 0 || warn.breadcrumbLine != "" {
			t.Fatalf("expected 403 refusal with no wakeup, got err=%v rejected=%v woken=%v line=%q", err, repo.rejected, woken, warn.breadcrumbLine)
		}
		woken, err = svc.RejectBlockProposal(context.Background(), operator, 10, 9, 1, nil, nil)
		if err != nil || !repo.rejected || !slices.Equal(woken, []string{"agent-one"}) || warn.breadcrumbLine == "" {
			t.Fatalf("expected wakeup after reject, got err=%v rejected=%v woken=%v line=%q", err, repo.rejected, woken, warn.breadcrumbLine)
		}
	})

	t.Run("accept wakes proposer on success and skips on refusal", func(t *testing.T) {
		t.Parallel()
		txt := "updated"
		repo := &proposalsStubRepo{
			acceptLock: contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true, AccessMode: domain.DeckAccessModeEdit, OwnerAgent: 42},
			acceptTgt: contentports.ProposalAcceptTarget{
				BlockID:      7,
				ThreadID:     10,
				Operation:    "edit",
				Content:      &txt,
				VersionBase:  1,
				State:        "open",
				BlockOwner:   42,
				BlockType:    "text",
				BlockVersion: 1,
			},
		}
		warn := &proposalWarnStub{
			warningsStubRepo: warningsStubRepo{proposer: contentports.ProposalProposer{ByAgent: 99, BlockID: 7}},
			ownerUserID:      2,
		}
		svc := NewService(proposalsStubTx{}, Stores{
			Threads:            warn,
			ThreadAgents:       warn,
			DeckLifecycle:      reviewVersionStub{state: domain.DeckStateReady, round: 1},
			DeckThreadPolicies: repo,
			ProposalAccepts:    repo,
			BlockPanels:        repo, PanelClaims: unclaimedPanels{},
			Warnings:    warn,
			Breadcrumbs: warn,
		}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})

		_, woken, err := svc.AcceptProposal(context.Background(), otherAccount, 10, 9, 7, nil)
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 403 || repo.accepted || len(woken) != 0 || warn.breadcrumbLine != "" {
			t.Fatalf("expected 403 refusal with no wakeup, got err=%v accepted=%v woken=%v line=%q", err, repo.accepted, woken, warn.breadcrumbLine)
		}
		blockID, woken, err := svc.AcceptProposal(context.Background(), operator, 10, 9, 1, nil)
		if err != nil || !repo.accepted || blockID != 7 || !slices.Equal(woken, []string{"agent-one"}) || warn.breadcrumbLine == "" {
			t.Fatalf("AcceptProposal = (%d, %v, %v), accepted=%v line=%q", blockID, woken, err, repo.accepted, warn.breadcrumbLine)
		}
	})
}

type blockWakeStubRepo struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.BlockCoreRepository
	contentports.BlockFeedbackRepository
	contentports.BlockCorrectionRepository
	contentports.BlockPanelRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository

	deck        domain.Deck
	block       domain.Block
	writeErr    error
	proposalOut domain.BlockProposal
}

func (r *blockWakeStubRepo) GetThreadSummary(_ context.Context, id int64) (domain.ThreadSummary, error) {
	owner := int64(1)
	return domain.ThreadSummary{ID: id, State: domain.ThreadStateOpen, Subject: "Review", OwnerUserID: &owner}, nil
}

func (r *blockWakeStubRepo) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *blockWakeStubRepo) IsThreadParticipant(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *blockWakeStubRepo) EnsureHumanAgent(context.Context, int64, string, time.Time) (int64, error) {
	return 10, nil
}

func (r *blockWakeStubRepo) GetBlock(context.Context, int64, int64) (domain.Block, error) {
	return r.block, nil
}

func (r *blockWakeStubRepo) GetBlockDetail(context.Context, int64, int64) (domain.Block, error) {
	return r.block, nil
}

func (r *blockWakeStubRepo) GetDeck(context.Context, int64, int64, bool) (domain.Deck, error) {
	return r.deck, nil
}

func (r *blockWakeStubRepo) GetThreadDeckPolicy(context.Context, int64, time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{}, nil
}

func (r *blockWakeStubRepo) UpdateBlockStatus(_ context.Context, _, _ int64, status *string, _ int, _ int64, _ *int64, _ time.Time) (domain.Block, error) {
	if r.writeErr != nil {
		return domain.Block{}, r.writeErr
	}
	updated := r.block
	updated.Status = status
	return updated, nil
}

func (r *blockWakeStubRepo) CreateBlockRemark(_ context.Context, remark domain.BlockRemark, _ time.Time) (domain.BlockRemark, error) {
	if r.writeErr != nil {
		return domain.BlockRemark{}, r.writeErr
	}
	remark.ID = 301
	return remark, nil
}

func (r *blockWakeStubRepo) CreateBlockProposal(_ context.Context, prop domain.BlockProposal, _ time.Time) (domain.BlockProposal, error) {
	if r.writeErr != nil {
		return domain.BlockProposal{}, r.writeErr
	}
	prop.ID = 401
	r.proposalOut = prop
	return prop, nil
}

func (r *blockWakeStubRepo) LockCorrectionBlockDeck(context.Context, int64, int64) (contentports.LockedBlockDeck, error) {
	return contentports.LockedBlockDeck{DeckID: r.deck.ID, OriginID: 10, IsOrigin: true, AccessMode: domain.DeckAccessModeEdit, OwnerAgent: 42}, nil
}

func (r *blockWakeStubRepo) LoadBlockCorrectionState(context.Context, int64) (contentports.BlockCorrectionState, error) {
	content := "before"
	return contentports.BlockCorrectionState{Type: "text", Content: &content, Version: 1, Position: 1}, nil
}

func (r *blockWakeStubRepo) InsertAcceptedCorrectionProposal(context.Context, contentports.BlockCorrectionProposal) (int64, error) {
	return 501, r.writeErr
}

func (r *blockWakeStubRepo) ApplyBlockCorrection(context.Context, contentports.BlockCorrectionWrite) error {
	return nil
}

func (r *blockWakeStubRepo) InsertCorrectionBlockVersion(context.Context, contentports.BlockCorrectionVersion) error {
	return nil
}

func (r *blockWakeStubRepo) LockBlockPanel(context.Context, int64) (contentports.BlockPanel, error) {
	return contentports.BlockPanel{}, domain.ErrNotFound
}

func (r *blockWakeStubRepo) ListPanelBlocksForQuestion(context.Context, int64) ([]domain.Block, error) {
	return nil, nil
}

func TestBlockMutationsWakeAuthorOnlyWhenAllowed(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 10, 0, 0, 0, time.UTC)
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "operator"}
	session := domain.Actor{Kind: domain.ActorSession, UserID: 1, AgentID: 7, SessionID: 11}
	kept := "kept"
	edited := "after"
	failure := errors.New("write failed")
	choices := []domain.DeckChoice{{Key: "kept", Label: "Kept"}}

	newSvc := func(audience string, writeErr error) (*Service, *warningsStubRepo) {
		repo := &blockWakeStubRepo{
			deck:     domain.Deck{ID: 5, ThreadID: 10, OriginThreadID: 10, IsOrigin: true, AccessMode: domain.DeckAccessModeEdit, State: "ready", Round: 1, Audience: audience},
			block:    domain.Block{ID: 3, DeckID: 5, Type: "text", Version: 1, Choices: choices, CreatedBy: 42, OwnerAgent: 42},
			writeErr: writeErr,
		}
		warn := &warningsStubRepo{audience: audience}
		svc := NewService(&commitTx{}, Stores{
			Threads:          repo,
			ThreadAgents:     repo,
			Blocks:           repo,
			BlockFeedback:    repo,
			BlockCorrections: repo,
			BlockPanels:      repo, PanelClaims: unclaimedPanels{},
			Decks:              repo,
			DeckLifecycle:      reviewVersionStub{state: domain.DeckStateReady, round: 1},
			DeckThreadPolicies: repo,
			Warnings:           warn,
			Breadcrumbs:        warn,
		}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{})
		return svc, warn
	}

	t.Run("verdict skips wakeup on human deck, wakes on agents deck, skips on error", func(t *testing.T) {
		t.Parallel()
		svcHuman, warnHuman := newSvc("human", nil)
		_, woken, err := svcHuman.SetBlockStatus(context.Background(), operator, 10, 3, SetBlockStatusInput{Status: &kept, Version: 1})
		if err != nil || len(woken) != 0 || warnHuman.breadcrumbLine != "" {
			t.Fatalf("human deck: err=%v woken=%v line=%q", err, woken, warnHuman.breadcrumbLine)
		}
		svcAgents, warnAgents := newSvc("agents", nil)
		_, woken, err = svcAgents.SetBlockStatus(context.Background(), operator, 10, 3, SetBlockStatusInput{Status: &kept, Version: 1})
		if err != nil || !slices.Equal(woken, []string{"agent-one"}) || warnAgents.breadcrumbLine == "" {
			t.Fatalf("agents deck: err=%v woken=%v line=%q", err, woken, warnAgents.breadcrumbLine)
		}
		svcFail, warnFail := newSvc("agents", failure)
		if _, woken, err := svcFail.SetBlockStatus(context.Background(), operator, 10, 3, SetBlockStatusInput{Status: &kept, Version: 1}); !errors.Is(err, failure) || len(woken) != 0 || warnFail.breadcrumbLine != "" {
			t.Fatalf("failed verdict: err=%v woken=%v line=%q", err, woken, warnFail.breadcrumbLine)
		}
	})

	t.Run("block remark skips wakeup on human deck, wakes on agents deck, skips on error", func(t *testing.T) {
		t.Parallel()
		svcHuman, warnHuman := newSvc("human", nil)
		_, woken, err := svcHuman.AddBlockRemark(context.Background(), operator, 10, 3, AddBlockRemarkInput{Body: "note"})
		if err != nil || len(woken) != 0 || warnHuman.breadcrumbLine != "" {
			t.Fatalf("human deck: err=%v woken=%v line=%q", err, woken, warnHuman.breadcrumbLine)
		}
		svcAgents, warnAgents := newSvc("agents", nil)
		_, woken, err = svcAgents.AddBlockRemark(context.Background(), operator, 10, 3, AddBlockRemarkInput{Body: "note"})
		if err != nil || !slices.Equal(woken, []string{"agent-one"}) || warnAgents.breadcrumbLine == "" {
			t.Fatalf("agents deck: err=%v woken=%v line=%q", err, woken, warnAgents.breadcrumbLine)
		}
		svcFail, warnFail := newSvc("agents", failure)
		if _, woken, err := svcFail.AddBlockRemark(context.Background(), operator, 10, 3, AddBlockRemarkInput{Body: "note"}); !errors.Is(err, failure) || len(woken) != 0 || warnFail.breadcrumbLine != "" {
			t.Fatalf("failed remark: err=%v woken=%v line=%q", err, woken, warnFail.breadcrumbLine)
		}
	})

	t.Run("proposal and correction wake author on success and skip on failure", func(t *testing.T) {
		t.Parallel()
		svcProp, warnProp := newSvc("agents", nil)
		_, woken, err := svcProp.CreateBlockProposal(context.Background(), session, 10, 3, CreateBlockProposalInput{Operation: "edit", Content: &edited})
		if err != nil || !slices.Equal(woken, []string{"agent-one"}) || warnProp.breadcrumbLine == "" {
			t.Fatalf("proposal: err=%v woken=%v line=%q", err, woken, warnProp.breadcrumbLine)
		}
		svcPropFail, warnPropFail := newSvc("agents", failure)
		if _, woken, err := svcPropFail.CreateBlockProposal(context.Background(), session, 10, 3, CreateBlockProposalInput{Operation: "edit", Content: &edited}); !errors.Is(err, failure) || len(woken) != 0 || warnPropFail.breadcrumbLine != "" {
			t.Fatalf("failed proposal: err=%v woken=%v line=%q", err, woken, warnPropFail.breadcrumbLine)
		}
		svcCorr, warnCorr := newSvc("agents", nil)
		propID, woken, err := svcCorr.CorrectBlock(context.Background(), operator, CorrectBlockInput{ThreadID: 10, BlockID: 3, HumanAgentID: 10, Operation: "edit", Version: 1, Content: &edited})
		if err != nil || propID != 501 || !slices.Equal(woken, []string{"agent-one"}) || warnCorr.breadcrumbLine == "" {
			t.Fatalf("correction: propID=%d err=%v woken=%v line=%q", propID, err, woken, warnCorr.breadcrumbLine)
		}
		svcCorrFail, warnCorrFail := newSvc("agents", failure)
		if _, woken, err := svcCorrFail.CorrectBlock(context.Background(), operator, CorrectBlockInput{ThreadID: 10, BlockID: 3, HumanAgentID: 10, Operation: "edit", Version: 1, Content: &edited}); !errors.Is(err, failure) || len(woken) != 0 || warnCorrFail.breadcrumbLine != "" {
			t.Fatalf("failed correction: err=%v woken=%v line=%q", err, woken, warnCorrFail.breadcrumbLine)
		}
		svcSubmit, warnSubmit := newSvc("agents", nil)
		_, submitID, woken, err := svcSubmit.SubmitBlockProposal(context.Background(), operator, SubmitBlockProposalInput{
			ThreadID: 10, BlockID: 3, Operation: "edit", VersionBase: 1, Content: &edited, ApplyImmediately: true,
			LoadThread: func(context.Context, domain.Actor, int64, bool) (domain.ThreadSummary, error) {
				return domain.ThreadSummary{ID: 10}, nil
			},
			LookupActor: func(context.Context, domain.Actor) (int64, *int64, string, error) { return 10, nil, "operator", nil },
		})
		if err != nil || submitID != 501 || !slices.Equal(woken, []string{"agent-one"}) || warnSubmit.breadcrumbLine == "" {
			t.Fatalf("submit immediate: id=%d err=%v woken=%v line=%q", submitID, err, woken, warnSubmit.breadcrumbLine)
		}
	})
}
