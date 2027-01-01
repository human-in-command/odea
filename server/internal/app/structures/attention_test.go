package structures

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func (store *memoryStore) ReadAttentionFacts(context.Context, int64, int64, time.Time) (domain.AttentionFacts, error) {
	return store.awaited, nil
}

func (store *memoryStore) CanReadThread(context.Context, domain.Actor, int64) (bool, error) {
	return false, nil
}

func TestWhatNeedsAttentionIsReadWithTheStructureAndItsList(t *testing.T) {
	service, store := newBench()
	ctx := context.Background()
	structure := created(t, service, alice, supportDraft())
	if _, err := service.Install(ctx, alice, CrewSetup{StructureID: structure, Version: 1, Name: "Shop", Mode: domain.CrewObserves}); err != nil {
		t.Fatalf("install: %v", err)
	}
	store.awaited.Holds = []domain.SeatHold{{Seat: "desk"}}
	store.awaited.Requests = []domain.AttentionRequest{{MessageID: 9, ThreadID: 12, Seat: "desk", At: fixedClock{}.Now().Add(-1000 * time.Hour)}}

	shown, err := service.Read(ctx, alice, structure)
	if err != nil || len(shown.Attention) != 1 || shown.Attention[0].Kind != domain.AttentionRequestLate || shown.Attention[0].CrewName != "Shop" {
		t.Fatalf("attention = %+v, %v", shown.Attention, err)
	}
	listed, err := service.ListedAttention(ctx, alice, []domain.StructureRecord{shown.Record})
	if err != nil || len(listed[structure]) != 1 {
		t.Errorf("listed = %+v, %v", listed, err)
	}
	unseated, err := service.Read(ctx, helper, structure)
	if err != nil || len(unseated.Attention) != 0 {
		t.Errorf("an agent without a seat sees %+v, %v", unseated.Attention, err)
	}
}
