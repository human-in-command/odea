package auth

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	authports "odea/server/internal/ports/auth"
)

type gatewayActorStubRepo struct {
	gw domain.Gateway
}

func (r *gatewayActorStubRepo) GetGatewayByTokenHash(context.Context, string) (domain.Gateway, error) {
	return r.gw, nil
}

func TestResolveGatewayActorFollowsIssuerState(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 30, 12, 0, 0, 0, time.UTC)
	repo := &gatewayActorStubRepo{gw: domain.Gateway{ID: 1, ThreadID: 10, AgentID: 50, ExpiresAt: now.Add(time.Hour)}}
	svc := NewService(nil, Stores{Gateways: repo}, passkeyFakeClock{now: now})
	creds := authports.AuthCredentials{GatewayToken: "agi-test"}

	for _, suspended := range []bool{false, true, false} {
		repo.gw.IssuerSuspended = suspended
		actor, err := svc.ResolveActor(context.Background(), creds)
		if !suspended {
			if err != nil || actor.Kind != domain.ActorGateway || actor.GatewayID != 1 {
				t.Fatalf("active issuer: actor=%+v err=%v", actor, err)
			}
			continue
		}
		if status, env := domain.ToErrorResponse(err); status != 401 || env.Error != "gateway_closed" || actor.IsAuthenticated() {
			t.Fatalf("inactive issuer: status=%d code=%s actor=%+v", status, env.Error, actor)
		}
	}
}
