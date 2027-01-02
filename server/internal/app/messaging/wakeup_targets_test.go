package messaging

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type stubTargetedWakeupRepo struct {
	*stubLifecycleLeaveRepo
	messagingports.UserLookup
	messagingports.TeamMembershipRepository
	audience      domain.CrewAudience
	activeCrew    bool
	origin        domain.CrewThreadOrigin
	plan          domain.StructurePlan
	planFound     bool
	planRemoved   bool
	planReadCount int
	planWakeup    domain.CrewWakeupAccess
	isPlanWakeup  bool
	planRecords   []domain.PlanWakeupRecord
	createdPlan   []domain.Wakeup
	createdWakes  []domain.Wakeup
	lineageID     int64
}

func (r *stubTargetedWakeupRepo) CreateWakeup(_ context.Context, w domain.Wakeup) (domain.Wakeup, error) {
	w.ID = int64(len(r.createdWakes) + 1)
	w.Number = len(r.createdWakes) + 1
	r.createdWakes = append(r.createdWakes, w)
	return w, nil
}

func (r *stubTargetedWakeupRepo) ResolveSessionLineageID(context.Context, int64) (int64, error) {
	return r.lineageID, nil
}

func (r *stubTargetedWakeupRepo) FindThreadCrewAudience(context.Context, int64, int64) (domain.CrewAudience, bool, error) {
	return r.audience, r.activeCrew, nil
}

func (r *stubTargetedWakeupRepo) FindCrewWakeupAccess(context.Context, int64, int) (domain.CrewWakeupAccess, bool, error) {
	return r.planWakeup, r.isPlanWakeup, nil
}

func (r *stubTargetedWakeupRepo) ListPlanWakeups(context.Context, int64) ([]domain.PlanWakeupRecord, error) {
	return r.planRecords, nil
}

func (r *stubTargetedWakeupRepo) CreatePlanWakeups(_ context.Context, _ domain.CrewThreadOrigin, wakeups []domain.Wakeup) error {
	r.createdPlan = append(r.createdPlan, wakeups...)
	return nil
}

func (r *stubTargetedWakeupRepo) StopPlanWakeups(context.Context, []int64, string, time.Time) error {
	return nil
}

func (r *stubTargetedWakeupRepo) IsTeamMember(_ context.Context, teamID, _ int64) (bool, error) {
	return teamID == 5, nil
}

func (r *stubTargetedWakeupRepo) GetUserByID(_ context.Context, id int64) (domain.User, error) {
	return domain.User{ID: id, Login: "alice"}, nil
}

