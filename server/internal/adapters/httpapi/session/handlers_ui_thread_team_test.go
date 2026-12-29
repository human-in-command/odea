package session

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type threadTeamTestRepo struct {
	members []domain.ThreadTeamMember
	reads   int
}

func (r *threadTeamTestRepo) ListThreadTeamMembers(context.Context, int64) ([]domain.ThreadTeamMember, error) {
	r.reads++
	return r.members, nil
}

func callThreadTeam(t *testing.T, refusal error) (int, apiv3.ThreadLaunches, string, *threadTeamTestRepo) {
	t.Helper()
	return callThreadTeamAs(t, pulseThreadActor, refusal)
}

func callThreadTeamAs(t *testing.T, actor domain.Actor, refusal error) (int, apiv3.ThreadLaunches, string, *threadTeamTestRepo) {
	t.Helper()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	readableTID, secretTID := int64(10), int64(99)
	pulse := &pulseTestSessionRepo{
		agents: []sessionports.PulseAgentRow{
			{ID: 1, MachineID: 1, OwnerUserID: 1, Name: "dev", Machine: "box", AgentType: "claude-code", Handle: "dev@box", CreatedAt: now, LastSeenAt: now},
		},
		openSessions: []sessionports.PulseOpenSessionRow{
			{AgentID: 1, SessionID: 101, Code: "c0101", Role: "Builder", StartedAt: now, LastSeenAt: now, LaunchThreadID: &readableTID},
			{AgentID: 1, SessionID: 102, Code: "c0102", StartedAt: now, LastSeenAt: now, LaunchThreadID: &secretTID},
		},
		threads: map[int64]sessionports.PulseLaunchThreadRow{
			10: {ThreadID: 10, Subject: "Build"},
			99: {ThreadID: 99, Subject: "Secret Thread"},
		},
	}
	members := &threadTeamTestRepo{members: []domain.ThreadTeamMember{
		{SessionID: 101, AgentID: 1, Open: true, Launched: true, Level: domain.CognitiveLevelAdvanced},
		{SessionID: 102, AgentID: 1, Open: true, Launched: true},
		{SessionID: 103, AgentID: 7, Open: true, Launched: true},
		{SessionID: 104, AgentID: 1, Launched: true},
	}}
	clk := ports.NewFakeClock(now)
	handler := newPulseTestHandler(clk, pulse)
	handler.deps.Sessions = sessionapp.NewService(nil, sessionapp.Stores{Pulse: pulse, Support: pulse, ThreadTeam: members}, nil, clk, "test")
	handler.deps.AuthorizeThreadRead = func(context.Context, domain.Actor, int64) error { return refusal }
	handler.deps.FilterReadableThreadIDs = func(context.Context, domain.Actor, int64, []int64) (map[int64]bool, error) {
		return map[int64]bool{readableTID: true}, nil
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/threads/10/team", nil)
	req.SetPathValue("thread_id", "10")
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	rec := httptest.NewRecorder()
	handler.handleUIThreadTeam(rec, req)
	var body apiv3.ThreadLaunches
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("unmarshal: %v (raw=%s)", err, rec.Body.String())
		}
	}
	if slices.Contains(pulse.lineageSeeds, 104) {
		t.Fatalf("the lineage was read from a finished session: %v", pulse.lineageSeeds)
	}
	return rec.Code, body, rec.Body.String(), members
}

func TestHandleUIThreadTeamNamesOnlyWhatTheReaderSees(t *testing.T) {
	t.Parallel()
	code, team, raw, _ := callThreadTeam(t, nil)
	if code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", code, raw)
	}
	if strings.Contains(raw, "Secret") {
		t.Fatalf("an unreadable thread appears: %s", raw)
	}
	if len(team.Sessions) != 2 || team.Hidden != 1 || team.Ended != 1 || team.Omitted != 0 {
		t.Fatalf("team = %+v", team)
	}
	first, second := team.Sessions[0], team.Sessions[1]
	if first.SessionID != 101 || first.Code != "c0101" || first.Tool != "claude-code" || first.Level == nil ||
		*first.Level != domain.CognitiveLevelAdvanced || first.WorkThread == nil || first.WorkThread.ThreadID != 10 {
		t.Fatalf("first = %+v", first)
	}
	if second.WorkThread != nil || first.State == domain.SessionStateBusy {
		t.Fatalf("second = %+v, state = %s", second, first.State)
	}
}

func TestHandleUIThreadTeamRefusalReadsNothing(t *testing.T) {
	t.Parallel()
	refusal := domain.NotFound(apiv3.CodeNotFound, "Thread 10 was not found.", "Verify the thread ID and retry.")
	code, _, raw, members := callThreadTeam(t, refusal)
	if code != http.StatusNotFound || members.reads != 0 {
		t.Fatalf("status = %d, reads = %d, body = %s", code, members.reads, raw)
	}
}

func TestHandleUIThreadTeamRefusesNonOperatorsBeforeAnyRead(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		actor domain.Actor
		want  int
	}{
		{name: "anonymous", actor: domain.Actor{}, want: http.StatusUnauthorized},
		{name: "collector", actor: domain.Actor{Kind: domain.ActorMachine, MachineID: 1}, want: http.StatusForbidden},
		{name: "guest", actor: domain.Actor{Kind: domain.ActorGateway}, want: http.StatusForbidden},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			code, _, raw, members := callThreadTeamAs(t, tc.actor, nil)
			if code != tc.want || members.reads != 0 {
				t.Fatalf("status = %d (want %d), reads = %d, body = %s", code, tc.want, members.reads, raw)
			}
		})
	}
}
