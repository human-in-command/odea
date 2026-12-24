package session

import (
	"context"
	"testing"
	"time"

	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
)

type candidateSessionsStub struct {
	sessionports.SessionCandidatesRepository
	rows []sessionports.CandidateOpenSessionRow
}

func (s *candidateSessionsStub) ListCandidateOpenSessions(context.Context, int64, int64) ([]sessionports.CandidateOpenSessionRow, error) {
	return s.rows, nil
}

func TestHibernatedCandidateHasNoWarning(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	hibSid := int64(101)
	liveSid := int64(102)

	t.Run("candidates", func(t *testing.T) {
		svc := sessionapp.NewService(nil, sessionapp.Stores{Candidates: &candidateSessionsStub{
			rows: []sessionports.CandidateOpenSessionRow{
				{ID: hibSid, Code: "hib1", AgentName: "a", MachineName: "m", AgentType: "claude", Hibernated: true},
				{ID: liveSid, Code: "liv1", AgentName: "b", MachineName: "m", AgentType: "claude", Hibernated: false},
			},
		}}, nil, nil, "test")
		h := NewHandler(Deps{Sessions: svc, LoadSessionSpaces: noSessionSpaces})
		items, _ := h.buildCandidateSessionItems(context.Background(), 1, 0, now)
		if len(items) != 2 {
			t.Fatalf("got %d candidate items, want 2", len(items))
		}
		if items[0].WarningCode != nil {
			t.Fatalf("hibernated candidate warningCode = %q, want nil", *items[0].WarningCode)
		}
		if items[1].WarningCode == nil || *items[1].WarningCode != string(domain.NoticeNoPushDeliverer) {
			t.Fatalf("live candidate without deliverer warningCode = %v, want %q", items[1].WarningCode, domain.NoticeNoPushDeliverer)
		}
	})
}
