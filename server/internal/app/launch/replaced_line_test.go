package launch

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/domain"
	launchports "odea/server/internal/ports/launch"
)

type replacedSessionsStub struct {
	launchports.SessionStore
	old domain.SessionDetail
}

func (r replacedSessionsStub) GetSessionByID(context.Context, int64) (domain.SessionDetail, error) {
	return r.old, nil
}

type replacedLines struct {
	launchports.ActionRepository
	launchports.HandoffNoteCancellationRepository
	posted    []string
	cancelled []int64
}

func (r *replacedLines) PostThreadSystemMessage(_ context.Context, _ int64, content, _ string, _ []byte, _ time.Time) (int64, error) {
	r.posted = append(r.posted, content)
	return 1, nil
}

func (r *replacedLines) SilentlyCancelPendingHandoffNotes(_ context.Context, sessionID int64, _ domain.HandoffAbandonCause, _ string, _ time.Time) (int64, error) {
	r.cancelled = append(r.cancelled, sessionID)
	return 1, nil
}

func TestReplacedLineIsSaidWhenSuccessorOpens(t *testing.T) {
	replaced := int64(7)
	old := domain.SessionDetail{Session: domain.Session{ID: 7, Code: "aaaaa"}, AgentName: "dev", MachineName: "box"}
	successor := domain.SessionDetail{Session: domain.Session{ID: 8, Code: "bbbbb"}, AgentName: "dev", MachineName: "box"}
	const want = "handoff: dev@box#bbbbb took over from dev@box#aaaaa, which was paused"
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		replaces *int64
		posted   int
	}{
		"replacing launch":      {replaces: &replaced, posted: 1},
		"launch replacing none": {},
	} {
		lines := &replacedLines{}
		svc := &Service{sessions: replacedSessionsStub{old: old}, stores: Stores{Actions: lines, Handoffs: lines}}
		if _, err := svc.sayReplacedInTx(context.Background(), domain.Action{ReplacesSessionID: tc.replaces}, successor, 101, now); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(lines.posted) != tc.posted || (tc.posted > 0 && lines.posted[0] != want) {
			t.Fatalf("%s: posted=%q, want %d x %q", name, lines.posted, tc.posted, want)
		}
		if len(lines.cancelled) != tc.posted {
			t.Fatalf("%s: pending handoffs cancelled for %v", name, lines.cancelled)
		}
	}
}
