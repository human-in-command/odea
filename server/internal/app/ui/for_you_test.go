package ui

import (
	"context"
	"slices"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIForYouSectionsRepo struct {
	sections     uiports.UIForYouSectionsData
	handoffMeta  map[int64]uiports.UIForYouHandoffMetaRow
	sessionCards uiports.UIForYouSessionCardsData
	threadCards  uiports.UIForYouOpenThreadCardsData
}

func (s *stubUIForYouSectionsRepo) ListForYouSections(context.Context, int64, time.Time, time.Time) (uiports.UIForYouSectionsData, error) {
	return s.sections, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouItemThreads(context.Context, int64, []int64, []int64) (map[int64]int64, map[int64]int64, map[int64]string, error) {
	return nil, nil, nil, nil
}

func (s *stubUIForYouSectionsRepo) ListForYouHandoffMeta(context.Context, []int64) (map[int64]uiports.UIForYouHandoffMetaRow, error) {
	return s.handoffMeta, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouSessionCards(context.Context, int64) (uiports.UIForYouSessionCardsData, error) {
	return s.sessionCards, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouOpenThreadCards(context.Context, int64) (uiports.UIForYouOpenThreadCardsData, error) {
	return s.threadCards, nil
}

func TestUIForYouService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIForYouSectionsRepo{
		sections: uiports.UIForYouSectionsData{
			UIForYouSimpleSections: uiports.UIForYouSimpleSections{
				Disconnections:  []uiports.UIForYouDisconnectionRow{{MachineID: 1, Tool: "claude"}},
				PendingInvites:  []uiports.UIForYouAgentInviteRow{{ID: 2}},
				GatewayProposal: []uiports.UIForYouGatewayProposalRow{{ID: 3}},
				NewLogins:       []uiports.UIForYouLoginRow{{ID: 6}},
				FactorChanges:   []uiports.UIForYouFactorChangeRow{{ID: 7, Kind: domain.AuthFactorKindPasskey}},
			},
			JoinRequests:    []uiports.UIForYouJoinRequestRow{{ID: 5, ThreadOwnerUserID: 1}},
			OpenPermissions: []uiports.UIForYouPermissionRow{{ID: 8}},
		},
		handoffMeta: map[int64]uiports.UIForYouHandoffMetaRow{4: {Requester: "op"}},
		sessionCards: uiports.UIForYouSessionCardsData{
			Compactions:     []uiports.UIForYouCompactionRow{{ActionID: 9, ActionState: domain.ActionStateRequested}},
			ContextSessions: []uiports.UIForYouContextSessionRow{{SessionID: 10}},
		},
		threadCards: uiports.UIForYouOpenThreadCardsData{
			Threads:     []uiports.UIForYouOpenThreadRow{{ID: 11, State: domain.ThreadStateOpen}},
			NextWakeups: map[int64]uiports.UIForYouNextWakeupRow{11: {Body: "ping"}},
			LastVisible: []uiports.UIForYouLastVisibleRow{{ThreadID: 11, MessageID: 12, Kind: domain.MessageKindMessage}},
			Excerpts:    []uiports.UIForYouExcerptRow{{ThreadID: 11, Excerpt: "hi"}},
		},
	}
	svc := NewService(Stores{ForYouSections: repo, ForYouThreads: repo}, ports.NewFakeClock(now), "test")

	sections, err := svc.ListForYouSections(context.Background(), 1, now.Add(-time.Hour), now)
	if err != nil || len(sections.Disconnections) != 1 || len(sections.PendingInvites) != 1 ||
		len(sections.GatewayProposal) != 1 || len(sections.NewLogins) != 1 || len(sections.FactorChanges) != 1 ||
		len(sections.JoinRequests) != 1 || len(sections.OpenPermissions) != 1 {
		t.Fatalf("sections = (%+v, %v)", sections, err)
	}
	if hm, err := svc.ListForYouHandoffMeta(context.Background(), []int64{4}); err != nil || hm[4].Requester != "op" {
		t.Fatalf("handoffMeta = (%+v, %v)", hm, err)
	}
	sc, err := svc.ListForYouSessionCards(context.Background(), 1)
	if err != nil || len(sc.Compactions) != 1 || len(sc.ContextSessions) != 1 {
		t.Fatalf("sessionCards = (%+v, %v)", sc, err)
	}
	tc, err := svc.ListForYouOpenThreadCards(context.Background(), 1)
	if err != nil || len(tc.Threads) != 1 || tc.NextWakeups[11].Body != "ping" || len(tc.LastVisible) != 1 || len(tc.Excerpts) != 1 {
		t.Fatalf("threadCards = (%+v, %v)", tc, err)
	}
	if hm, err := svc.ListForYouHandoffMeta(context.Background(), nil); err != nil || len(hm) != 0 {
		t.Fatalf("empty handoffMeta = (%+v, %v)", hm, err)
	}
}

func TestForYouJoinRequestCardsGoToThoseWhoMayAnswer(t *testing.T) {
	t.Parallel()
	const viewer = int64(1)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIForYouSectionsRepo{sections: uiports.UIForYouSectionsData{JoinRequests: []uiports.UIForYouJoinRequestRow{
		{ID: 1, ThreadScope: domain.ThreadScopePersonal, ThreadOwnerUserID: viewer},
		{ID: 2, ThreadScope: domain.ThreadScopePersonal, ThreadOwnerUserID: viewer + 1},
		{ID: 3, ThreadScope: domain.ThreadScopeTeam, TeamVisibility: "team", ViewerIsTeamMember: true},
		{ID: 4, ThreadScope: domain.ThreadScopeTeam, TeamVisibility: "participants", ViewerIsTeamMember: true},
		{ID: 5, ThreadScope: domain.ThreadScopeTeam, TeamVisibility: "team"},
	}}}
	svc := NewService(Stores{ForYouSections: repo}, ports.NewFakeClock(now), "test")

	sections, err := svc.ListForYouSections(context.Background(), viewer, now.Add(-time.Hour), now)
	if err != nil {
		t.Fatalf("ListForYouSections: %v", err)
	}
	var got []int64
	for _, row := range sections.JoinRequests {
		got = append(got, row.ID)
	}
	if !slices.Equal(got, []int64{1, 3, 4}) {
		t.Fatalf("cards = %v, want [1 3 4]", got)
	}
}
