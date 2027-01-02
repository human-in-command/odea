package messaging

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type guardOrderObservationStore struct {
	around   domain.GestureSurroundings
	works    map[int64]domain.CrewWork
	recorded []domain.StructureObservation
}

func (s *guardOrderObservationStore) ReadGestureSurroundings(context.Context, domain.AskedGesture) (domain.GestureSurroundings, error) {
	return s.around, nil
}

func (s *guardOrderObservationStore) ReadCrewWork(_ context.Context, crewID int64, _ domain.AskedGesture) (domain.CrewWork, bool, error) {
	w, ok := s.works[crewID]
	return w, ok, nil
}

func (s *guardOrderObservationStore) RecordObservations(_ context.Context, observations []domain.StructureObservation) error {
	s.recorded = append(s.recorded, observations...)
	return nil
}

type guardOrderCrewThreads struct {
	origin domain.CrewThreadOrigin
}

func (t guardOrderCrewThreads) FindCrewThread(context.Context, int64) (domain.CrewThreadOrigin, bool, error) {
	return t.origin, t.origin.CrewID != 0, nil
}

func (t guardOrderCrewThreads) ListOpenCrewThreads(context.Context, int64) ([]domain.CrewThreadOrigin, error) {
	return nil, nil
}

func (t guardOrderCrewThreads) ListThreadAnswers(context.Context, int64, int64) ([]domain.CrewAnswer, error) {
	return nil, nil
}

