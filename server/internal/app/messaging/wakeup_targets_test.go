package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

type stubTargetedWakeupRepo struct {
	*stubLifecycleLeaveRepo
	audience      domain.CrewAudience
	activeCrew    bool
	origin        domain.CrewThreadOrigin
	plan          domain.StructurePlan
	planFound     bool
	planRemoved   bool
	planReadCount int
}

func (r *stubTargetedWakeupRepo) FindThreadCrewAudience(context.Context, int64, int64) (domain.CrewAudience, bool, error) {
	return r.audience, r.activeCrew, nil
}

func (r *stubTargetedWakeupRepo) ListActivePlanWakeups(context.Context, int64) ([]domain.ActivePlanWakeup, error) {
	return nil, nil
}

func (r *stubTargetedWakeupRepo) CreatePlanWakeups(context.Context, domain.CrewThreadOrigin, []domain.Wakeup) error {
	return nil
}

func (r *stubTargetedWakeupRepo) StopPlanWakeups(context.Context, []int64, string, time.Time) error {
	return nil
}

func (r *stubTargetedWakeupRepo) FindThreadCrewPlan(context.Context, int64) (domain.CrewThreadOrigin, domain.StructurePlan, bool, bool, error) {
	r.planReadCount++
	return r.origin, r.plan, r.planRemoved, r.planFound, nil
}

func TestCreateWakeupSeatAudienceGuardBeforePlanRead(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	otherID := int64(99)
	teamID := int64(5)
	sessID := int64(42)

	plan := domain.StructurePlan{
		Seats: []domain.Seat{{Key: "desk"}, {Key: "lead"}},
		Threads: []domain.PlanThread{{
			Key: "daily",
			Participants: []domain.PlanParticipant{
				{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
				{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent},
			},
		}},
	}
	origin := domain.CrewThreadOrigin{ThreadID: 100, CrewID: 3, Kind: domain.StructureObjectThread, Key: "daily", IsKept: true}

	newSvc := func(activeCrew, holdsSeat bool) (*Service, *stubTargetedWakeupRepo) {
		thread := domain.Thread{
			ID: 100, Subject: "Daily", State: domain.ThreadStateOpen,
			Scope: domain.ThreadScopeTeam, TeamID: &teamID, OwnerUserID: &ownerID, CreatedBy: 11,
		}
		base := &stubLifecycleLeaveRepo{
			thread:       thread,
			participants: wakeupAuthorParticipants(ownerID, sessID),
		}
		repo := &stubTargetedWakeupRepo{
			stubLifecycleLeaveRepo: base,
			audience:               domain.CrewAudience{OwnerUserID: ownerID, HoldsSeat: holdsSeat},
			activeCrew:             activeCrew,
			origin:                 origin,
			plan:                   plan,
			planFound:              true,
		}
		svc := newLifecycleLeaveTestService(base, now)
		svc.stores.Availability = readAccessAvailability{}
		svc.stores.Wakeups = repo
		svc.stores.PlanWakeups = repo
		return svc, repo
	}

	foreignActor := domain.Actor{Kind: domain.ActorOperator, UserID: otherID, UserLogin: "bob"}
	unseatedActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: sessID, AgentName: "a", MachineName: "m"}
	seatedActor := unseatedActor
	ownerActor := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "alice"}

	for _, tc := range []struct {
		name       string
		activeCrew bool
		holdsSeat  bool
		actor      domain.Actor
		wantOK     bool
		wantReads  int
	}{
		{name: "no crew", activeCrew: false, holdsSeat: false, actor: ownerActor, wantOK: false, wantReads: 0},
		{name: "foreign user in observe crew", activeCrew: true, holdsSeat: false, actor: foreignActor, wantOK: false, wantReads: 0},
		{name: "unseated agent of owner in observe crew", activeCrew: true, holdsSeat: false, actor: unseatedActor, wantOK: false, wantReads: 0},
		{name: "seated agent of owner", activeCrew: true, holdsSeat: true, actor: seatedActor, wantOK: true, wantReads: 1},
		{name: "owner", activeCrew: true, holdsSeat: false, actor: ownerActor, wantOK: true, wantReads: 1},
	} {
		svc, repo := newSvc(tc.activeCrew, tc.holdsSeat)
		_, err := svc.CreateWakeup(context.Background(), tc.actor, CreateWakeupInput{
			ThreadID: 100, Body: "ping", In: "1h", Seats: []string{"desk"},
		})
		if repo.planReadCount != tc.wantReads {
			t.Fatalf("%s: planReadCount = %d, want %d", tc.name, repo.planReadCount, tc.wantReads)
		}
		if tc.wantOK {
			if err != nil {
				t.Fatalf("%s: unexpected error: %v", tc.name, err)
			}
			continue
		}
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Code != apiv3.CodeInvalidField || ref.Why != "Seat-targeted wake-ups are only available in open crew threads." {
			t.Fatalf("%s: got err=%v, want non-crew seat refusal", tc.name, err)
		}
	}
}