func (r *stubTargetedWakeupRepo) EnsureHumanAgent(_ context.Context, u domain.User, _ time.Time) (domain.Agent, error) {
	return domain.Agent{ID: u.ID + 100, Name: u.Login, AgentType: "human"}, nil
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
		svc.auth = repo
		svc.stores.AgentIdentity = repo
		svc.stores.Availability = readAccessAvailability{}
		svc.stores.TeamMembership = repo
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

func TestCreateWakeupSeatMustParticipateInThreadOrTemplate(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	sessID := int64(42)
	plan := domain.StructurePlan{
		Seats: []domain.Seat{{Key: "desk"}, {Key: "lead"}, {Key: "audit"}},
		Threads: []domain.PlanThread{{
			Key: "daily",
			Participants: []domain.PlanParticipant{
				{Party: domain.PlanPartySeat, Seat: "desk", Entry: domain.PlanParticipantPresent},
				{Party: domain.PlanPartySeat, Seat: "lead", Entry: domain.PlanParticipantMayEnter},
			},
		}},
		Templates: []domain.PlanThread{{
			Key: "review",
			Participants: []domain.PlanParticipant{
				{Party: domain.PlanPartySeat, Seat: "audit", Entry: domain.PlanParticipantPresent},
			},
		}},
	}
	ownerActor := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "alice"}
	foreignActor := domain.Actor{Kind: domain.ActorOperator, UserID: 99, UserLogin: "bob"}

	newSvc := func(origin domain.CrewThreadOrigin) *Service {
		teamID := int64(5)
		thread := domain.Thread{
			ID: 100, Subject: "Work", State: domain.ThreadStateOpen,
			Scope: domain.ThreadScopeTeam, TeamID: &teamID, OwnerUserID: &ownerID, CreatedBy: 11,
		}
		base := &stubLifecycleLeaveRepo{
			thread:       thread,
			participants: wakeupAuthorParticipants(ownerID, sessID),
		}
		repo := &stubTargetedWakeupRepo{
			stubLifecycleLeaveRepo: base,
			audience:               domain.CrewAudience{OwnerUserID: ownerID},
			activeCrew:             true,
			origin:                 origin,
			plan:                   plan,
			planFound:              true,
		}
		svc := newLifecycleLeaveTestService(base, now)
		svc.auth = repo
		svc.stores.AgentIdentity = repo
		svc.stores.Availability = readAccessAvailability{}
		svc.stores.TeamMembership = repo
		svc.stores.Wakeups = repo
		svc.stores.PlanWakeups = repo
		return svc
	}

	standingOrigin := domain.CrewThreadOrigin{ThreadID: 100, CrewID: 3, Kind: domain.StructureObjectThread, Key: "daily", IsKept: true}
	svc := newSvc(standingOrigin)
	_, err := svc.CreateWakeup(context.Background(), ownerActor, CreateWakeupInput{
		ThreadID: 100, Body: "ping", In: "1h", Seats: []string{"audit"},
	})
	var ref *domain.Refusal
	if !errors.As(err, &ref) || !strings.Contains(ref.WhatToDo, "desk, lead") {
		t.Fatalf("standing non-participant seat: err=%v, want allowed seats listed", err)
	}
	_, err = svc.CreateWakeup(context.Background(), foreignActor, CreateWakeupInput{
		ThreadID: 100, Body: "ping", In: "1h", Seats: []string{"audit"},
	})
	if !errors.As(err, &ref) || strings.Contains(ref.WhatToDo, "desk") || strings.Contains(ref.WhatToDo, "lead") {
		t.Fatalf("foreign actor saw allowed seats: err=%v", err)
	}

	tplOrigin := domain.CrewThreadOrigin{ThreadID: 100, CrewID: 3, Kind: domain.StructureObjectTemplate, Key: "review"}
	tplSvc := newSvc(tplOrigin)
	if _, err := tplSvc.CreateWakeup(context.Background(), ownerActor, CreateWakeupInput{
		ThreadID: 100, Body: "ping", In: "1h", Seats: []string{"audit"},
	}); err != nil {
		t.Fatalf("template participating seat failed: %v", err)
	}
	_, err = tplSvc.CreateWakeup(context.Background(), ownerActor, CreateWakeupInput{
		ThreadID: 100, Body: "ping", In: "1h", Seats: []string{"desk"},
	})
	if !errors.As(err, &ref) || !strings.Contains(ref.WhatToDo, "audit") {
		t.Fatalf("template non-participant seat: err=%v, want audit listed", err)
	}
}