func newGuardOrderObserver(store *guardOrderObservationStore, origin domain.CrewThreadOrigin, now time.Time) *shared.GestureObserver {
	obs := shared.NewGestureObserver(stubInlineTx{}, store, stubFixedClock{now: now}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	obs.SetCrewThreads(guardOrderCrewThreads{origin: origin})
	return obs
}

func assertGuardRefusalCode(t *testing.T, err error, wantCode apiv3.RefusalCode) {
	t.Helper()
	var ref *domain.Refusal
	if !errors.As(err, &ref) {
		t.Fatalf("expected *domain.Refusal(%s), got %T: %v", wantCode, err, err)
	}
	if ref.Code != wantCode {
		t.Fatalf("refusal code = %q, want %q (why: %s)", ref.Code, wantCode, ref.Why)
	}
}

type guardOrderPostRepo struct {
	*leaveReqStubRepo
	messagingports.AgentResolutionRepository
	messagingports.AvailabilityRepository
	messagingports.MessageDeliveryRepository
	messagingports.MessageReadRepository
	messagingports.ReceiptRepository
	messagingports.TeamMembershipRepository
	openQuestions []domain.OpenHumanQuestion
	pendingCount  int
	closedCount   int
	obsStore      *guardOrderObservationStore
}

func (r *guardOrderPostRepo) GetThreadReceiptUpto(context.Context, int64, int64) (int64, error) {
	return 0, domain.ErrNotFound
}

func (r *guardOrderPostRepo) GetSessionLiveness(context.Context, int64) (domain.SessionLiveness, error) {
	return domain.SessionLiveness{}, domain.ErrNotFound
}

func (r *guardOrderPostRepo) GetDefaultReplyTo(context.Context, int64, int64, int64, int64) (*int64, error) {
	return nil, domain.ErrNotFound
}

func (r *guardOrderPostRepo) ListUnreceivedMessages(context.Context, int64, int64, time.Time, int64, int64, int64, int) ([]domain.UnreceivedMessage, int, error) {
	return nil, 0, nil
}

func (r *guardOrderPostRepo) ListOpenHumanQuestions(context.Context, int64, []int64) ([]domain.OpenHumanQuestion, error) {
	return r.openQuestions, nil
}

func (r *guardOrderPostRepo) ListRecentMessagesForConduct(context.Context, int64, int) ([]domain.ConductRecentMessage, error) {
	return nil, nil
}

func (r *guardOrderPostRepo) ComputeRecipientsStatus(context.Context, []domain.RecipientTarget, time.Time) ([]domain.RecipientStatus, error) {
	return nil, nil
}

func (r *guardOrderPostRepo) CreateRequestStatus(_ context.Context, rs domain.RequestStatus) (domain.RequestStatus, error) {
	return rs, nil
}

func (r *guardOrderPostRepo) ListRequestStatusesByMessages(context.Context, []int64) (map[int64][]domain.RequestStatus, error) {
	return map[int64][]domain.RequestStatus{}, nil
}

func (r *guardOrderPostRepo) CountPendingRequests(context.Context, int64) (int, error) {
	return r.pendingCount, nil
}

func (r *guardOrderPostRepo) CloseThread(_ context.Context, _ int64, _ int64, _, _ string, _ time.Time) (domain.Thread, error) {
	r.closedCount++
	th := r.thread
	th.State = domain.ThreadStateClosed
	return th, nil
}

func (r *guardOrderPostRepo) CountThreadParticipants(context.Context, int64) (int, error) {
	return len(r.participants), nil
}

func (r *guardOrderPostRepo) UpdateThreadLastActivity(context.Context, int64, *int64, time.Time) error {
	return nil
}

func (r *guardOrderPostRepo) AddParticipant(_ context.Context, p domain.ThreadParticipant) (domain.ThreadParticipant, bool, error) {
	if r.obsStore != nil {
		var sessID int64
		if p.SessionID != nil {
			sessID = *p.SessionID
		}
		r.obsStore.around.Present = append(r.obsStore.around.Present, domain.GestureActor{
			Asked:    domain.RecordedActor{Agent: p.AgentID, Session: sessID},
			Session:  sessID,
			Account:  p.OwnerUserID,
			IsPerson: p.AgentID == 33,
		})
	}
	return p, true, nil
}

func (r *guardOrderPostRepo) CreateMessage(_ context.Context, m domain.Message) (domain.Message, error) {
	r.nextMsgID++
	m.ID = r.nextMsgID
	r.createdMessages = append(r.createdMessages, m)
	return m, nil
}

func (r *guardOrderPostRepo) IsTeamMember(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *guardOrderPostRepo) HasActiveLiaisonAvailability(context.Context, int64, int64, *int64, string) (bool, error) {
	return false, nil
}

func (r *guardOrderPostRepo) HasActiveThreadAgentGrant(context.Context, int64, int64) (bool, error) {
	return true, nil
}

func (r *guardOrderPostRepo) ResolveAgentByHandle(_ context.Context, ownerUserID int64, agentName, machineName string) (domain.Agent, string, error) {
	if agentName == "alice" && machineName == "odea" {
		return domain.Agent{ID: 33, Name: "alice", AgentType: "human", UserID: &ownerUserID}, "odea", nil
	}
	if agentName == "worker" && machineName == "dev" {
		return domain.Agent{ID: 22, Name: "worker", AgentType: "claude-code", UserID: &ownerUserID}, "dev", nil
	}
	return domain.Agent{}, "", domain.ErrNotFound
}

func (r *guardOrderPostRepo) ListLiveSessionsByAgent(context.Context, int64, int64) ([]domain.SessionDetail, error) {
	return nil, nil
}

func (r *guardOrderPostRepo) GetUserByID(_ context.Context, id int64) (domain.User, error) {
	return domain.User{ID: id, Login: "alice", DisplayName: "Alice", State: "active"}, nil
}

func (r *guardOrderPostRepo) GetUserByLogin(_ context.Context, login string) (domain.User, error) {
	return domain.User{ID: 7, Login: login, DisplayName: "Alice", State: "active"}, nil
}

func (r *guardOrderPostRepo) EnsureHumanAgent(_ context.Context, u domain.User, _ time.Time) (domain.Agent, error) {
	return domain.Agent{ID: 33, Name: u.Login, AgentType: "human", UserID: &u.ID}, nil
}

func newGuardOrderMessagingService(repo *guardOrderPostRepo, obs *shared.GestureObserver, now time.Time) *Service {
	svc := NewService(stubInlineTx{}, Stores{
		AgentResolution:   repo,
		Availability:      repo,
		TeamMembership:    repo,
		ThreadQueries:     repo,
		ThreadWrites:      repo,
		ThreadLifecycle:   repo,
		ThreadGrants:      repo,
		PendingInvites:    repo,
		Wakeups:           repo,
		ParticipantReads:  repo,
		ParticipantWrites: repo,
		MessageReads:      repo,
		MessageWrites:     repo,
		MessageDelivery:   repo,
		Receipts:          repo,
		Requests:          repo,
		RequestLeave:      repo,
		Conduct:           repo,
		AgentIdentity:     repo,
	}, repo, nil, stubFixedClock{now: now})
	svc.SetGestureObserver(obs)
	return svc
}

func guardOrderFixture(mode domain.CrewMode, seat domain.Seat, threadEnd domain.PlanThreadEnd, now time.Time) (*guardOrderObservationStore, domain.CrewThreadOrigin, *guardOrderPostRepo) {
	ownerID := int64(7)
	workerAgentID, workerSessID := int64(22), int64(50)
	otherAgentID, otherSessID := int64(23), int64(60)
	humanAgentID := int64(33)
	crewID := int64(40)
	threadID := int64(400)

	workerGestureActor := domain.GestureActor{
		Asked:   domain.RecordedActor{Agent: workerAgentID, Session: workerSessID},
		Session: workerSessID,
		Account: ownerID,
		Lineage: 3,
		Hold:    domain.SeatHold{CrewID: crewID, Seat: seat.Key},
	}
	humanGestureActor := domain.GestureActor{
		Asked:    domain.RecordedActor{Agent: humanAgentID},
		Account:  ownerID,
		IsPerson: true,
	}

	store := &guardOrderObservationStore{
		around: domain.GestureSurroundings{
			Asked:   []domain.GestureActor{workerGestureActor, humanGestureActor},
			Present: []domain.GestureActor{workerGestureActor, humanGestureActor},
		},
		works: map[int64]domain.CrewWork{
			crewID: {
				CrewID:      crewID,
				StructureID: 4,
				Version:     2,
				Mode:        mode,
				Situation: domain.CrewSituation{
					CrewID:   crewID,
					Owner:    ownerID,
					Sessions: []domain.CrewSession{{Seat: seat.Key, Lineage: 3}},
					Threads:  []domain.CrewThread{{ID: threadID, Key: "daily"}},
					Plan: domain.StructurePlan{
						Seats: []domain.Seat{seat},
						Threads: []domain.PlanThread{{
							Key: "daily",
							End: threadEnd,
							Participants: []domain.PlanParticipant{
								{Party: domain.PlanPartyOwner, Entry: domain.PlanParticipantPresent},
								{Party: domain.PlanPartySeat, Seat: seat.Key, Entry: domain.PlanParticipantPresent},
							},
						}},
					},
				},
			},
		},
	}
	origin := domain.CrewThreadOrigin{ThreadID: threadID, CrewID: crewID, Kind: domain.StructureObjectThread, Key: "daily", End: threadEnd, IsKept: true}
	repo := &guardOrderPostRepo{
		obsStore: store,
		leaveReqStubRepo: &leaveReqStubRepo{
			stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{
				thread: domain.Thread{ID: threadID, Subject: "Daily", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal, OwnerUserID: &ownerID, CreatedBy: workerAgentID},
				participants: []domain.ThreadParticipant{
					{ID: 1, ThreadID: threadID, AgentID: workerAgentID, SessionID: &workerSessID, Role: string(domain.ParticipantRoleMember), AgentName: "worker", MachineName: "dev", AgentType: "claude-code", OwnerUserID: ownerID},
					{ID: 2, ThreadID: threadID, AgentID: otherAgentID, SessionID: &otherSessID, Role: string(domain.ParticipantRoleMember), AgentName: "other", MachineName: "dev", AgentType: "claude-code", OwnerUserID: ownerID},
					{ID: 3, ThreadID: threadID, AgentID: humanAgentID, Role: string(domain.ParticipantRoleMember), AgentName: "alice", AgentType: "human", OwnerUserID: ownerID},
				},
			},
		},
	}
	return store, origin, repo
}

func TestPostMessageStructureBarrierBeforeConfirm(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: 7, AgentID: 22, SessionID: 50, AgentName: "worker", MachineName: "dev"}
	seat := domain.Seat{Key: "desk", QuestionsOwner: false}

	t.Run("block mode returns structure_refuses before question_already_open and self_contained_confirmation_required", func(t *testing.T) {
		store, origin, repo := guardOrderFixture(domain.CrewBlocks, seat, domain.PlanThreadEnd{}, now)
		repo.openQuestions = []domain.OpenHumanQuestion{{ID: 99, AuthorHandle: "worker@dev", Excerpt: "Open?", CreatedAt: now}}
		svc := newGuardOrderMessagingService(repo, newGuardOrderObserver(store, origin, now), now)

		_, err := svc.PostMessage(t.Context(), actor, PostMessageInput{
			ThreadID: 400,
			Content:  "Should we proceed?",
			Question: true,
			Confirm:  false,
		})
		assertGuardRefusalCode(t, err, apiv3.CodeStructureRefuses)
	})

	t.Run("observe mode records 0 observations on 409 confirm and 1 on retry with confirm", func(t *testing.T) {
		store, origin, repo := guardOrderFixture(domain.CrewObserves, seat, domain.PlanThreadEnd{}, now)
		svc := newGuardOrderMessagingService(repo, newGuardOrderObserver(store, origin, now), now)

		_, err := svc.PostMessage(t.Context(), actor, PostMessageInput{
			ThreadID: 400,
			Content:  "Should we proceed?",
			Question: true,
			Confirm:  false,
		})
		assertGuardRefusalCode(t, err, apiv3.CodeSelfContainedConfirmReq)
		if len(store.recorded) != 0 {
			t.Fatalf("expected 0 recorded observations on 409, got %d", len(store.recorded))
		}

		if _, err := svc.PostMessage(t.Context(), actor, PostMessageInput{
			ThreadID: 400,
			Content:  "Should we proceed?",
			Question: true,
			Confirm:  true,
		}); err != nil {
			t.Fatalf("retry with Confirm=true failed: %v", err)
		}
		if len(store.recorded) != 1 {
			t.Fatalf("expected exactly 1 recorded observation after Confirm=true, got %d", len(store.recorded))
		}
	})
}

