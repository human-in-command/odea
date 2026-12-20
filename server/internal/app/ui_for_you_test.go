package app

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type stubUIForYouSectionsRepo struct {
	ports.UIRepository
	disconnections []ports.UIForYouDisconnectionRow
	invites        []ports.UIForYouAgentInviteRow
	proposals      []ports.UIForYouGatewayProposalRow
	handoffMeta    map[int64]ports.UIForYouHandoffMetaRow
	joinRequests   []ports.UIForYouJoinRequestRow
	logins         []ports.UIForYouLoginRow
	factorChanges  []ports.UIForYouFactorChangeRow
	permissions    []ports.UIForYouPermissionRow
	compactions    []ports.UIForYouCompactionRow
	contextSess    []ports.UIForYouContextSessionRow
	nextWakeups    map[int64]ports.UIForYouNextWakeupRow
	lastVisible    []ports.UIForYouLastVisibleRow
	excerpts       []ports.UIForYouExcerptRow
	openThreads    []ports.UIForYouOpenThreadRow
}

func (s *stubUIForYouSectionsRepo) ListForYouDisconnections(context.Context, int64) ([]ports.UIForYouDisconnectionRow, error) {
	return s.disconnections, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouPendingAgentInvites(context.Context, int64) ([]ports.UIForYouAgentInviteRow, error) {
	return s.invites, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouGatewayProposals(context.Context, int64) ([]ports.UIForYouGatewayProposalRow, error) {
	return s.proposals, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouHandoffMeta(context.Context, []int64) (map[int64]ports.UIForYouHandoffMetaRow, error) {
	return s.handoffMeta, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouJoinRequests(context.Context, int64, time.Time) ([]ports.UIForYouJoinRequestRow, error) {
	return s.joinRequests, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouNewLogins(context.Context, int64) ([]ports.UIForYouLoginRow, error) {
	return s.logins, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouFactorChanges(context.Context, int64) ([]ports.UIForYouFactorChangeRow, error) {
	return s.factorChanges, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouOpenPermissions(context.Context, int64, time.Time) ([]ports.UIForYouPermissionRow, error) {
	return s.permissions, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouCompactions(context.Context, int64) ([]ports.UIForYouCompactionRow, error) {
	return s.compactions, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouContextSessions(context.Context, int64) ([]ports.UIForYouContextSessionRow, error) {
	return s.contextSess, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouNextWakeups(context.Context, []int64) (map[int64]ports.UIForYouNextWakeupRow, error) {
	return s.nextWakeups, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouLastVisibleMessages(context.Context, []int64) ([]ports.UIForYouLastVisibleRow, error) {
	return s.lastVisible, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouThreadExcerpts(context.Context, []int64) ([]ports.UIForYouExcerptRow, error) {
	return s.excerpts, nil
}
func (s *stubUIForYouSectionsRepo) ListForYouOpenThreads(context.Context, int64) ([]ports.UIForYouOpenThreadRow, error) {
	return s.openThreads, nil
}

func TestUIForYouService(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &stubUIForYouSectionsRepo{
		disconnections: []ports.UIForYouDisconnectionRow{{MachineID: 1, Tool: "claude"}},
		invites:        []ports.UIForYouAgentInviteRow{{ID: 2}},
		proposals:      []ports.UIForYouGatewayProposalRow{{ID: 3}},
		handoffMeta:    map[int64]ports.UIForYouHandoffMetaRow{4: {Requester: "op"}},
		joinRequests:   []ports.UIForYouJoinRequestRow{{ID: 5}},
		logins:         []ports.UIForYouLoginRow{{ID: 6}},
		factorChanges:  []ports.UIForYouFactorChangeRow{{ID: 7, Kind: domain.AuthFactorKindPasskey}},
		permissions:    []ports.UIForYouPermissionRow{{ID: 8}},
		compactions:    []ports.UIForYouCompactionRow{{ActionID: 9, ActionState: domain.ActionStateRequested}},
		contextSess:    []ports.UIForYouContextSessionRow{{SessionID: 10}},
		nextWakeups:    map[int64]ports.UIForYouNextWakeupRow{11: {Body: "ping"}},
		lastVisible:    []ports.UIForYouLastVisibleRow{{ThreadID: 11, MessageID: 12, Kind: domain.MessageKindMessage}},
		excerpts:       []ports.UIForYouExcerptRow{{ThreadID: 11, Excerpt: "hi"}},
		openThreads:    []ports.UIForYouOpenThreadRow{{ID: 11, State: domain.ThreadStateOpen}},
	}
	svc := NewUIService(repo, ports.NewFakeClock(now), "test")

	if d, err := svc.ListForYouDisconnections(context.Background(), 1); err != nil || len(d) != 1 {
		t.Fatalf("disconnections = (%+v, %v)", d, err)
	}
	if inv, err := svc.ListForYouPendingAgentInvites(context.Background(), 1); err != nil || len(inv) != 1 {
		t.Fatalf("invites = (%+v, %v)", inv, err)
	}
	if p, err := svc.ListForYouGatewayProposals(context.Background(), 1); err != nil || len(p) != 1 {
		t.Fatalf("proposals = (%+v, %v)", p, err)
	}
	if hm, err := svc.ListForYouHandoffMeta(context.Background(), []int64{4}); err != nil || hm[4].Requester != "op" {
		t.Fatalf("handoffMeta = (%+v, %v)", hm, err)
	}
	if jr, err := svc.ListForYouJoinRequests(context.Background(), 1, now.Add(-time.Hour)); err != nil || len(jr) != 1 {
		t.Fatalf("joinRequests = (%+v, %v)", jr, err)
	}
	if nl, err := svc.ListForYouNewLogins(context.Background(), 1); err != nil || len(nl) != 1 {
		t.Fatalf("newLogins = (%+v, %v)", nl, err)
	}
	if fc, err := svc.ListForYouFactorChanges(context.Background(), 1); err != nil || len(fc) != 1 {
		t.Fatalf("factorChanges = (%+v, %v)", fc, err)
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
