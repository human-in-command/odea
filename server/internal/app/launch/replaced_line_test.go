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
	handoffSide
	launchports.ActionRepository
	posted, signalled []string
}

func (r *replacedLines) PostThreadSystemMessage(_ context.Context, _ int64, content, _ string, _ []byte, _ time.Time) (int64, error) {
	r.posted = append(r.posted, content)
	return 1, nil
}

func (r *replacedLines) SignalReplacedSessionInTx(_ context.Context, _ domain.SessionDetail, line string, _ time.Time) error {
	r.signalled = append(r.signalled, line)
	return nil
}

func TestReplacedSessionIsToldWhenSuccessorOpens(t *testing.T) {
	replaced := int64(7)
	old := domain.SessionDetail{Session: domain.Session{ID: 7, Code: "aaaaa"}, AgentName: "dev", MachineName: "box"}
	successor := domain.SessionDetail{Session: domain.Session{ID: 8, Code: "bbbbb"}, AgentName: "dev", MachineName: "box"}
	const want = "handoff: dev@box#bbbbb took over from dev@box#aaaaa, which was paused"
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	ended := now
	for name, tc := range map[string]struct {
		replaces  *int64
		ended     *time.Time
		posted    int
		signalled int
	}{
		"open replaced session": {replaces: &replaced, posted: 1, signalled: 1},
		"ended replaced one":    {replaces: &replaced, ended: &ended, posted: 1},
		"launch replacing none": {},
	} {
		old.EndedAt = tc.ended
		lines := &replacedLines{}
		svc := &Service{sessions: replacedSessionsStub{old: old}, stores: Stores{Actions: lines}, handoffs: lines}
		if _, err := svc.sayReplacedInTx(context.Background(), domain.Action{ReplacesSessionID: tc.replaces}, successor, 101, now); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(lines.posted) != tc.posted || len(lines.signalled) != tc.signalled {
			t.Fatalf("%s: posted=%q signalled=%q", name, lines.posted, lines.signalled)
		}
		if tc.posted > 0 && lines.posted[0] != want {
			t.Errorf("%s: line = %q, want %q", name, lines.posted[0], want)
		}
	}
}
