package messaging

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type wakeupPauseTestTx struct{ ports.TxManager }

func (wakeupPauseTestTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type wakeupPauseTestRepo struct {
	messagingports.ThreadQueryRepository
	messagingports.ParticipantReadRepository
	messagingports.ThreadGrantRepository
	messagingports.TeamMembershipRepository
	messagingports.AvailabilityRepository
	thread       domain.Thread
	pctx         messagingports.WakeupPauseContext
	wakeup       domain.Wakeup
	missedNotice *domain.MissedWakeupNotice
	pausedBySeat domain.SeatKey
	isTeamMember map[int64]bool
	hasGrant     map[int64]bool
	liaisonAvail map[int64]bool
	participants map[int64]bool
	readCalls    int
}

func (r *wakeupPauseTestRepo) GetThread(_ context.Context, id int64) (domain.Thread, error) {
	if r.thread.ID != id {
		return domain.Thread{}, domain.ErrNotFound
	}
	return r.thread, nil
}

func (r *wakeupPauseTestRepo) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	return nil, nil
}

func (r *wakeupPauseTestRepo) FindParticipant(_ context.Context, _ int64, _ int64, sessionID *int64) (domain.ThreadParticipant, bool, error) {
	if sessionID != nil && r.participants[*sessionID] {
		return domain.ThreadParticipant{SessionID: sessionID}, true, nil
	}
	return domain.ThreadParticipant{}, false, nil
}

func (r *wakeupPauseTestRepo) IsTeamMember(_ context.Context, _ int64, userID int64) (bool, error) {
	return r.isTeamMember[userID], nil
}

