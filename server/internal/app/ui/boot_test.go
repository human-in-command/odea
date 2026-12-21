package ui

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

type stubUIBootRepo struct {
	hasPasskeys  bool
	agentDisplay *string
	agentErr     error
	userDisplay  *string
	userErr      error
	setAgentID   int64
	setAgentVal  domain.MessageDisplay
	setUserID    int64
	setUserVal   domain.MessageDisplay
}

func (s *stubUIBootRepo) HasPasskeyFactors(context.Context) (bool, error) { return s.hasPasskeys, nil }
func (s *stubUIBootRepo) GetAgentDisplay(context.Context, int64) (*string, error) {
	return s.agentDisplay, s.agentErr
}
func (s *stubUIBootRepo) GetUserDisplay(context.Context, int64) (*string, error) {
	return s.userDisplay, s.userErr
}
func (s *stubUIBootRepo) SetAgentDisplay(_ context.Context, agentID int64, display domain.MessageDisplay) error {
	s.setAgentID = agentID
	s.setAgentVal = display
	return nil
}
func (s *stubUIBootRepo) SetUserDisplay(_ context.Context, userID int64, display domain.MessageDisplay) error {
	s.setUserID = userID
	s.setUserVal = display
	return nil
}

func TestUIBootDisplayPreferences(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)

	t.Run("get display ignores not found and defaults to inline", func(t *testing.T) {
		t.Parallel()
		svc := NewService(Stores{Boot: &stubUIBootRepo{userErr: domain.ErrNotFound}}, ports.NewFakeClock(now), "test")
		got, err := svc.GetDisplayPreference(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 5}, true)
		if err != nil || got != domain.MessageDisplayInline {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, domain.MessageDisplayInline)
		}
	})

	t.Run("get display reads agent when non-ui scoped", func(t *testing.T) {
		t.Parallel()
		large := string(domain.MessageDisplayLarge)
		svc := NewService(Stores{Boot: &stubUIBootRepo{agentDisplay: &large}}, ports.NewFakeClock(now), "test")
		got, err := svc.GetDisplayPreference(context.Background(), domain.Actor{Kind: domain.ActorSession, AgentID: 9, UserID: 5}, false)
		if err != nil || got != domain.MessageDisplayLarge {
			t.Fatalf("got (%q, %v), want (%q, nil)", got, err, domain.MessageDisplayLarge)
		}
	})

	t.Run("set display rejects invalid closed value", func(t *testing.T) {
		t.Parallel()
		svc := NewService(Stores{Boot: &stubUIBootRepo{}}, ports.NewFakeClock(now), "test")
		_, err := svc.SetDisplayPreference(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 5}, true, "compact")
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.HTTPStatus() != http.StatusUnprocessableEntity || ref.Code != apiv3.CodeInvalidField {
			t.Fatalf("got err=%v, want 422 invalid_field", err)
		}
	})

	t.Run("set display normalizes and persists", func(t *testing.T) {
		t.Parallel()
		repo := &stubUIBootRepo{}
		svc := NewService(Stores{Boot: repo}, ports.NewFakeClock(now), "test")
		got, err := svc.SetDisplayPreference(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 5}, true, " LARGE ")
		if err != nil || got != domain.MessageDisplayLarge || repo.setUserID != 5 || repo.setUserVal != domain.MessageDisplayLarge {
			t.Fatalf("got (%q, %v, user=%d, val=%q)", got, err, repo.setUserID, repo.setUserVal)
		}
	})
}
