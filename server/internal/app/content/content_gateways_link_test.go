package content

import (
	"context"
	"errors"
	"testing"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestACodeFromBeforeTheLinkOpensNothing(t *testing.T) {
	t.Parallel()
	ctx, owner := context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 8, UserLogin: "alice"}
	svc, repo := newGatewayIssuerTestService()
	linkedAt := repo.gw.ExpiresAt
	repo.thread.OutsideStoppedAt = &linkedAt

	_, err := svc.ActivateGateway(ctx, "agp-test-code")
	requireGatewayClosed(t, "activate", err)
	var refusal *domain.Refusal
	if _, err := svc.RearmGateway(ctx, owner, 10, 1, 24, nil); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeOutOfScope {
		t.Errorf("rearm: %v, want a refusal that says to invite again", err)
	}
	if repo.activated || repo.rearmedIssuer != 0 {
		t.Error("the code works again")
	}

	repo.gw.CreatedAt = linkedAt
	if _, err := svc.ActivateGateway(ctx, "agp-test-code"); err != nil || !repo.activated {
		t.Errorf("a guest invited after the link: %v", err)
	}
	if _, err := svc.RearmGateway(ctx, owner, 10, 1, 24, nil); err != nil || repo.rearmedIssuer != 8 {
		t.Errorf("rearm a guest invited after the link: %v", err)
	}
}

func TestAGuestWhoCameInBeforeTheLinkIsLetInAgain(t *testing.T) {
	t.Parallel()
	ctx, owner := context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 8, UserLogin: "alice"}
	svc, repo := newGatewayIssuerTestService()
	linkedAt := repo.gw.ExpiresAt
	repo.thread.OutsideStoppedAt, repo.gw.LastSeenAt = &linkedAt, &repo.gw.CreatedAt
	if _, err := svc.RearmGateway(ctx, owner, 10, 1, 24, nil); err != nil || repo.rearmedIssuer != 8 {
		t.Errorf("rearm: %v", err)
	}
	if _, err := svc.ActivateGateway(ctx, "agp-test-code"); err != nil || !repo.activated {
		t.Errorf("the new code: %v", err)
	}
}