func TestDeletePlanWakeupAccessAndModeRules(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	otherID := int64(99)
	teamID := int64(5)
	sessID := int64(42)

	ownerActor := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "alice"}
	agentActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: sessID, AgentName: "a", MachineName: "m"}
	foreignActor := domain.Actor{Kind: domain.ActorOperator, UserID: otherID, UserLogin: "bob"}
	guestSession := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 12, SessionID: 43, AgentType: "guest", GatewayID: 8}
	guestGateway := domain.Actor{Kind: domain.ActorGateway, UserID: ownerID, GatewayID: 8, GatewayThreadID: 100}

	for _, tc := range []struct {
		name       string
		mode       domain.CrewMode
		actor      domain.Actor
		wantOK     bool
		wantStatus int
		wantCode   apiv3.RefusalCode
		wantHint   string
	}{
		{name: "owner in observe", mode: domain.CrewObserves, actor: ownerActor, wantOK: true},
		{name: "owner in block", mode: domain.CrewBlocks, actor: ownerActor, wantOK: true},
		{name: "agent in observe", mode: domain.CrewObserves, actor: agentActor, wantOK: true},
		{name: "agent in block", mode: domain.CrewBlocks, actor: agentActor, wantStatus: 409, wantCode: apiv3.CodeStructureRefuses, wantHint: "Propose a change to the structure"},
		{name: "foreign in observe", mode: domain.CrewObserves, actor: foreignActor, wantStatus: 403, wantCode: apiv3.CodeAccessDenied, wantHint: "Ask the owner to withdraw it."},
		{name: "foreign in block", mode: domain.CrewBlocks, actor: foreignActor, wantStatus: 403, wantCode: apiv3.CodeAccessDenied, wantHint: "Ask the owner to withdraw it."},
		{name: "guest session in observe", mode: domain.CrewObserves, actor: guestSession, wantStatus: 403, wantCode: apiv3.CodeAccessDenied, wantHint: "Ask the owner to withdraw it."},
		{name: "guest session in block", mode: domain.CrewBlocks, actor: guestSession, wantStatus: 403, wantCode: apiv3.CodeAccessDenied, wantHint: "Ask the owner to withdraw it."},
		{name: "guest gateway in observe", mode: domain.CrewObserves, actor: guestGateway, wantStatus: 403, wantCode: apiv3.CodeAccessDenied, wantHint: "Ask the owner to withdraw it."},
		{name: "guest gateway in block", mode: domain.CrewBlocks, actor: guestGateway, wantStatus: 403, wantCode: apiv3.CodeAccessDenied, wantHint: "Ask the owner to withdraw it."},
	} {
		thread := domain.Thread{
			ID: 100, Subject: "Daily", State: domain.ThreadStateOpen,
			Scope: domain.ThreadScopeTeam, TeamID: &teamID, OwnerUserID: &ownerID, CreatedBy: 11,
		}
		guestSessID := int64(43)
		base := &stubLifecycleLeaveRepo{
			thread: thread,
			participants: append(wakeupAuthorParticipants(ownerID, sessID), domain.ThreadParticipant{
				ID: 2, ThreadID: 100, AgentID: 12, SessionID: &guestSessID, Role: string(domain.ParticipantRoleMember),
				OwnerUserID: ownerID, AgentName: "guest", AgentType: "guest",
			}),
		}
		repo := &stubTargetedWakeupRepo{
			stubLifecycleLeaveRepo: base,
			isPlanWakeup:           true,
			planWakeup:             domain.CrewWakeupAccess{OwnerUserID: ownerID, Mode: tc.mode},
		}
		svc := newLifecycleLeaveTestService(base, now)
		svc.auth = repo
		svc.stores.AgentIdentity = repo
		svc.stores.Availability = readAccessAvailability{}
		svc.stores.TeamMembership = repo
		svc.stores.Wakeups = repo
		svc.stores.PlanWakeups = repo
		_, err := svc.DeleteWakeup(context.Background(), tc.actor, 100, 1)
		if tc.wantOK {
			if err != nil {
				t.Fatalf("%s: unexpected error: %v", tc.name, err)
			}
			continue
		}
		var ref *domain.Refusal
		if !errors.As(err, &ref) || ref.Status != tc.wantStatus || ref.Code != tc.wantCode {
			t.Fatalf("%s: got err=%v, want %d %s", tc.name, err, tc.wantStatus, tc.wantCode)
		}
		if tc.wantHint != "" && !strings.Contains(ref.WhatToDo, tc.wantHint) {
			t.Fatalf("%s: whatToDo=%q, want substring %q", tc.name, ref.WhatToDo, tc.wantHint)
		}
		if tc.wantStatus == 403 {
			lower := strings.ToLower(ref.Why + " " + ref.WhatToDo)
			if strings.Contains(lower, "crew") || strings.Contains(lower, "structure") {
				t.Fatalf("%s: leaked structure terms to outsider: why=%q whatToDo=%q", tc.name, ref.Why, ref.WhatToDo)
			}
		}
	}
}

func TestRestoreStandingThreadWakeupsOnReopenKeepsWithdrawn(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	everySec := 3600
	plan := domain.StructurePlan{
		Seats: []domain.Seat{{Key: "desk"}},
		Threads: []domain.PlanThread{{
			Key: "daily",
			Wakeups: []domain.PlanWakeup{
				{Every: domain.PlanDuration(time.Hour), Seats: []domain.SeatKey{"desk"}, Text: "Withdrawn {name} wake"},
				{Every: domain.PlanDuration(time.Hour), Seats: []domain.SeatKey{"desk"}, Text: "Stopped {name} wake"},
			},
		}},
	}
	base := &stubLifecycleLeaveRepo{}
	repo := &stubTargetedWakeupRepo{
		stubLifecycleLeaveRepo: base,
		origin:                 domain.CrewThreadOrigin{ThreadID: 100, CrewID: 3, CrewName: "Shop", Kind: domain.StructureObjectThread, Key: "daily", IsKept: true},
		plan:                   plan,
		planFound:              true,
		planRecords: []domain.PlanWakeupRecord{
			{ID: 1, Body: "Withdrawn Shop wake", IntervalSeconds: &everySec, Seats: []domain.SeatKey{"desk"}, State: domain.WakeupStateWithdrawn},
			{ID: 2, Body: "Stopped Shop wake", IntervalSeconds: &everySec, Seats: []domain.SeatKey{"desk"}, State: domain.WakeupStateStopped},
		},
	}
	svc := newLifecycleLeaveTestService(base, now)
	svc.stores.Wakeups = repo
	svc.stores.PlanWakeups = repo
	if err := svc.restoreStandingThreadWakeupsOnReopen(context.Background(), 100, now); err != nil {
		t.Fatalf("restoreStandingThreadWakeupsOnReopen: %v", err)
	}
	if len(repo.createdPlan) != 1 || repo.createdPlan[0].Body != "Stopped Shop wake" {
		t.Fatalf("createdPlan = %+v, want only Stopped Shop wake", repo.createdPlan)
	}
}

