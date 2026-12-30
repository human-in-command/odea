package content

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type contentRemarksStubRepo struct {
	contentports.ThreadScopeRepository
	contentports.ThreadAgentRepository
	contentports.DeckReadRepository
	contentports.DeckThreadPolicyRepository
	contentports.RemarkReadRepository
	contentports.RemarkWriteRepository
	contentports.BlockCoreRepository
	contentports.BlockFeedbackRepository
	contentports.GatewayRuntimeRepository
	deck              domain.Deck
	threadIDs         []int64
	total             int
	rows              []contentports.DeckRemarkRow
	insertedBody      string
	insertedID        int64
	insertedRound     int
	insertedReadRound int
	agentIdentity     domain.ActorIdentity
	parentThreadID    int64
	parentAnchor      []byte
	parentAnchorVer   *int
	parentFound       bool
	remarkScopes      map[int64][2]int64
	block             domain.Block
	createdRemark     bool
	openHumanRemarks  []domain.BlockRemark
	activeGateways    []domain.GatewayRecord
	countGotThreads   []int64
	listGotThreads    []int64
}

func (r *contentRemarksStubRepo) GetThreadSummary(_ context.Context, threadID int64) (domain.ThreadSummary, error) {
	return domain.ThreadSummary{ID: threadID, Subject: "Test"}, nil
}

func (r *contentRemarksStubRepo) IsUserThreadMember(_ context.Context, _, _ int64) (bool, error) {
	return true, nil
}

func (r *contentRemarksStubRepo) IsThreadParticipant(_ context.Context, _, _ int64) (bool, error) {
	return true, nil
}

func (r *contentRemarksStubRepo) EnsureHumanAgent(_ context.Context, _ int64, _ string, _ time.Time) (int64, error) {
	return 77, nil
}

func (r *contentRemarksStubRepo) GetDeck(_ context.Context, _, _ int64, _ bool) (domain.Deck, error) {
	return r.deck, nil
}

func (r *contentRemarksStubRepo) GetThreadDeckPolicy(_ context.Context, threadID int64, _ time.Time) (domain.ThreadDeckPolicy, error) {
	return domain.ThreadDeckPolicy{ID: threadID}, nil
}

func (r *contentRemarksStubRepo) ListDeckRemarkThreadIDs(_ context.Context, _ int64) ([]int64, error) {
	return r.threadIDs, nil
}

func (r *contentRemarksStubRepo) CountDeckRemarksByThreads(_ context.Context, _ int64, threadIDs []int64) (int, error) {
	r.countGotThreads = append([]int64(nil), threadIDs...)
	return r.total, nil
}

func (r *contentRemarksStubRepo) ListDeckRemarkItems(_ context.Context, _ int64, threadIDs []int64, _ int64, _ int) ([]contentports.DeckRemarkRow, error) {
	r.listGotThreads = append([]int64(nil), threadIDs...)
	return r.rows, nil
}

func (r *contentRemarksStubRepo) InsertDeckGlobalRemark(_ context.Context, _, _ int64, round int, body string, _ int64, _ *int64, _ time.Time) (int64, int, error) {
	r.insertedBody = body
	r.insertedReadRound = round
	return r.insertedID, r.insertedRound, nil
}

func (r *contentRemarksStubRepo) GetAgentIdentity(_ context.Context, _ int64) (domain.ActorIdentity, error) {
	return r.agentIdentity, nil
}

func (r *contentRemarksStubRepo) GetParentBlockRemarkAnchor(_ context.Context, _, _ int64) (int64, []byte, *int, bool, error) {
	return r.parentThreadID, r.parentAnchor, r.parentAnchorVer, r.parentFound, nil
}

func (r *contentRemarksStubRepo) GetRemarkScope(_ context.Context, remarkID int64) (int64, int64, error) {
	if sc, ok := r.remarkScopes[remarkID]; ok {
		return sc[0], sc[1], nil
	}
	return 0, 0, domain.ErrNotFound
}

func (r *contentRemarksStubRepo) GetBlock(_ context.Context, _, _ int64) (domain.Block, error) {
	return r.block, nil
}

func (r *contentRemarksStubRepo) CreateBlockRemark(_ context.Context, rm domain.BlockRemark, _ time.Time) (domain.BlockRemark, error) {
	r.createdRemark = true
	return rm, nil
}

func (r *contentRemarksStubRepo) ListOpenHumanDeckRemarks(_ context.Context, _, _ int64, _ []int64) ([]domain.BlockRemark, error) {
	return r.openHumanRemarks, nil
}

func (r *contentRemarksStubRepo) ListGateways(_ context.Context, _ int64) ([]domain.GatewayRecord, error) {
	return r.activeGateways, nil
}

func newRemarksTestService(tx ports.TxManager, repo *contentRemarksStubRepo, clk ports.Clock) *Service {
	if tx == nil {
		tx = remarksStubTx{}
	}
	return NewService(tx, Stores{
		DeckLifecycle:      reviewVersionStub{},
		Threads:            repo,
		ThreadAgents:       repo,
		Decks:              repo,
		DeckThreadPolicies: repo,
		RemarkReads:        repo,
		RemarkWrites:       repo,
		Blocks:             repo,
		BlockFeedback:      repo,
		GatewayRuntime:     repo,
	}, nil, clk, domain.SecretKeyRing{})
}

