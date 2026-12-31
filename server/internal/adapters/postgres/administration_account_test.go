package postgres_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func TestAnAdministrationAccountWorksOnlyOnceItsLinkIsUsed(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	var adminID int64
	if err := pool.QueryRow(ctx, `
		INSERT INTO users (login, display_name, email, platform_admin)
		VALUES ('maker', 'Maker', 'maker@example.test', TRUE) RETURNING id
	`).Scan(&adminID); err != nil {
		t.Fatalf("seed: %v", err)
	}
	repo := postgres.NewAuthRepo(pool)
	service := authapp.NewService(postgres.NewTxManager(pool), authapp.Stores{
		Provisioning: repo, Sessions: repo, PasskeySecurity: repo, AccountStates: repo, AccessLinks: repo, AccessLinkAudit: repo,
	}, ports.RealClock{})
	factor, err := shared.HashPersonalCode("the maker code")
	if err != nil {
		t.Fatalf("hash code: %v", err)
	}
	if err := repo.UpsertCodeAuthFactor(ctx, adminID, factor); err != nil {
		t.Fatalf("seed code: %v", err)
	}
	request := authapp.AdministrationAccountRequest{
		ActorUserID: adminID, ActorLogin: "maker", CurrentCode: "not the maker code",
		Login: "second-desk", DisplayName: "Second desk", RemoteIP: "192.0.2.10",
	}
	accounts := func() (count int) {
		t.Helper()
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM users`).Scan(&count); err != nil {
			t.Fatalf("count accounts: %v", err)
		}
		return count
	}
	var refusal *domain.Refusal
	if _, err := service.CreateAdministrationAccount(ctx, request); !errors.As(err, &refusal) || accounts() != 1 {
		t.Fatalf("a wrong code must create nothing: %v", err)
	}
	request.CurrentCode = "the maker code"
	created, err := service.CreateAdministrationAccount(ctx, request)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := service.CreateAdministrationAccount(ctx, request); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeIdentifierTaken {
		t.Fatalf("a taken login = %v", err)
	}
	userID := created.Link.UserID
	err = service.VerifyUserCode(ctx, userID, created.Login, "a new personal code", "192.0.2.11", "")
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeCodeNotSet {
		t.Fatalf("before its link is used = %v, want code_not_set", err)
	}
	_, err = service.SetAccountState(ctx, domain.AccountStateRequest{
		ActorUserID: userID, TargetUserID: adminID, Next: domain.OrgAccountStateSuspended, Confirmed: true,
	})
	if !errors.As(err, &refusal) || refusal.Code != apiv3.CodeLastAdmin {
		t.Fatalf("an account without a code must not count as another administrator: %v", err)
	}
	if _, err := service.RedeemAccessLink(ctx, authapp.AccessLinkRedemption{Token: created.Token, NewCode: "a new personal code", RemoteIP: "192.0.2.11"}); err != nil {
		t.Fatalf("redeem: %v", err)
	}
	if err := service.VerifyUserCode(ctx, userID, created.Login, "a new personal code", "192.0.2.11", ""); err != nil {
		t.Fatalf("after its link is used: %v", err)
	}
	var audited int
	if err := pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM audit_log
		WHERE object_id = $1 AND action IN ('user.create', 'user.administrator.grant', 'access_link.create', 'access_link.use')
	`, userID).Scan(&audited); err != nil || audited != 4 {
		t.Fatalf("audit entries = %d, %v, want 4", audited, err)
	}
}