type keepingWakeRule struct {
	asked []domain.AskedGesture
	kept  []domain.KeptGesture
	hold  bool
}

func (r *keepingWakeRule) ObserveGesture(_ context.Context, asked domain.AskedGesture) error {
	r.asked = append(r.asked, asked)
	if r.hold {
		return &domain.StoppedGesture{
			Refusal: domain.Conflict(apiv3.CodeStructureAgreement, "Needs agreement.", "Wait."),
			Needed:  &domain.NeededAgreement{CrewID: 3, Gesture: domain.StructureGestureWake, Thread: asked.Thread},
		}
	}
	return nil
}

func (r *keepingWakeRule) FindCrewOwner(context.Context, int64) int64 { return 0 }

func (r *keepingWakeRule) StopGesture(_ context.Context, stopped *domain.StoppedGesture, kept domain.KeptGesture) error {
	r.kept = append(r.kept, kept)
	return stopped.Refusal
}

func TestCreateWakeupKeptAndReplayedPreservesSeatsAndSelf(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC)
	ownerID, sessID, teamID := int64(7), int64(42), int64(5)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 11, SessionID: sessID}
	thread := domain.Thread{
		ID: 100, Subject: "Daily", State: domain.ThreadStateOpen,
		Scope: domain.ThreadScopeTeam, TeamID: &teamID, OwnerUserID: &ownerID, CreatedBy: 11,
	}
	base := &stubLifecycleLeaveRepo{thread: thread, participants: wakeupAuthorParticipants(ownerID, sessID)}
	repo := &stubTargetedWakeupRepo{
		stubLifecycleLeaveRepo: base,
		audience:               domain.CrewAudience{OwnerUserID: ownerID, HoldsSeat: true},
		activeCrew:             true,
		origin:                 domain.CrewThreadOrigin{ThreadID: 100, CrewID: 3, Kind: domain.StructureObjectThread, Key: "daily", IsKept: true},
		plan: domain.StructurePlan{
			Seats:   []domain.Seat{{Key: "desk"}, {Key: "billing"}},
			Threads: []domain.PlanThread{{Key: "daily", Participants: []domain.PlanParticipant{{Party: domain.PlanPartySeat, Seat: "desk"}, {Party: domain.PlanPartySeat, Seat: "billing"}}}},
		},
		planFound: true,
		lineageID: 55,
	}
	rule := &keepingWakeRule{hold: true}
	svc := newLifecycleLeaveTestService(base, now)
	svc.auth = repo
	svc.stores.AgentIdentity = repo
	svc.stores.Availability = readAccessAvailability{}
	svc.stores.TeamMembership = repo
	svc.stores.Wakeups = repo
	svc.stores.PlanWakeups = repo
	svc.SetGestureObserver(rule)

	if _, err := svc.CreateWakeup(context.Background(), actor, CreateWakeupInput{
		ThreadID: 100, Body: "Check desk", In: "10m", Seats: []string{"desk", "billing"},
	}); err == nil {
		t.Fatal("expected kept agreement error on seat wakeup")
	}
	if _, err := svc.CreateWakeup(context.Background(), actor, CreateWakeupInput{
		ThreadID: 100, Body: "Check self", In: "10m", Self: true,
	}); err == nil {
		t.Fatal("expected kept agreement error on self wakeup")
	}
	if len(rule.kept) != 2 || len(repo.createdWakes) != 0 {
		t.Fatalf("kept=%d created=%d, want 2 kept and 0 created", len(rule.kept), len(repo.createdWakes))
	}

	rule.hold = false
	for _, kept := range rule.kept {
		stored, err := kept.Stored()
		if err != nil {
			t.Fatal(err)
		}
		reloaded, err := domain.ReadKeptGesture(stored)
		if err != nil {
			t.Fatal(err)
		}
		reloaded.Asker = actor
		if _, err := svc.RepeatKeptGesture(context.Background(), reloaded); err != nil {
			t.Fatalf("RepeatKeptGesture(%s): %v", stored, err)
		}
	}
	if len(repo.createdWakes) != 2 {
		t.Fatalf("createdWakes = %d, want 2", len(repo.createdWakes))
	}
	if !slices.Equal(repo.createdWakes[0].TargetSeats, []domain.SeatKey{"desk", "billing"}) || repo.createdWakes[0].TargetCrewID == nil || *repo.createdWakes[0].TargetCrewID != 3 {
		t.Fatalf("replayed seat wakeup = %+v", repo.createdWakes[0])
	}
	if repo.createdWakes[1].TargetLineageID == nil || *repo.createdWakes[1].TargetLineageID != 55 || len(repo.createdWakes[1].TargetSeats) != 0 {
		t.Fatalf("replayed self wakeup = %+v", repo.createdWakes[1])
	}
}