func TestLoadDeckRemarkPageFiltersReadableThreads(t *testing.T) {
	t.Parallel()
	repo := &contentRemarksStubRepo{
		threadIDs: []int64{10, 20},
		total:     1,
		rows:      []contentports.DeckRemarkRow{{Remark: domain.BlockRemark{ID: 5, ThreadID: 10, Body: "ok"}}},
	}
	svc := newRemarksTestService(nil, repo, nil)
	svc.SetThreadReadChecker(func(_ context.Context, _ domain.Actor, tid int64) (bool, error) {
		return tid == 10, nil
	})

	rows, total, err := svc.LoadDeckRemarkPage(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 9, 0, 20)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if total != 1 || len(rows) != 1 || rows[0].Remark.ID != 5 {
		t.Fatalf("unexpected page: total=%d rows=%+v", total, rows)
	}
	if len(repo.countGotThreads) != 1 || repo.countGotThreads[0] != 10 {
		t.Fatalf("expected only readable thread 10 passed to count, got %v", repo.countGotThreads)
	}
}

func TestAddDeckGlobalRemarkAndParentAnchor(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	parentVer := 3
	repo := &contentRemarksStubRepo{
		deck:            domain.Deck{ID: 9, ThreadID: 10, OwnerAgent: 5},
		insertedID:      42,
		insertedRound:   2,
		agentIdentity:   domain.ActorIdentity{AgentID: 77, Name: "louis"},
		parentThreadID:  10,
		parentAnchor:    []byte(`{"quote":"hello"}`),
		parentAnchorVer: &parentVer,
		parentFound:     true,
	}
	svc := newRemarksTestService(nil, repo, clk)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1}

	res, err := svc.AddDeckGlobalRemark(context.Background(), op, 9, 10, "  looks good  ", nil, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.RemarkID != 42 || res.Round != 2 || repo.insertedBody != "looks good" || res.Author.Name != "louis" {
		t.Fatalf("unexpected result: %+v", res)
	}

	_, err = svc.AddDeckGlobalRemark(context.Background(), op, 9, 10, "   ", nil, nil)
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 422 {
		t.Fatalf("expected 422 refusal on empty remark, got %v", err)
	}

	anchor, ver, resumed := svc.ResolveParentRemarkAnchor(context.Background(), op, 10, 5, 11, nil)
	if !resumed || string(anchor) != `{"quote":"hello"}` || ver == nil || *ver != 3 {
		t.Fatalf("unexpected parent anchor resolution: resumed=%v anchor=%s ver=%v", resumed, string(anchor), ver)
	}
}

type remarksStubTx struct{}

func (remarksStubTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (remarksStubTx) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

func TestRemarkReplyScopeGuards(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	op := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "bob"}
	parentVer := 2

	repo := &contentRemarksStubRepo{
		deck:            domain.Deck{ID: 9, ThreadID: 10, OwnerAgent: 5},
		block:           domain.Block{ID: 11, DeckID: 9, Version: 2},
		parentThreadID:  99,
		parentAnchor:    []byte(`{"quote":"private excerpt"}`),
		parentAnchorVer: &parentVer,
		parentFound:     true,
		remarkScopes: map[int64][2]int64{
			5: {9, 99},  // same deck, unreadable thread 99
			6: {88, 10}, // another deck, readable thread 10
		},
	}
	svc := newRemarksTestService(remarksStubTx{}, repo, clk)
	svc.SetThreadReadChecker(func(_ context.Context, _ domain.Actor, tid int64) (bool, error) {
		return tid == 10, nil
	})

	// 1. ResolveParentRemarkAnchor must not copy anchor from unreadable thread 99.
	anchor, ver, resumed := svc.ResolveParentRemarkAnchor(context.Background(), op, 10, 5, 11, nil)
	if resumed || len(anchor) != 0 || ver != nil {
		t.Fatalf("expected unreadable parent anchor to be ignored, got resumed=%v anchor=%s ver=%v", resumed, string(anchor), ver)
	}

	// 2. AddBlockRemark must return uniform 404 for unreadable, cross-deck, and missing reply_to.
	for _, replyID := range []int64{5, 6, 999} {
		_, _, err := svc.AddBlockRemark(context.Background(), op, 10, 11, AddBlockRemarkInput{
			Body:    "reply",
			ReplyTo: &replyID,
		})
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != 404 || ref.Code != "unknown_reply_to" {
			t.Fatalf("reply_to=%d: expected 404 unknown_reply_to, got %v", replyID, err)
		}
		if repo.createdRemark {
			t.Fatalf("reply_to=%d: must not create remark on refused reply_to", replyID)
		}
	}
}

