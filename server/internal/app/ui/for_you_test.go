package ui

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubUIForYouSectionsRepo struct {
	simple       uiports.UIForYouSimpleSections
	handoffMeta  map[int64]uiports.UIForYouHandoffMetaRow
	joinRequests []uiports.UIForYouJoinRequestRow
	permissions  []uiports.UIForYouPermissionRow
	compactions  []uiports.UIForYouCompactionRow
	contextSess  []uiports.UIForYouContextSessionRow
	nextWakeups  map[int64]uiports.UIForYouNextWakeupRow
	lastVisible  []uiports.UIForYouLastVisibleRow
	excerpts     []uiports.UIForYouExcerptRow
	openThreads  []uiports.UIForYouOpenThreadRow
}

func (s *stubUIForYouSectionsRepo) ListForYouSimpleSections(context.Context, int64) (uiports.UIForYouSimpleSections, error) {
	return s.simple, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouHandoffMeta(context.Context, []int64) (map[int64]uiports.UIForYouHandoffMetaRow, error) {
	return s.handoffMeta, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouJoinRequests(context.Context, int64, time.Time) ([]uiports.UIForYouJoinRequestRow, error) {
	return s.joinRequests, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouOpenPermissions(context.Context, int64, time.Time) ([]uiports.UIForYouPermissionRow, error) {
	return s.permissions, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouCompactions(context.Context, int64) ([]uiports.UIForYouCompactionRow, error) {
	return s.compactions, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouContextSessions(context.Context, int64) ([]uiports.UIForYouContextSessionRow, error) {
	return s.contextSess, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouNextWakeups(context.Context, []int64) (map[int64]uiports.UIForYouNextWakeupRow, error) {
	return s.nextWakeups, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouLastVisibleMessages(context.Context, []int64) ([]uiports.UIForYouLastVisibleRow, error) {
	return s.lastVisible, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouThreadExcerpts(context.Context, []int64) ([]uiports.UIForYouExcerptRow, error) {
	return s.excerpts, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouOpenThreads(context.Context, int64) ([]uiports.UIForYouOpenThreadRow, error) {
	return s.openThreads, nil
}

func TestUIForYouService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIForYouSectionsRepo{
		simple: uiports.UIForYouSimpleSections{
			Disconnections:  []uiports.UIForYouDisconnectionRow{{MachineID: 1, Tool: "claude"}},
			PendingInvites:  []uiports.UIForYouAgentInviteRow{{ID: 2}},
			GatewayProposal: []uiports.UIForYouGatewayProposalRow{{ID: 3}},
			NewLogins:       []uiports.UIForYouLoginRow{{ID: 6}},
			FactorChanges:   []uiports.UIForYouFactorChangeRow{{ID: 7, Kind: domain.AuthFactorKindPasskey}},
		},
		handoffMeta:  map[int64]uiports.UIForYouHandoffMetaRow{4: {Requester: "op"}},
		joinRequests: []uiports.UIForYouJoinRequestRow{{ID: 5}},
		permissions:  []uiports.UIForYouPermissionRow{{ID: 8}},
		compactions:  []uiports.UIForYouCompactionRow{{ActionID: 9, ActionState: domain.ActionStateRequested}},
		contextSess:  []uiports.UIForYouContextSessionRow{{SessionID: 10}},
		nextWakeups:  map[int64]uiports.UIForYouNextWakeupRow{11: {Body: "ping"}},
		lastVisible:  []uiports.UIForYouLastVisibleRow{{ThreadID: 11, MessageID: 12, Kind: domain.MessageKindMessage}},
		excerpts:     []uiports.UIForYouExcerptRow{{ThreadID: 11, Excerpt: "hi"}},
		openThreads:  []uiports.UIForYouOpenThreadRow{{ID: 11, State: domain.ThreadStateOpen}},
	}
	svc := NewService(Stores{ForYouSections: repo, ForYouThreads: repo}, ports.NewFakeClock(now), "test")

	simple, err := svc.ListForYouSimpleSections(context.Background(), 1)
	if err != nil || len(simple.Disconnections) != 1 || len(simple.PendingInvites) != 1 ||
		len(simple.GatewayProposal) != 1 || len(simple.NewLogins) != 1 || len(simple.FactorChanges) != 1 {
		t.Fatalf("simpleSections = (%+v, %v)", simple, err)
	}
	if hm, err := svc.ListForYouHandoffMeta(context.Background(), []int64{4}); err != nil || hm[4].Requester != "op" {
		t.Fatalf("handoffMeta = (%+v, %v)", hm, err)
	}
	if jr, err := svc.ListForYouJoinRequests(context.Background(), 1, now.Add(-time.Hour)); err != nil || len(jr) != 1 {
		t.Fatalf("joinRequests = (%+v, %v)", jr, err)
	}
	if op, err := svc.ListForYouOpenPermissions(context.Background(), 1, now); err != nil || len(op) != 1 {
		t.Fatalf("openPermissions = (%+v, %v)", op, err)
	}
	if c, err := svc.ListForYouCompactions(context.Background(), 1); err != nil || len(c) != 1 {
		t.Fatalf("compactions = (%+v, %v)", c, err)
	}
	if cs, err := svc.ListForYouContextSessions(context.Background(), 1); err != nil || len(cs) != 1 {
		t.Fatalf("contextSessions = (%+v, %v)", cs, err)
	}
	if nw, err := svc.ListForYouNextWakeups(context.Background(), []int64{11}); err != nil || nw[11].Body != "ping" {
		t.Fatalf("nextWakeups = (%+v, %v)", nw, err)
	}
	if lv, err := svc.ListForYouLastVisibleMessages(context.Background(), []int64{11}); err != nil || len(lv) != 1 {
		t.Fatalf("lastVisible = (%+v, %v)", lv, err)
	}
	if ex, err := svc.ListForYouThreadExcerpts(context.Background(), []int64{11}); err != nil || len(ex) != 1 {
		t.Fatalf("excerpts = (%+v, %v)", ex, err)
	}
	if ot, err := svc.ListForYouOpenThreads(context.Background(), 1); err != nil || len(ot) != 1 {
		t.Fatalf("openThreads = (%+v, %v)", ot, err)
	}
	if hm, err := svc.ListForYouHandoffMeta(context.Background(), nil); err != nil || len(hm) != 0 {
		t.Fatalf("empty handoffMeta = (%+v, %v)", hm, err)
	}
}
