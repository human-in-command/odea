package ui

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIForYouRepo struct {
	uiports.ViewsRepository
	data uiports.UIForYouData
}

func (s *stubUIForYouRepo) GetForYou(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return s.data, nil
}
func (s *stubUIForYouRepo) GetForYouWithoutAlerts(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return s.data, nil
}

type stubForYouEphemeral struct {
	ports.EphemeralStore
	presences map[int64]ports.SessionPresence
	err       error
}

func (e *stubForYouEphemeral) GetPresences(_ context.Context, _ []int64) (map[int64]ports.SessionPresence, error) {
	if e.err != nil {
		return nil, e.err
	}
	return e.presences, nil
}

func TestUIServiceGetForYou_FiltersUnseenHandoffsWithDomainAndPresence(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	abandonedAt := now.Add(-15 * time.Minute)
	donePastGrace := now.Add(-15 * time.Minute)
	busyAfterTakeover := now.Add(-10 * time.Minute)

	succSilentID := int64(201)
	succWorkingID := int64(202)
	succBusyPastID := int64(203)
	succEndedID := int64(204)
	inTurnTrue := true

	repo := &stubUIForYouRepo{
		data: uiports.UIForYouData{
			UnseenHandoffs: []uiports.UIUnseenHandoff{
				{
					ID: 1, SessionID: 101, SessionCode: "open1",
					State: domain.HandoffStateAbandoned, RequestedAt: abandonedAt.Add(-time.Minute), AbandonedAt: &abandonedAt,
				},
				{
					ID: 2, SessionID: 102, SessionCode: "end01",
					State: domain.HandoffStateAbandoned, RequestedAt: abandonedAt.Add(-time.Minute), AbandonedAt: &abandonedAt,
					SessionEnded: true,
				},
				{
					ID: 3, SessionID: 103, SessionCode: "lat01",
					State: domain.HandoffStateAbandoned, RequestedAt: abandonedAt.Add(-time.Minute), AbandonedAt: &abandonedAt,
					LaterHandoffSucceeded: true,
				},
				{
					ID: 4, SessionID: 104, SessionCode: "sil01",
					State: domain.HandoffStateDone, RequestedAt: donePastGrace.Add(-time.Minute), DoneAt: &donePastGrace,
					SuccessorSessionID: &succSilentID,
				},
				{
					ID: 5, SessionID: 105, SessionCode: "wrk01",
					State: domain.HandoffStateDone, RequestedAt: donePastGrace.Add(-time.Minute), DoneAt: &donePastGrace,
					SuccessorSessionID: &succWorkingID,
				},
				{
					ID: 6, SessionID: 106, SessionCode: "bsy01",
					State: domain.HandoffStateDone, RequestedAt: donePastGrace.Add(-time.Minute), DoneAt: &donePastGrace,
					SuccessorSessionID: &succBusyPastID,
				},
				{
					ID: 7, SessionID: 107, SessionCode: "send1",
					State: domain.HandoffStateDone, RequestedAt: donePastGrace.Add(-time.Minute), DoneAt: &donePastGrace,
					SuccessorSessionID: &succEndedID,
					SuccessorEnded:     true,
				},
			},
		},
	}

	eph := &stubForYouEphemeral{
		presences: map[int64]ports.SessionPresence{
			succWorkingID: {
				SessionID:     succWorkingID,
				InTurn:        &inTurnTrue,
				ActivityState: "working",
				ActivityAt:    &busyAfterTakeover,
				LastSeenAt:    now.Add(-15 * time.Second),
			},
			succBusyPastID: {
				SessionID:  succBusyPastID,
				LastBusyAt: &busyAfterTakeover,
				LastSeenAt: now.Add(-15 * time.Second),
			},
		},
	}

	svc := NewService(Stores{Views: repo}, ports.NewFakeClock(now), "test")
	svc.SetEphemeralStore(eph)

	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7}
	got, err := svc.GetForYou(context.Background(), actor)
	if err != nil {
		t.Fatalf("GetForYou: %v", err)
	}
	if len(got.UnseenHandoffs) != 2 {
		t.Fatalf("UnseenHandoffs len = %d, want 2 (got=%+v)", len(got.UnseenHandoffs), got.UnseenHandoffs)
	}
	if got.UnseenHandoffs[0].ID != 1 || got.UnseenHandoffs[0].Silent {
		t.Fatalf("first card = %+v, want abandoned handoff 1 (silent=false)", got.UnseenHandoffs[0])
	}
	if got.UnseenHandoffs[1].ID != 4 || !got.UnseenHandoffs[1].Silent {
		t.Fatalf("second card = %+v, want silent handoff 4 (silent=true)", got.UnseenHandoffs[1])
	}

	// Ephemeral failure degrades gracefully without failing GetForYou.
	eph.err = errors.New("ephemeral unavailable")
	gotFallback, err := svc.GetForYou(context.Background(), actor)
	if err != nil {
		t.Fatalf("GetForYou with ephemeral error: %v", err)
	}
	if len(gotFallback.UnseenHandoffs) != 4 {
		t.Fatalf("fallback UnseenHandoffs len = %d, want 4", len(gotFallback.UnseenHandoffs))
	}
}
