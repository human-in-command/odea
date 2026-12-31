package postgres_test

import (
	"context"
	"errors"
	"slices"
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
		Users: repo, Provisioning: repo, Sessions: repo, PasskeySecurity: repo, AccountStates: repo, AccessLinks: repo, AccessLinkAudit: repo,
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

	first, err := service.RecoverAccessLink(ctx, "maker")
	if err != nil {
		t.Fatalf("recover: %v", err)
	}
	second, err := service.RecoverAccessLink(ctx, "maker")
	if err != nil {
		t.Fatalf("recover again: %v", err)
	}
	redemption := authapp.AccessLinkRedemption{Token: first.Token, NewCode: "a recovered code", RemoteIP: "192.0.2.12"}
	if _, err := service.RedeemAccessLink(ctx, redemption); !errors.As(err, &refusal) || refusal.Code != apiv3.CodeInvalidAccessLink {
		t.Fatalf("the replaced link = %v, want invalid_access_link", err)
	}
	redemption.Token = second.Token
	if _, err := service.RedeemAccessLink(ctx, redemption); err != nil {
		t.Fatalf("the second link: %v", err)
	}
	if err := service.VerifyUserCode(ctx, adminID, "maker", "a recovered code", "192.0.2.12", ""); err != nil {
		t.Fatalf("after recovery: %v", err)
	}
	var trail []string
	if err := pool.QueryRow(ctx, `
		SELECT array_agg(action ORDER BY id) FROM audit_log
		WHERE object_id = $1 AND actor_kind = 'system' AND actor_user_id IS NULL
	`, adminID).Scan(&trail); err != nil || !slices.Equal(trail, []string{"access_link.create", "access_link.revoke", "access_link.create"}) {
		t.Fatalf("system audit entries = %v, %v", trail, err)
	}
}

func TestAWithdrawalAndASuspensionNeverLeaveNoAdministrator(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	repo := postgres.NewAuthRepo(pool)
	service := authapp.NewService(postgres.NewTxManager(pool), authapp.Stores{
		Provisioning: repo, Sessions: repo, AccountStates: repo,
	}, ports.RealClock{})
	factor, err := shared.HashPersonalCode("the desk code")
	if err != nil {
		t.Fatalf("hash code: %v", err)
	}
	seed := func(login, kind, email string) (id int64) {
		t.Helper()
		if err := pool.QueryRow(ctx, `
			INSERT INTO users (login, display_name, email, platform_admin, kind)
			VALUES ($1, $1, NULLIF($2, ''), TRUE, $3) RETURNING id
		`, login, email, kind).Scan(&id); err != nil {
			t.Fatalf("seed %s: %v", login, err)
		}
		if err := repo.UpsertCodeAuthFactor(ctx, id, factor); err != nil {
			t.Fatalf("seed code %s: %v", login, err)
		}
		return id
	}
	owner := seed("first-owner", "person", "owner@example.test")
	desk := seed("desk", "administration", "")

	done := make(chan error, 2)
	go func() {
		_, err := service.WithdrawAdministrator(ctx, authapp.AdministratorWithdrawalRequest{
			Withdrawal: domain.AdministratorWithdrawal{ActorUserID: desk, ActorKind: domain.AccountKindAdministration, TargetUserID: owner},
			ActorLogin: "desk", CurrentCode: "the desk code", RemoteIP: "192.0.2.10",
		})
		done <- err
	}()
	go func() {
		_, err := service.SetAccountState(ctx, domain.AccountStateRequest{
			ActorUserID: owner, TargetUserID: desk, Next: domain.OrgAccountStateSuspended, Confirmed: true,
		})
		done <- err
	}()
	succeeded := 0
	for range 2 {
		if <-done == nil {
			succeeded++
		}
	}
	var usable int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM users WHERE platform_admin AND state = 'active'`).Scan(&usable); err != nil {
		t.Fatalf("count administrators: %v", err)
	}
	if succeeded != 1 || usable != 1 {
		t.Fatalf("%d gestures went through and %d administrators remain, want 1 and 1", succeeded, usable)
	}
}