func TestCloseThreadStructureBarrierBeforePendingRequests(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: 7, AgentID: 22, SessionID: 50, AgentName: "worker", MachineName: "dev"}
	seat := domain.Seat{Key: "desk"}

	t.Run("block mode returns structure_refuses before pending_requests", func(t *testing.T) {
		store, origin, repo := guardOrderFixture(domain.CrewBlocks, seat, domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever}, now)
		repo.pendingCount = 2
		svc := newGuardOrderMessagingService(repo, newGuardOrderObserver(store, origin, now), now)

		_, err := svc.CloseThread(t.Context(), actor, CloseThreadInput{
			ThreadID:   400,
			Conclusion: "Done",
			Confirm:    false,
		})
		assertGuardRefusalCode(t, err, apiv3.CodeStructureRefuses)
	})

	t.Run("observe mode records 0 observations on 409 pending_requests and 1 on retry with confirm", func(t *testing.T) {
		store, origin, repo := guardOrderFixture(domain.CrewObserves, seat, domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever}, now)
		repo.pendingCount = 2
		svc := newGuardOrderMessagingService(repo, newGuardOrderObserver(store, origin, now), now)

		_, err := svc.CloseThread(t.Context(), actor, CloseThreadInput{
			ThreadID:   400,
			Conclusion: "Done",
			Confirm:    false,
		})
		assertGuardRefusalCode(t, err, apiv3.CodePendingRequests)
		if len(store.recorded) != 0 {
			t.Fatalf("expected 0 recorded observations on 409, got %d", len(store.recorded))
		}

		if _, err := svc.CloseThread(t.Context(), actor, CloseThreadInput{
			ThreadID:   400,
			Conclusion: "Done",
			Confirm:    true,
		}); err != nil {
			t.Fatalf("retry with Confirm=true failed: %v", err)
		}
		if len(store.recorded) != 1 {
			t.Fatalf("expected exactly 1 recorded observation after Confirm=true, got %d", len(store.recorded))
		}
	})
}