func TestLoadOpenHumanDeckRemarksFiltersSinceID(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	repo := &contentRemarksStubRepo{
		openHumanRemarks: []domain.BlockRemark{
			{ID: 10, Body: "old"},
			{ID: 15, Body: "new"},
		},
	}
	svc := newRemarksTestService(nil, repo, clk)
	since := int64(12)
	got, err := svc.LoadOpenHumanDeckRemarks(context.Background(), 9, 10, []int64{77}, &since)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].ID != 15 {
		t.Fatalf("expected only remark 15 after cursor 12, got %+v", got)
	}
}

func TestHumanRemarkOnFirstDraftWakesOwnerAndKeepsDraft(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "operator"}

	t.Run("global remark on first draft wakes owner and records round 1", func(t *testing.T) {
		t.Parallel()
		repo := &contentRemarksStubRepo{
			deck:          domain.Deck{ID: 9, ThreadID: 10, State: "draft", Round: 1, Audience: "human", OwnerAgent: 42},
			insertedID:    51,
			insertedRound: 1,
			agentIdentity: domain.ActorIdentity{AgentID: 77, Name: "operator"},
		}
		warn := &warningsStubRepo{audience: "human"}
		svc := NewService(remarksStubTx{}, Stores{
			DeckLifecycle:      reviewVersionStub{state: domain.DeckStateDraft, round: 1},
			Threads:            repo,
			ThreadAgents:       repo,
			Decks:              repo,
			DeckThreadPolicies: repo,
			RemarkReads:        repo,
			RemarkWrites:       repo,
			Warnings:           warn,
			Breadcrumbs:        warn,
		}, nil, clk, domain.SecretKeyRing{})

		res, err := svc.AddDeckGlobalRemark(context.Background(), operator, 9, 10, "Add a cost panel", nil, nil)
		if err != nil {
			t.Fatalf("AddDeckGlobalRemark on draft: %v", err)
		}
		if repo.insertedReadRound != 1 || res.Round != 1 {
			t.Fatalf("remark round = (%d, %d), want (1, 1) so it stays visible on delivery", repo.insertedReadRound, res.Round)
		}
		if len(res.Woken) != 1 || res.Woken[0] != "agent-one" {
			t.Fatalf("woken = %v, want [agent-one]", res.Woken)
		}
	})

	t.Run("global remark on delivered human document stays silent until send", func(t *testing.T) {
		t.Parallel()
		repo := &contentRemarksStubRepo{
			deck:          domain.Deck{ID: 9, ThreadID: 10, State: "ready", Round: 1, Audience: "human", OwnerAgent: 42},
			insertedID:    52,
			insertedRound: 1,
			agentIdentity: domain.ActorIdentity{AgentID: 77, Name: "operator"},
		}
		warn := &warningsStubRepo{audience: "human"}
		svc := NewService(remarksStubTx{}, Stores{
			DeckLifecycle:      reviewVersionStub{state: domain.DeckStateReady, round: 1},
			Threads:            repo,
			ThreadAgents:       repo,
			Decks:              repo,
			DeckThreadPolicies: repo,
			RemarkReads:        repo,
			RemarkWrites:       repo,
			Warnings:           warn,
			Breadcrumbs:        warn,
		}, nil, clk, domain.SecretKeyRing{})

		res, err := svc.AddDeckGlobalRemark(context.Background(), operator, 9, 10, "Wait for send", nil, nil)
		if err != nil {
			t.Fatalf("AddDeckGlobalRemark on ready: %v", err)
		}
		if len(res.Woken) != 0 || warn.breadcrumbLine != "" {
			t.Fatalf("ready human deck remark must stay silent: woken=%v line=%q", res.Woken, warn.breadcrumbLine)
		}
	})

	t.Run("block remark on first draft wakes owner", func(t *testing.T) {
		t.Parallel()
		repo := &blockWakeStubRepo{
			deck:  domain.Deck{ID: 5, ThreadID: 10, OriginThreadID: 10, IsOrigin: true, AccessMode: domain.DeckAccessModeEdit, State: "draft", Round: 1, Audience: "human", OwnerAgent: 42},
			block: domain.Block{ID: 3, DeckID: 5, Type: "text", Version: 1, CreatedBy: 42, OwnerAgent: 42},
		}
		warn := &warningsStubRepo{audience: "human"}
		svc := NewService(&commitTx{}, Stores{
			Threads:            repo,
			ThreadAgents:       repo,
			Blocks:             repo,
			BlockFeedback:      repo,
			Decks:              repo,
			DeckLifecycle:      reviewVersionStub{state: domain.DeckStateDraft, round: 1},
			DeckThreadPolicies: repo,
			Warnings:           warn,
			Breadcrumbs:        warn,
		}, nil, clk, domain.SecretKeyRing{})

		_, woken, err := svc.AddBlockRemark(context.Background(), operator, 10, 3, AddBlockRemarkInput{Body: "Clarify panel 3"})
		if err != nil {
			t.Fatalf("AddBlockRemark on draft: %v", err)
		}
		if len(woken) != 1 || woken[0] != "agent-one" {
			t.Fatalf("woken = %v, want [agent-one]", woken)
		}
	})
}
