package messaging

import (
	"context"
	"fmt"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type actionScopeMsgRepo struct {
	*stubLifecycleLeaveRepo
	messagingports.MessageReadRepository
	messagingports.TeamMembershipRepository
	messagingports.AvailabilityRepository
	messagingports.AnnouncementRepository
	messagingports.MessageHideRepository
	teamMembers map[int64]map[int64]bool
	annTeamID   int64
	annTaken    bool
	annReleased bool
	goalApplied bool
	granted     bool
	hiddenSet   bool
}

func (r *actionScopeMsgRepo) IsTeamMember(_ context.Context, teamID, userID int64) (bool, error) {
	return r.teamMembers[teamID][userID], nil
}

func (r *actionScopeMsgRepo) HasActiveAvailability(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (r *actionScopeMsgRepo) HasActiveLiaisonAvailability(context.Context, int64, int64, *int64, string) (bool, error) {
	return false, nil
}

func (r *actionScopeMsgRepo) HasActiveThreadAgentGrant(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (r *actionScopeMsgRepo) UserIsHumanParticipantInThread(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (r *actionScopeMsgRepo) UserHasAdmittedAgentInThread(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (r *actionScopeMsgRepo) GrantThreadAgent(context.Context, int64, int64, int64, time.Time) error {
	r.granted = true
	return nil
}

func (r *actionScopeMsgRepo) ApplyThreadGoal(context.Context, messagingports.ApplyThreadGoalInput) (int64, error) {
	r.goalApplied = true
	return 700, nil
}

func (r *actionScopeMsgRepo) CreateThread(_ context.Context, th domain.Thread) (domain.Thread, error) {
	th.ID = 900
	r.thread = th
	return th, nil
}

func (r *actionScopeMsgRepo) AddParticipant(_ context.Context, p domain.ThreadParticipant) (domain.ThreadParticipant, bool, error) {
	r.participants = append(r.participants, p)
	return p, true, nil
}

func (r *actionScopeMsgRepo) GetAnnouncementTeamID(context.Context, int64) (int64, error) {
	return r.annTeamID, nil
}

func (r *actionScopeMsgRepo) TakeAnnouncement(_ context.Context, msgID, agentID int64, sessID *int64, now time.Time) (domain.AnnouncementTake, error) {
	r.annTaken = true
	return domain.AnnouncementTake{ID: 1, MessageID: msgID, AgentID: agentID, SessionID: sessID, TakenAt: now}, nil
}

func (r *actionScopeMsgRepo) ReleaseAnnouncement(_ context.Context, msgID, agentID int64, now time.Time) (domain.AnnouncementTake, error) {
	r.annReleased = true
	return domain.AnnouncementTake{ID: 1, MessageID: msgID, AgentID: agentID, TakenAt: now}, nil
}

func (r *actionScopeMsgRepo) SetAnnouncementTakeLiaisonThread(context.Context, int64, int64) error {
	return nil
}

func (r *actionScopeMsgRepo) ListTeamListeningLiaisonMachineIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}

func (r *actionScopeMsgRepo) GetMessage(_ context.Context, id int64) (domain.Message, error) {
	author := int64(55)
	return domain.Message{ID: id, ThreadID: r.thread.ID, Content: "Task announcement", AuthorAgent: &author}, nil
}

func (r *actionScopeMsgRepo) GetUserByID(_ context.Context, id int64) (domain.User, error) {
	return domain.User{ID: id, Login: fmt.Sprintf("user-%d", id), DisplayName: "User", State: "active"}, nil
}

func (r *actionScopeMsgRepo) GetUserByLogin(_ context.Context, login string) (domain.User, error) {
	return domain.User{ID: 1, Login: login, DisplayName: "User", State: "active"}, nil
}

func (r *actionScopeMsgRepo) EnsureHumanAgent(_ context.Context, u domain.User, _ time.Time) (domain.Agent, error) {
	return domain.Agent{ID: u.ID + 10, Name: u.Login, AgentType: "human", UserID: &u.ID}, nil
}

func (r *actionScopeMsgRepo) CreateBreadcrumb(_ context.Context, b domain.Breadcrumb) (domain.Breadcrumb, error) {
	return b, nil
}

func (r *actionScopeMsgRepo) LoadMessageHideTarget(context.Context, int64, int64) (messagingports.MessageHideTarget, error) {
	ag := int64(55)
	authorUID := int64(1)
	return messagingports.MessageHideTarget{Kind: "message", AuthorAgent: &ag, AuthorUserID: &authorUID}, nil
}

func (r *actionScopeMsgRepo) SetMessageHiddenState(context.Context, int64, int64, *time.Time, *string) error {
	r.hiddenSet = true
	return nil
}

func newActionScopeMsgService(repo *actionScopeMsgRepo, now time.Time) *Service {
	return NewService(stubInlineTx{}, Stores{
		ThreadQueries:         repo,
		ThreadWrites:          repo,
		ThreadLifecycle:       repo,
		ParticipantReads:      repo,
		ParticipantWrites:     repo,
		MessageReads:          repo,
		MessageWrites:         repo,
		Requests:              repo,
		PendingInvites:        repo,
		Wakeups:               repo,
		ThreadGrants:          repo,
		TeamMembership:        repo,
		Availability:          repo,
		Announcements:         repo,
		Conduct:               repo,
		ThreadView:            repo,
		ThreadMessagesContext: repo,
		AgentIdentity:         repo,
		MessageHide:           repo,
	}, repo, nil, stubFixedClock{now: now})
}

func TestThreadActionScopeDeniesNonMemberPlatformAdmin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC)
	teamID := int64(5)
	ownerID := int64(1)

	nonMemberAdmin := domain.Actor{Kind: domain.ActorOperator, UserID: 99, UserLogin: "bob-admin", AgentID: 99, PlatformAdmin: true}
	nonMemberUser := domain.Actor{Kind: domain.ActorOperator, UserID: 88, UserLogin: "bob", AgentID: 88}
	memberAdmin := domain.Actor{Kind: domain.ActorOperator, UserID: 1, UserLogin: "alice-admin", AgentID: 11, PlatformAdmin: true}

	t.Run("open_team_thread refuses non-member admin identically to outsider", func(t *testing.T) {
		repo := &actionScopeMsgRepo{
			stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{},
			teamMembers:            map[int64]map[int64]bool{teamID: {ownerID: true}},
		}
		svc := newActionScopeMsgService(repo, now)

		_, errOut := svc.CreateThread(ctx, nonMemberUser, CreateThreadInput{Subject: "Team Topic", TeamID: &teamID})
		_, errAdm := svc.CreateThread(ctx, nonMemberAdmin, CreateThreadInput{Subject: "Team Topic", TeamID: &teamID})
		assertRefusalStatusCode(t, errOut, 403, apiv3.CodeTeamAccess)
		assertRefusalStatusCode(t, errAdm, 403, apiv3.CodeTeamAccess)

		if _, err := svc.CreateThread(ctx, memberAdmin, CreateThreadInput{Subject: "Team Topic", TeamID: &teamID}); err != nil {
			t.Fatalf("team member admin CreateThread failed: %v", err)
		}
	})

	t.Run("take and release announcement refuse non-member admin identically to outsider", func(t *testing.T) {
		repo := &actionScopeMsgRepo{
			stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{
				thread: domain.Thread{ID: 100, Subject: "Anns", State: domain.ThreadStateOpen, Scope: domain.ThreadScopeTeam, TeamID: &teamID},
			},
			teamMembers: map[int64]map[int64]bool{teamID: {ownerID: true}},
			annTeamID:   teamID,
		}
		svc := newActionScopeMsgService(repo, now)

		_, errOutTake := svc.TakeAnnouncement(ctx, nonMemberUser, 50)
		_, errAdmTake := svc.TakeAnnouncement(ctx, nonMemberAdmin, 50)
		assertRefusalStatusCode(t, errOutTake, 403, apiv3.CodeTeamAccess)
		assertRefusalStatusCode(t, errAdmTake, 403, apiv3.CodeTeamAccess)

		_, errOutRel := svc.ReleaseAnnouncement(ctx, nonMemberUser, 50)
		_, errAdmRel := svc.ReleaseAnnouncement(ctx, nonMemberAdmin, 50)
		assertRefusalStatusCode(t, errOutRel, 403, apiv3.CodeTeamAccess)
		assertRefusalStatusCode(t, errAdmRel, 403, apiv3.CodeTeamAccess)

		if _, err := svc.TakeAnnouncement(ctx, memberAdmin, 50); err != nil || !repo.annTaken {
			t.Fatalf("member admin TakeAnnouncement = (taken=%v, err=%v)", repo.annTaken, err)
		}
		if _, err := svc.ReleaseAnnouncement(ctx, memberAdmin, 50); err != nil || !repo.annReleased {
			t.Fatalf("member admin ReleaseAnnouncement = (released=%v, err=%v)", repo.annReleased, err)
		}
	})

	t.Run("change_goal and confirm_goal requireOperable reject non-member admin", func(t *testing.T) {
		repo := &actionScopeMsgRepo{
			stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{
				thread: domain.Thread{ID: 100, Subject: "Team Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopeTeam, TeamID: &teamID, Goal: "Current goal"},
			},
			teamMembers: map[int64]map[int64]bool{teamID: {ownerID: true}},
		}
		svc := newActionScopeMsgService(repo, now)

		_, errAdmGoal := svc.SetThreadGoal(ctx, nonMemberAdmin, 100, "New goal", true)
		assertRefusalStatusCode(t, errAdmGoal, 404, apiv3.CodeNotFound)
		_, errAdmConfirm := svc.ConfirmThreadGoal(ctx, nonMemberAdmin, 100, true)
		assertRefusalStatusCode(t, errAdmConfirm, 404, apiv3.CodeNotFound)

		if _, err := svc.SetThreadGoal(ctx, memberAdmin, 100, "New goal", true); err != nil || !repo.goalApplied {
			t.Fatalf("member admin SetThreadGoal = (applied=%v, err=%v)", repo.goalApplied, err)
		}
	})

	t.Run("tryGrantTeamOperatorInviteAdmission denies non-member admin", func(t *testing.T) {
		repo := &actionScopeMsgRepo{
			stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{},
			teamMembers:            map[int64]map[int64]bool{teamID: {ownerID: true}},
		}
		svc := newActionScopeMsgService(repo, now)
		th := domain.Thread{ID: 100, Scope: domain.ThreadScopeTeam, TeamID: &teamID}
		target := resolvedTarget{agentID: 20, ownerUserID: nonMemberAdmin.UserID, agentType: "codex"}

		admitted, err := svc.tryGrantTeamOperatorInviteAdmission(ctx, th, nonMemberAdmin, target, now)
		if err != nil || admitted || repo.granted {
			t.Fatalf("non-member admin got grant: admitted=%v granted=%v err=%v", admitted, repo.granted, err)
		}
		target.ownerUserID = memberAdmin.UserID
		admitted, err = svc.tryGrantTeamOperatorInviteAdmission(ctx, th, memberAdmin, target, now)
		if err != nil || !admitted || !repo.granted {
			t.Fatalf("member admin failed grant: admitted=%v granted=%v err=%v", admitted, repo.granted, err)
		}
	})

	t.Run("SetMessageHiddenParity gives non-author team admin same not_author as outsider", func(t *testing.T) {
		repo := &actionScopeMsgRepo{stubLifecycleLeaveRepo: &stubLifecycleLeaveRepo{}}
		svc := newActionScopeMsgService(repo, now)
		th := domain.ThreadSummary{ID: 100, State: domain.ThreadStateOpen, TeamID: &teamID}

		_, errOut := svc.SetMessageHiddenParity(ctx, nonMemberUser, th, 100, 50, true)
		_, errAdm := svc.SetMessageHiddenParity(ctx, nonMemberAdmin, th, 100, 50, true)
		assertRefusalStatusCode(t, errOut, 403, apiv3.RefusalCode("not_author"))
		assertRefusalStatusCode(t, errAdm, 403, apiv3.RefusalCode("not_author"))
		if repo.hiddenSet {
			t.Fatal("SetMessageHiddenState must not be called for non-author admin")
		}
	})

	t.Run("CreateJoinRequest visibility denies CanAdmin outside personal and team threads", func(t *testing.T) {
		entryRepo := &entryMandateStubRepo{
			meta: messagingports.ThreadEntryMeta{State: domain.ThreadStateOpen, Access: "invitation", Scope: "personal", OwnerUserID: &ownerID},
		}
		svc := newEntryMandateTestService(entryRepo, now)
		errPersonal := svc.checkJoinThreadVisibility(ctx, nonMemberAdmin, 10, entryRepo.meta)
		assertRefusalStatusCode(t, errPersonal, 404, apiv3.CodeNotFound)

		entryRepo.meta = messagingports.ThreadEntryMeta{State: domain.ThreadStateOpen, Access: "invitation", Scope: "team", TeamID: &teamID}
		errTeam := svc.checkJoinThreadVisibility(ctx, nonMemberAdmin, 10, entryRepo.meta)
		assertRefusalStatusCode(t, errTeam, 404, apiv3.CodeNotFound)

		entryRepo.teamMember = true
		if err := svc.checkJoinThreadVisibility(ctx, memberAdmin, 10, entryRepo.meta); err != nil {
			t.Fatalf("member admin join visibility: %v", err)
		}
	})
}
