package session

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type roleHeldBindings struct {
	*actionScopeSessionRepo
}

func (roleHeldBindings) FindRoleHolder(context.Context, int64, string, int64) (*domain.SessionDetail, error) {
	return &domain.SessionDetail{Session: domain.Session{ID: 12, Code: "ab12", Role: "reviewer"}}, nil
}

func roleRuleService(repo *actionScopeSessionRepo, bindings sessionports.SessionBindings) *Service {
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	return NewService(bindStubTxManager{}, Stores{Lifecycle: repo, Bindings: bindings, Queries: repo}, nil, bindStubClock{now: now}, "test")
}

func roleRuleRepo(endedAt *time.Time) *actionScopeSessionRepo {
	return &actionScopeSessionRepo{detail: domain.SessionDetail{
		Session:     domain.Session{ID: 55, AgentID: 1, Code: "s55aa", EndedAt: endedAt},
		MachineID:   10,
		OwnerUserID: 1,
	}}
}

func roleRuleOperator() domain.Actor {
	return domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice"}
}

func refusalCodeOf(t *testing.T, err error) apiv3.RefusalCode {
	t.Helper()
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) {
		t.Fatalf("expected a refusal, got %v", err)
	}
	return refusal.Code
}

func TestChangeRoleCountsCharactersNotBytes(t *testing.T) {
	t.Parallel()
	repo := roleRuleRepo(nil)
	svc := roleRuleService(repo, repo)
	accented := strings.Repeat("é", 58)
	if utf8.RuneCountInString(accented) != 58 || len(accented) <= apiv3.RoleMaxLen {
		t.Fatalf("fixture must hold 58 characters over 60 bytes, got %d runes and %d bytes", utf8.RuneCountInString(accented), len(accented))
	}
	updated, err := svc.ChangeRole(context.Background(), roleRuleOperator(), 55, accented)
	if err != nil || updated.Role != accented {
		t.Fatalf("ChangeRole(58 accented characters) = (%q, %v), want accepted", updated.Role, err)
	}
	tooLong := strings.Repeat("é", apiv3.RoleMaxLen+1)
	if _, err := svc.ChangeRole(context.Background(), roleRuleOperator(), 55, tooLong); refusalCodeOf(t, err) != apiv3.CodeInvalidField {
		t.Fatalf("ChangeRole(61 characters) = %v, want %s", err, apiv3.CodeInvalidField)
	}
}

func TestChangeRoleRefusesRoleAlreadyHeld(t *testing.T) {
	t.Parallel()
	repo := roleRuleRepo(nil)
	svc := roleRuleService(repo, roleHeldBindings{repo})
	_, err := svc.ChangeRole(context.Background(), roleRuleOperator(), 55, "reviewer")
	if refusalCodeOf(t, err) != apiv3.CodeRoleTaken {
		t.Fatalf("ChangeRole(held role) = %v, want %s", err, apiv3.CodeRoleTaken)
	}
}

func TestChangeRoleHidesForeignOperatorSession(t *testing.T) {
	t.Parallel()
	repo := roleRuleRepo(nil)
	svc := roleRuleService(repo, repo)
	stranger := domain.Actor{Kind: domain.ActorOperator, UserID: 2, UserLogin: "bob"}
	_, err := svc.ChangeRole(context.Background(), stranger, 55, "reviewer")
	if refusalCodeOf(t, err) != apiv3.CodeUnknownSession {
		t.Fatalf("ChangeRole(foreign operator) = %v, want %s", err, apiv3.CodeUnknownSession)
	}
}

func TestChangeRoleRefusesEndedSession(t *testing.T) {
	t.Parallel()
	ended := time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)
	repo := roleRuleRepo(&ended)
	svc := roleRuleService(repo, repo)
	_, err := svc.ChangeRole(context.Background(), roleRuleOperator(), 55, "reviewer")
	if refusalCodeOf(t, err) != apiv3.CodeSessionEnded {
		t.Fatalf("ChangeRole(ended session) = %v, want %s", err, apiv3.CodeSessionEnded)
	}
}

func TestChangeRoleRefusesBlankRole(t *testing.T) {
	t.Parallel()
	repo := roleRuleRepo(nil)
	svc := roleRuleService(repo, repo)
	_, err := svc.ChangeRole(context.Background(), roleRuleOperator(), 55, "   ")
	if refusalCodeOf(t, err) != apiv3.CodeInvalidField {
		t.Fatalf("ChangeRole(blank) = %v, want %s", err, apiv3.CodeInvalidField)
	}
}
