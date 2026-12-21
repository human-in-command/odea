package httpapi

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type candidateSessionsStub struct {
	f1StubSessionRepo
	rows []ports.CandidateOpenSessionRow
}

func (s *candidateSessionsStub) ListCandidateOpenSessions(context.Context, int64, int64) ([]ports.CandidateOpenSessionRow, error) {
	return s.rows, nil
}

func TestHibernatedSessionNoWarningOrUnreachable(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	hibSid := int64(101)
	liveSid := int64(102)
	missingHibSid := int64(103)

	t.Run("thread detail", func(t *testing.T) {
		bld := &detailParticipantsBuilder{
			now: now,
			sessMap: map[int64]httpx.SessionRuntimeRow{
				hibSid:  {Code: "hib1", AgentType: "claude", LastSeenAt: now},
				liveSid: {Code: "liv1", AgentType: "claude", LastSeenAt: now},
			},
			hibernatedBySession: map[int64]threadHandoffResponse{
				hibSid:        {State: "hibernated"},
				missingHibSid: {State: "hibernated"},
			},
		}
		ident := httpx.AgentIdentityRow{OwnerUserID: 1}

		hibFields := bld.sessionFields(domain.ThreadParticipant{SessionID: &hibSid, AgentType: "claude", OwnerUserID: 1}, ident)
		if hibFields.state == nil || *hibFields.state != domain.SessionStateHibernated {
			t.Fatalf("hibernated thread session state = %v, want %q", hibFields.state, domain.SessionStateHibernated)
		}
		if hibFields.warningCode != nil {
			t.Fatalf("hibernated thread session warningCode = %q, want nil", *hibFields.warningCode)
		}

		missingHibFields := bld.sessionFields(domain.ThreadParticipant{SessionID: &missingHibSid, AgentType: "claude", OwnerUserID: 1}, ident)
		if missingHibFields.warningCode != nil {
			t.Fatalf("hibernated missing-row thread session warningCode = %q, want nil", *missingHibFields.warningCode)
		}

		liveFields := bld.sessionFields(domain.ThreadParticipant{SessionID: &liveSid, AgentType: "claude", OwnerUserID: 1}, ident)
		if liveFields.state == nil || *liveFields.state != domain.SessionStateUnreachable {
			t.Fatalf("live without deliverer state = %v, want %q", liveFields.state, domain.SessionStateUnreachable)
		}
		if liveFields.warningCode == nil || *liveFields.warningCode != string(domain.NoticeNoPushDeliverer) {
			t.Fatalf("live without deliverer warningCode = %v, want %q", liveFields.warningCode, domain.NoticeNoPushDeliverer)
		}
	})

	t.Run("overview", func(t *testing.T) {
		var busy, listening, silent int
		b := &overviewSessionBuild{now: now, busy: &busy, listening: &listening, silent: &silent}

		hibRow := overviewSessRow{id: hibSid, lastSeenAt: now, hibernated: true}
		liveState, _ := b.sessionLiveState(hibRow, nil)
		if liveState != domain.SessionStateHibernated {
			t.Fatalf("overview hibernated state = %q, want %q", liveState, domain.SessionStateHibernated)
		}
		if got := b.sessionWarningCode(hibRow, true, false); got != nil {
			t.Fatalf("overview hibernated warningCode = %q, want nil", *got)
		}

		liveRow := overviewSessRow{id: liveSid, lastSeenAt: now}
		if got := b.sessionWarningCode(liveRow, true, false); got == nil || *got != string(domain.NoticeNoPushDeliverer) {
			t.Fatalf("overview live without deliverer warningCode = %v, want %q", got, domain.NoticeNoPushDeliverer)
		}
	})

	t.Run("candidates", func(t *testing.T) {
		svc := app.NewSessionService(nil, &candidateSessionsStub{
			rows: []ports.CandidateOpenSessionRow{
				{ID: hibSid, Code: "hib1", AgentName: "a", MachineName: "m", AgentType: "claude", Hibernated: true},
				{ID: liveSid, Code: "liv1", AgentName: "b", MachineName: "m", AgentType: "claude", Hibernated: false},
			},
		}, nil, nil, "test")
		rt := &Router{deps: Dependencies{Sessions: svc}}
		items := rt.buildCandidateSessionItems(context.Background(), 1, 0, now)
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