func (r *wakeupPauseTestRepo) UserIsHumanParticipantInThread(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (r *wakeupPauseTestRepo) UserHasAdmittedAgentInThread(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (r *wakeupPauseTestRepo) HasActiveThreadAgentGrant(_ context.Context, _ int64, agentID int64) (bool, error) {
	return r.hasGrant[agentID], nil
}

func (r *wakeupPauseTestRepo) HasActiveLiaisonAvailability(_ context.Context, _ int64, _ int64, sessionID *int64, _ string) (bool, error) {
	return sessionID != nil && r.liaisonAvail[*sessionID], nil
}

func (r *wakeupPauseTestRepo) ReadWakeupPauseContext(context.Context, int64, int, int64, *int64) (messagingports.WakeupPauseContext, error) {
	r.readCalls++
	return r.pctx, nil
}

func (r *wakeupPauseTestRepo) PauseWakeup(_ context.Context, threadID int64, number int, bySeat domain.SeatKey, now time.Time) (domain.Wakeup, error) {
	if r.wakeup.ThreadID != threadID || r.wakeup.Number != number {
		return domain.Wakeup{}, domain.ErrNotFound
	}
	if bySeat == "" {
		if r.wakeup.PausedAt == nil {
			at := now
			r.wakeup.PausedAt = &at
		}
		r.pausedBySeat = ""
		r.wakeup.PausedBySeat = ""
		return r.wakeup, nil
	}
	if r.wakeup.PausedAt == nil {
		r.pausedBySeat = bySeat
		at := now
		r.wakeup.PausedAt = &at
		r.wakeup.PausedBySeat = bySeat
	}
	return r.wakeup, nil
}

func (r *wakeupPauseTestRepo) ResumeWakeup(_ context.Context, threadID int64, number int, _ time.Time, _ *time.Location) (domain.Wakeup, *domain.MissedWakeupNotice, error) {
	if r.wakeup.ThreadID != threadID || r.wakeup.Number != number {
		return domain.Wakeup{}, nil, domain.ErrNotFound
	}
	var notice *domain.MissedWakeupNotice
	if r.wakeup.PausedAt != nil {
		r.wakeup.PausedAt = nil
		r.wakeup.PausedBySeat = ""
		if r.missedNotice != nil {
			r.wakeup.State = string(domain.WakeupStateStopped)
			r.wakeup.EndReason = domain.WakeupEndReasonMissedDuringPause
			due := r.missedNotice.DueAt
			r.wakeup.MissedDueAt = &due
			notice = r.missedNotice
		}
	}
	return r.wakeup, notice, nil
}

func TestPauseAndResumeWakeupAuthorityAndIsolation(t *testing.T) {
	ownerID := int64(7)
	teamID := int64(44)
	due := time.Date(2027, 1, 2, 11, 0, 0, 0, time.UTC)
	plan := domain.StructurePlan{
		Seats: []domain.Seat{
			{Key: "top"},
			{Key: "lead", Above: "top"},
			{Key: "dev", Above: "lead"},
			{Key: "qa", Above: "top"},
		},
	}
	repo := &wakeupPauseTestRepo{
		thread: domain.Thread{ID: 55, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, State: domain.ThreadStateOpen},
		pctx: messagingports.WakeupPauseContext{
			OwnerUserID:   ownerID,
			ThreadCrewID:  9,
			ThreadHasCrew: true,
			Plan:          plan,
			TargetSeats:   []domain.SeatKey{"dev"},
		},
		wakeup:       domain.Wakeup{ID: 3, ThreadID: 55, Number: 1, State: string(domain.WakeupStateActive)},
		participants: map[int64]bool{20: true, 25: true},
		isTeamMember: map[int64]bool{ownerID: true, 88: true},
		hasGrant:     map[int64]bool{100: true},
		liaisonAvail: map[int64]bool{35: true},
	}
	svc := NewService(wakeupPauseTestTx{}, Stores{
		ThreadQueries:    repo,
		ParticipantReads: repo,
		ThreadGrants:     repo,
		TeamMembership:   repo,
		Availability:     repo,
	}, nil, nil, nil)
	svc.SetWakeupPauses(repo)

	leadActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 100, SessionID: 10}
	leafActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 100, SessionID: 20}
	liaisonActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: 100, SessionID: 25}

	repo.pctx.Caller = domain.StructureCaller{CrewID: 9, Seat: "dev"}
	if _, err := svc.PauseWakeup(context.Background(), leafActor, 55, 1); err == nil {
		t.Fatal("leaf seat must not pause wakeup")
	}

	repo.pctx.Caller = domain.StructureCaller{CrewID: 9, Seat: "top", IsLiaison: true}
	if _, err := svc.PauseWakeup(context.Background(), liaisonActor, 55, 1); err == nil {
		t.Fatal("liaison session must not pause wakeup")
	} else {
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) || strings.Contains(strings.ToLower(refusal.Why+refusal.WhatToDo), "seat") {
			t.Fatalf("liaison refusal must be neutral 403, got %v", err)
		}
	}

	repo.pctx.Caller = domain.StructureCaller{CrewID: 9, Seat: "lead"}
	paused, err := svc.PauseWakeup(context.Background(), leadActor, 55, 1)
	if err != nil || !paused.IsPaused() || repo.pausedBySeat != "lead" {
		t.Fatalf("superior outside thread pause = (%+v, %v), seat=%q", paused, err, repo.pausedBySeat)
	}

	repo.participants[10] = true
	repo.pctx.TargetSeats = []domain.SeatKey{"lead", "dev"}
	ownerOp := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID}
	if _, err := svc.PauseWakeup(context.Background(), ownerOp, 55, 1); err != nil || repo.pausedBySeat != "" {
		t.Fatalf("owner pause takeover = (%v, seat=%q), want nil err and empty seat", err, repo.pausedBySeat)
	}

	repo.pctx.WakeupPaused = true
	repo.pctx.WakeupPausedBySeat = ""
	if _, err := svc.ResumeWakeup(context.Background(), leadActor, 55, 1); err == nil {
		t.Fatal("agent must not resume owner-paused wakeup")
	}

	repo.pctx.WakeupPausedBySeat = "lead"
	repo.missedNotice = &domain.MissedWakeupNotice{ThreadID: 55, WakeupID: 3, Number: 1, MessageID: 777, DueAt: due}
	resumed, err := svc.ResumeWakeup(context.Background(), leadActor, 55, 1)
	if err != nil || resumed.Wakeup.IsPaused() || resumed.MissedReportMessageID == nil || *resumed.MissedReportMessageID != 777 {
		t.Fatalf("seat above in shared thread resume = (%+v, %v)", resumed, err)
	}

	repo.thread = domain.Thread{ID: 55, Scope: domain.ThreadScopeTeam, TeamID: &teamID, OwnerUserID: nil, State: domain.ThreadStateOpen}
	callsBefore := repo.readCalls
	foreignOp := domain.Actor{Kind: domain.ActorOperator, UserID: 999}
	_, err = svc.PauseWakeup(context.Background(), foreignOp, 55, 1)
	var refusal *domain.Refusal
	if !errors.As(err, &refusal) || refusal.Status != http.StatusNotFound || repo.readCalls != callsBefore {
		t.Fatalf("foreign tenant on team thread = (%v, readCalls delta=%d), want 404 without structure read", err, repo.readCalls-callsBefore)
	}

	nonOwnerOp := domain.Actor{Kind: domain.ActorOperator, UserID: 88}
	_, err = svc.PauseWakeup(context.Background(), nonOwnerOp, 55, 1)
	if !errors.As(err, &refusal) || refusal.Status != http.StatusForbidden ||
		strings.Contains(strings.ToLower(refusal.Why+refusal.WhatToDo), "seat") ||
		strings.Contains(strings.ToLower(refusal.Why+refusal.WhatToDo), "crew") {
		t.Fatalf("non-owner team operator = %v, want neutral 403", err)
	}

	repo.pctx = messagingports.WakeupPauseContext{}
	repo.wakeup.State = string(domain.WakeupStateActive)
	if _, err := svc.PauseWakeup(context.Background(), nonOwnerOp, 55, 1); err != nil {
		t.Fatalf("team operator on unstructured team thread must be allowed: %v", err)
	}

	archivedAt := due
	repo.thread.ArchivedAt = &archivedAt
	repo.thread.State = domain.ThreadStateArchived
	_, err = svc.PauseWakeup(context.Background(), ownerOp, 55, 1)
	if !errors.As(err, &refusal) || refusal.Status != http.StatusConflict {
		t.Fatalf("archived thread = %v, want 409 conflict", err)
	}

	assertNotFound := func(label string, actor domain.Actor) {
		t.Helper()
		for _, action := range []struct {
			name string
			run  func() error
		}{
			{"pause", func() error { _, err := svc.PauseWakeup(context.Background(), actor, 55, 1); return err }},
			{"resume", func() error { _, err := svc.ResumeWakeup(context.Background(), actor, 55, 1); return err }},
		} {
			gotErr := action.run()
			var gotRefusal *domain.Refusal
			if !errors.As(gotErr, &gotRefusal) || gotRefusal.Status != http.StatusNotFound {
				t.Fatalf("%s (%s) = %v, want 404", label, action.name, gotErr)
			}
		}
	}

	unadmittedOutsideCrew := domain.Actor{Kind: domain.ActorSession, UserID: 88, AgentID: 200, SessionID: 30}
	liaisonNonParticipant := domain.Actor{Kind: domain.ActorSession, UserID: 88, AgentID: 201, SessionID: 35}
	repo.pctx = messagingports.WakeupPauseContext{
		OwnerUserID:   ownerID,
		ThreadCrewID:  9,
		ThreadHasCrew: true,
		Plan:          plan,
		TargetSeats:   []domain.SeatKey{"dev"},
	}

	repo.thread = domain.Thread{
		ID: 55, Scope: domain.ThreadScopeTeam, TeamID: &teamID, TeamVisibility: "team", State: domain.ThreadStateOpen,
	}
	assertNotFound("unadmitted outside crew on open team thread", unadmittedOutsideCrew)

	repo.thread.ArchivedAt = &archivedAt
	repo.thread.State = domain.ThreadStateArchived
	assertNotFound("unadmitted outside crew on archived team thread", unadmittedOutsideCrew)

	repo.thread = domain.Thread{
		ID: 55, Scope: domain.ThreadScopeTeam, TeamID: &teamID, TeamVisibility: "participants", State: domain.ThreadStateOpen,
	}
	repo.pctx.Caller = domain.StructureCaller{IsLiaison: true}
	assertNotFound("non-participant liaison on open participants-only team thread", liaisonNonParticipant)

	repo.thread.ArchivedAt = &archivedAt
	repo.thread.State = domain.ThreadStateArchived
	assertNotFound("non-participant liaison on archived participants-only team thread", liaisonNonParticipant)
}