func TestLeaveThreadStructureBarrierBeforePendingRequests(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	actor := domain.Actor{Kind: domain.ActorSession, UserID: 7, AgentID: 22, SessionID: 50, AgentName: "worker", MachineName: "dev"}
	seat := domain.Seat{Key: "desk"}

	t.Run("block mode returns structure_refuses before pending_requests and closes 0 requests", func(t *testing.T) {
		store, origin, repo := guardOrderFixture(domain.CrewBlocks, seat, domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever}, now)
		repo.openRequestIDs = []int64{101}
		svc := newGuardOrderMessagingService(repo, newGuardOrderObserver(store, origin, now), now)

		_, err := svc.LeaveThread(t.Context(), actor, 400, "stepping out", false)
		assertGuardRefusalCode(t, err, apiv3.CodeStructureRefuses)
		if repo.closedCause != "" {
			t.Fatalf("expected 0 requests closed when refused by structure, got cause %q", repo.closedCause)
		}
	})

	t.Run("observe mode records 0 observations on 409 pending_requests and 1 on retry with confirm", func(t *testing.T) {
		store, origin, repo := guardOrderFixture(domain.CrewObserves, seat, domain.PlanThreadEnd{Kind: domain.PlanThreadEndsNever}, now)
		repo.openRequestIDs = []int64{101}
		svc := newGuardOrderMessagingService(repo, newGuardOrderObserver(store, origin, now), now)

		_, err := svc.LeaveThread(t.Context(), actor, 400, "stepping out", false)
		assertGuardRefusalCode(t, err, apiv3.CodePendingRequests)
		if len(store.recorded) != 0 {
			t.Fatalf("expected 0 recorded observations on 409, got %d", len(store.recorded))
		}

		if _, err := svc.LeaveThread(t.Context(), actor, 400, "stepping out", true); err != nil {
			t.Fatalf("retry with confirm=true failed: %v", err)
		}
		if len(store.recorded) != 1 {
			t.Fatalf("expected exactly 1 recorded observation after confirm=true, got %d", len(store.recorded))
		}
	})
}

