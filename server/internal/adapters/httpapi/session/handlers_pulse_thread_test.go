package session

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

func newPulseThreadHandler(refusal error) (*Handler, *pulseTestSessionRepo) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	repo := &pulseTestSessionRepo{
		agents: []sessionports.PulseAgentRow{
			{ID: 1, MachineID: 10, OwnerUserID: 1, Name: "worker", Machine: "host-b", Handle: "worker@host-b", CreatedAt: now, LastSeenAt: now},
		},
		openSessions: []sessionports.PulseOpenSessionRow{{AgentID: 1, SessionID: 21, Code: "s21", StartedAt: now, LastSeenAt: now}},
	}
	rt := newPulseTestHandler(ports.NewFakeClock(now), repo)
	rt.deps.AuthorizeThreadRead = func(context.Context, domain.Actor, int64) error { return refusal }
	return rt, repo
}

var pulseThreadActor = domain.Actor{Kind: domain.ActorOperator, UserID: 1}

// A refused thread read (unknown or unreadable) is answered as the thread itself
// answers it, before any pulse read.
func TestHandlePulseThreadRefusalReadsNothing(t *testing.T) {
	t.Parallel()
	refusal := domain.NotFound(apiv3.CodeNotFound, "Thread 42 was not found.", "Verify the thread ID and retry.")
	rt, repo := newPulseThreadHandler(refusal)

	code, _, raw := callPulseHandler(t, rt, pulseThreadActor, "/api/v3/pulse?thread=42")

	if code != http.StatusNotFound || !strings.Contains(raw, "Thread 42 was not found.") {
		t.Fatalf("status = %d, body = %s; want the thread's own 404", code, raw)
	}
	if len(repo.threadFilters) != 0 {
		t.Fatalf("pulse was read despite the refusal: %v", repo.threadFilters)
	}
}

func TestHandlePulseThreadRejectsAnInvalidIdentifier(t *testing.T) {
	t.Parallel()
	for _, raw := range []string{"0", "-3", "abc"} {
		rt, repo := newPulseThreadHandler(nil)
		code, _, _ := callPulseHandler(t, rt, pulseThreadActor, "/api/v3/pulse?thread="+raw)
		if code != http.StatusUnprocessableEntity || len(repo.threadFilters) != 0 {
			t.Fatalf("thread=%s: status = %d, reads = %v", raw, code, repo.threadFilters)
		}
	}
}

func TestHandlePulseThreadFailsClosedWithoutAccessCheck(t *testing.T) {
	t.Parallel()
	rt, repo := newPulseThreadHandler(nil)
	rt.deps.AuthorizeThreadRead = nil

	code, _, _ := callPulseHandler(t, rt, pulseThreadActor, "/api/v3/pulse?thread=42")

	if code != http.StatusInternalServerError || len(repo.threadFilters) != 0 {
		t.Fatalf("status = %d, reads = %v", code, repo.threadFilters)
	}
}

// The filter reaches both reads, and a participant on a machine other than the
// caller's reads the same with and without it.
func TestHandlePulseThreadPassesTheFilterAndKeepsTheState(t *testing.T) {
	t.Parallel()
	rt, repo := newPulseThreadHandler(nil)

	_, all, _ := callPulseHandler(t, rt, pulseThreadActor, "/api/v3/pulse")
	if !slices.Equal(repo.threadFilters, []int64{0, 0}) {
		t.Fatalf("without the parameter, filters = %v", repo.threadFilters)
	}
	repo.threadFilters = nil
	code, one, _ := callPulseHandler(t, rt, pulseThreadActor, "/api/v3/pulse?thread=42")
	if code != http.StatusOK || !slices.Equal(repo.threadFilters, []int64{42, 42}) {
		t.Fatalf("status = %d, filters = %v", code, repo.threadFilters)
	}
	if len(one.Items) != 1 || len(all.Items) != 1 || one.Items[0].State != all.Items[0].State ||
		one.Items[0].Sessions[0].State != all.Items[0].Sessions[0].State {
		t.Fatalf("with %+v, without %+v", one.Items, all.Items)
	}
}
