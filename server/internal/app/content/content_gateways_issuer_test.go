package content

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type gatewayIssuerStubRepo struct {
	*gatewayRuntimeStubRepo
	contentports.GatewayManageRepository
	contentports.ThreadAgentRepository
	activated     bool
	rearmedIssuer int64
	enteredThread int64
	enteredAgent  int64
}

func (r *gatewayIssuerStubRepo) AddThreadParticipant(_ context.Context, threadID, agentID int64, _ *int64, _ string, _ time.Time) error {
	r.enteredThread, r.enteredAgent = threadID, agentID
	return nil
}

func (r *gatewayIssuerStubRepo) GetGatewayByCodeHash(context.Context, string) (domain.GatewayRecord, error) {
	return r.gw, nil
}

func (r *gatewayIssuerStubRepo) ActivateGateway(context.Context, int64, string, time.Time) (domain.GatewayRecord, error) {
	r.activated = true
	return r.gw, nil
}

func (r *gatewayIssuerStubRepo) IsUserThreadMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *gatewayIssuerStubRepo) RearmGateway(_ context.Context, _, _ int64, _, _ string, _ time.Time, _ *bool, _ *int64, issuerUserID int64) (domain.GatewayRecord, error) {
	r.rearmedIssuer = issuerUserID
	return r.gw, nil
}

func newGatewayIssuerTestService() (*Service, *gatewayIssuerStubRepo) {
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	repo := &gatewayIssuerStubRepo{gatewayRuntimeStubRepo: &gatewayRuntimeStubRepo{
		gw: domain.GatewayRecord{
			ID: 1, ThreadID: 10, AgentID: 50, Name: "Visitor",
			Permissions: domain.GatewayPermissionWriteOnly, ExpiresAt: now.Add(time.Hour),
		},
		thread: domain.ThreadSummary{ID: 10, State: "open"},
	}}
	return NewService(gatewayRuntimeStubTx{}, Stores{
		GatewayRuntime:  repo,
		GatewayManage:   repo,
		ThreadAgents:    repo,
		Threads:         repo,
		ThreadMessages:  repo,
		GatewayMessages: repo,
	}, nil, ports.NewFakeClock(now), domain.SecretKeyRing{}), repo
}

func requireGatewayClosed(t *testing.T, name string, err error) {
	t.Helper()
	if status, env := domain.ToErrorResponse(err); err == nil || status != 401 || env.Error != "gateway_closed" {
		t.Fatalf("%s: status=%d code=%s err=%v, want 401 gateway_closed", name, status, env.Error, err)
	}
}

func TestGatewayUseFollowsIssuerState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	guest := domain.Actor{Kind: domain.ActorGateway, GatewayID: 1}
	svc, repo := newGatewayIssuerTestService()

	repo.gw.IssuerSuspended = true
	for name, use := range map[string]func() error{
		"me":       func() error { _, err := svc.GetGatewayMe(ctx, guest); return err },
		"thread":   func() error { _, err := svc.GetGatewayThread(ctx, guest, 0); return err },
		"document": func() error { _, _, err := svc.GetGatewayDocument(ctx, guest, 1); return err },
		"file":     func() error { _, _, err := svc.OpenGatewayAttachment(ctx, guest, 1); return err },
		"message":  func() error { _, _, err := svc.PostGatewayMessage(ctx, guest, "hello", nil); return err },
		"question": func() error {
			_, _, err := svc.AskGatewayQuestion(ctx, guest, GatewayAskInput{Content: "ready?"})
			return err
		},
		"deposit": func() error { _, err := svc.DepositGatewayDocument(ctx, guest, "Notes", "text"); return err },
	} {
		requireGatewayClosed(t, name, use())
	}
	if repo.inserted {
		t.Fatal("a message was stored for a closed access")
	}

	repo.gw.IssuerSuspended = false
	if _, _, err := svc.PostGatewayMessage(ctx, guest, "hello", nil); err != nil || !repo.inserted {
		t.Fatalf("active issuer again: inserted=%v err=%v", repo.inserted, err)
	}
}

func TestActivateGatewayFollowsIssuerState(t *testing.T) {
	t.Parallel()
	svc, repo := newGatewayIssuerTestService()

	repo.gw.IssuerSuspended = true
	_, err := svc.ActivateGateway(context.Background(), "agp-test-code")
	requireGatewayClosed(t, "activate", err)
	if repo.activated {
		t.Fatal("the code was used")
	}

	repo.gw.IssuerSuspended = false
	if res, err := svc.ActivateGateway(context.Background(), "agp-test-code"); err != nil || res.Token == "" || !repo.activated {
		t.Fatalf("active issuer again: activated=%v err=%v", repo.activated, err)
	}
}

func TestRearmGatewayRecordsItsOperator(t *testing.T) {
	t.Parallel()
	svc, repo := newGatewayIssuerTestService()
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 8, UserLogin: "second"}
	if _, err := svc.RearmGateway(context.Background(), operator, 10, 1, 24, nil); err != nil || repo.rearmedIssuer != 8 {
		t.Fatalf("rearmed issuer = %d, err = %v, want 8", repo.rearmedIssuer, err)
	}
}

func TestARearmedGuestIsAParticipantAgain(t *testing.T) {
	t.Parallel()
	svc, repo := newGatewayIssuerTestService()
	operator := domain.Actor{Kind: domain.ActorOperator, UserID: 8, UserLogin: "second"}
	if _, err := svc.RearmGateway(context.Background(), operator, 10, 1, 24, nil); err != nil {
		t.Fatalf("rearm: %v", err)
	}
	if repo.enteredThread != 10 || repo.enteredAgent != 50 {
		t.Fatalf("agent %d entered thread %d, want the guest 50 in thread 10", repo.enteredAgent, repo.enteredThread)
	}
}
