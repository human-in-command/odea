package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type contentRemarksStubRepo struct {
	ports.ContentRepository
	deck             domain.Deck
	threadIDs        []int64
	total            int
	rows             []ports.DeckRemarkRow
	insertedBody     string
	insertedID       int64
	insertedRound    int
	agentIdentity    domain.ActorIdentity
	parentAnchor     []byte
	parentAnchorVer  *int
	parentFound      bool
	openHumanRemarks []domain.BlockRemark
	activeGateways   []domain.GatewayRecord
	countGotThreads  []int64
	listGotThreads   []int64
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
	return domain.ThreadDeckPolicy{ThreadID: threadID}, nil
}

func (r *contentRemarksStubRepo) ListDeckRemarkThreadIDs(_ context.Context, _ int64) ([]int64, error) {
	return r.threadIDs, nil
}

func (r *contentRemarksStubRepo) CountDeckRemarksByThreads(_ context.Context, _ int64, threadIDs []int64) (int, error) {
	r.countGotThreads = append([]int64(nil), threadIDs...)
	return r.total, nil
}

func (r *contentRemarksStubRepo) ListDeckRemarkItems(_ context.Context, _ int64, threadIDs []int64, _ int64, _ int) ([]ports.DeckRemarkRow, error) {
	r.listGotThreads = append([]int64(nil), threadIDs...)
	return r.rows, nil
}

func (r *contentRemarksStubRepo) InsertDeckGlobalRemark(_ context.Context, _, _ int64, body string, _ int64, _ *int64, _ time.Time) (int64, int, error) {
	r.insertedBody = body
	return r.insertedID, r.insertedRound, nil
}

func (r *contentRemarksStubRepo) GetAgentIdentity(_ context.Context, _ int64) (domain.ActorIdentity, error) {
	return r.agentIdentity, nil
}

func (r *contentRemarksStubRepo) GetParentBlockRemarkAnchor(_ context.Context, _, _ int64) ([]byte, *int, bool, error) {
	return r.parentAnchor, r.parentAnchorVer, r.parentFound, nil
}

func (r *contentRemarksStubRepo) ListOpenHumanDeckRemarks(_ context.Context, _, _ int64, _ []int64) ([]domain.BlockRemark, error) {
	return r.openHumanRemarks, nil
}

func (r *contentRemarksStubRepo) ListGateways(_ context.Context, _ int64) ([]domain.GatewayRecord, error) {
	return r.activeGateways, nil
}

func TestLoadDeckRemarkPageFiltersReadableThreads(t *testing.T) {
	t.Parallel()
	repo := &contentRemarksStubRepo{
		threadIDs: []int64{10, 20},
		total:     1,
		rows:      []ports.DeckRemarkRow{{Remark: domain.BlockRemark{ID: 5, ThreadID: 10, Body: "ok"}}},
	}
	svc := NewContentService(nil, repo, nil, nil, domain.SecretKeyRing{})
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
		parentAnchor:    []byte(`{"quote":"hello"}`),
		parentAnchorVer: &parentVer,
		parentFound:     true,
	}
	svc := NewContentService(nil, repo, nil, clk, domain.SecretKeyRing{})

	res, err := svc.AddDeckGlobalRemark(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "louis"}, 10, 9, "  looks good  ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.RemarkID != 42 || res.Round != 2 || repo.insertedBody != "looks good" || res.Author.Name != "louis" {
		t.Fatalf("unexpected result: %+v", res)
	}

	_, err = svc.AddDeckGlobalRemark(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, 9, "   ")
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 422 {
		t.Fatalf("expected 422 refusal on empty remark, got %v", err)
	}

	anchor, ver, resumed := svc.ResolveParentRemarkAnchor(context.Background(), 5, 11, nil)
	if !resumed || string(anchor) != `{"quote":"hello"}` || ver == nil || *ver != 3 {
		t.Fatalf("unexpected parent anchor resolution: resumed=%v anchor=%s ver=%v", resumed, string(anchor), ver)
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
	svc := NewContentService(nil, repo, nil, clk, domain.SecretKeyRing{})
	since := int64(12)
	got, err := svc.LoadOpenHumanDeckRemarks(context.Background(), 9, 10, []int64{77}, &since)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].ID != 15 {
		t.Fatalf("expected only remark 15 after cursor 12, got %+v", got)
	}
}