func TestPostMessageEnterThreadObserveNotDoubleCounted(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID}
	seat := domain.Seat{Key: "desk", QuestionsOwner: false}
	store, origin, repo := guardOrderFixture(domain.CrewObserves, seat, domain.PlanThreadEnd{}, now)
	repo.participants = repo.participants[:2]
	store.around.Present = store.around.Present[:1]
	store.works[40].Situation.Plan.Threads[0].Participants = []domain.PlanParticipant{
		{Party: domain.PlanPartySeat, Seat: seat.Key, Entry: domain.PlanParticipantPresent},
	}
	svc := newGuardOrderMessagingService(repo, newGuardOrderObserver(store, origin, now), now)

	_, err := svc.PostMessage(t.Context(), actor, PostMessageInput{
		ThreadID:          400,
		Content:           "Check this",
		IsRequest:         true,
		RequestRecipients: []string{"alice@odea"},
		AuthorParticipant: true,
	})
	assertGuardRefusalCode(t, err, apiv3.CodeSelfTarget)
	if len(store.recorded) != 0 {
		t.Fatalf("expected 0 recorded observations (including EnterThread) on 409, got %d: %+v", len(store.recorded), store.recorded)
	}

	if _, err := svc.PostMessage(t.Context(), actor, PostMessageInput{
		ThreadID:          400,
		Content:           "Check this",
		IsRequest:         true,
		RequestRecipients: []string{"worker@dev"},
		AuthorParticipant: true,
	}); err != nil {
		t.Fatalf("retry targeting worker failed: %v", err)
	}
	enterCount := 0
	for _, obs := range store.recorded {
		if obs.Gesture == domain.StructureGestureEnterThread {
			enterCount++
			if obs.Reason == domain.StructureReasonForeseen {
				t.Fatalf("expected EnterThread to record deviation (not Foreseen via premature AddParticipant), got %+v", obs)
			}
		}
	}
	if enterCount != 1 {
		t.Fatalf("expected exactly 1 EnterThread observation after retry, got %d (total %d)", enterCount, len(store.recorded))
	}
}
