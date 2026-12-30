package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type stubReactionRepo struct {
	messagingports.ParticipantReadRepository
	messagingports.MessageReadRepository
	messagingports.ReactionRepository
	messagingports.GovernanceConductRepository
	messagingports.AgentIdentityRepository

	thread       domain.Thread
	participants []domain.ThreadParticipant
	message      domain.Message
	reactions    []domain.Reaction
	breadcrumbs  []domain.Breadcrumb
	chains       map[int64][]domain.SessionChainLink
	humanUser    domain.User
	humanAgent   domain.Agent
}

func (r *stubReactionRepo) GetThread(context.Context, int64) (domain.Thread, error) {
	return r.thread, nil
}

func (r *stubReactionRepo) ListParticipants(context.Context, int64) ([]domain.ThreadParticipant, error) {
	return r.participants, nil
}

func (r *stubReactionRepo) FindParticipant(_ context.Context, threadID, agentID int64, sessionID *int64) (domain.ThreadParticipant, bool, error) {
	for _, p := range r.participants {
		if p.ThreadID == threadID && p.AgentID == agentID && ((p.SessionID == nil && sessionID == nil) || (p.SessionID != nil && sessionID != nil && *p.SessionID == *sessionID)) {
			return p, true, nil
		}
	}
	return domain.ThreadParticipant{}, false, nil
}

func (r *stubReactionRepo) GetMessage(context.Context, int64) (domain.Message, error) {
	return r.message, nil
}

func (r *stubReactionRepo) AddReaction(_ context.Context, reaction domain.Reaction) (domain.Reaction, bool, error) {
	for _, existing := range r.reactions {
		if existing.MessageID == reaction.MessageID && existing.AgentID == reaction.AgentID && existing.Emoji == reaction.Emoji {
			return existing, false, nil
		}
	}
	reaction.ID = int64(len(r.reactions) + 1)
	r.reactions = append(r.reactions, reaction)
	return reaction, true, nil
}

func (r *stubReactionRepo) RemoveReaction(_ context.Context, messageID int64, userID *int64, sessionID *int64, emoji string) (bool, error) {
	for i, reaction := range r.reactions {
		if reaction.MessageID != messageID || reaction.Emoji != emoji {
			continue
		}
		sameUser := userID != nil && reaction.UserID != nil && *userID == *reaction.UserID
		sameSess := sessionID != nil && reaction.SessionID != nil && *sessionID == *reaction.SessionID
		if sameUser || sameSess {
			r.reactions = append(r.reactions[:i], r.reactions[i+1:]...)
			return true, nil
		}
	}
	return false, nil
}

func (r *stubReactionRepo) ListReactionsByMessages(_ context.Context, messageIDs []int64) (map[int64][]domain.Reaction, error) {
	out := make(map[int64][]domain.Reaction, len(messageIDs))
	for _, reaction := range r.reactions {
		out[reaction.MessageID] = append(out[reaction.MessageID], reaction)
	}
	return out, nil
}

func (r *stubReactionRepo) CreateBreadcrumb(_ context.Context, b domain.Breadcrumb) (domain.Breadcrumb, error) {
	b.ID = int64(len(r.breadcrumbs) + 1)
	r.breadcrumbs = append(r.breadcrumbs, b)
	return b, nil
}

func (r *stubReactionRepo) DoneSessionChain(_ context.Context, sessionID int64) ([]domain.SessionChainLink, error) {
	return r.chains[sessionID], nil
}

func (r *stubReactionRepo) GetUserByID(context.Context, int64) (domain.User, error) {
	return r.humanUser, nil
}

func (r *stubReactionRepo) GetUserByLogin(context.Context, string) (domain.User, error) {
	return r.humanUser, nil
}

func (r *stubReactionRepo) EnsureHumanAgent(context.Context, domain.User, time.Time) (domain.Agent, error) {
	return r.humanAgent, nil
}

type stubReactionBus struct {
	ports.EventBus
	events []ports.Event
}

func (b *stubReactionBus) Publish(_ context.Context, _ string, ev ports.Event) error {
	b.events = append(b.events, ev)
	return nil
}

func TestAddAndRemoveReactionBreadcrumbsByActorKind(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 29, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	authorAgentID := int64(11)
	authorSessID := int64(101)
	reactorAgentID := int64(12)
	reactorSessID := int64(102)
	humanAgentID := int64(13)

	repo := &stubReactionRepo{
		thread: domain.Thread{
			ID: 55, Subject: "Work", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
			OwnerUserID: &ownerID, CreatedBy: authorAgentID,
		},
		participants: []domain.ThreadParticipant{
			{ID: 1, ThreadID: 55, AgentID: authorAgentID, SessionID: &authorSessID, OwnerUserID: ownerID, AgentName: "author", MachineName: "m", AgentType: "gemini"},
			{ID: 2, ThreadID: 55, AgentID: reactorAgentID, SessionID: &reactorSessID, OwnerUserID: ownerID, AgentName: "reactor", MachineName: "m", AgentType: "claude"},
		},
		message: domain.Message{
			ID: 201, ThreadID: 55, Kind: domain.MessageKindMessage,
			AuthorAgent: &authorAgentID, AuthorSession: &authorSessID, Content: "Ready for review",
		},
		humanUser:  domain.User{ID: ownerID, Login: "owner", State: "active"},
		humanAgent: domain.Agent{ID: humanAgentID, Name: "owner", AgentType: "human"},
	}
	bus := &stubReactionBus{}
	svc := NewService(stubInlineTx{}, Stores{
		ThreadQueries:    &stubLifecycleLeaveRepo{thread: repo.thread, participants: repo.participants},
		ParticipantReads: repo,
		MessageReads:     repo,
		Reactions:        repo,
		Conduct:          repo,
		AgentIdentity:    repo,
	}, repo, bus, stubFixedClock{now: now})

	authorActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: authorAgentID, SessionID: authorSessID, AgentName: "author", MachineName: "m", AgentType: "gemini"}
	agentActor := domain.Actor{Kind: domain.ActorSession, UserID: ownerID, AgentID: reactorAgentID, SessionID: reactorSessID, AgentName: "reactor", MachineName: "m", AgentType: "claude"}
	humanActor := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "owner"}

	resAgent, err := svc.AddReaction(context.Background(), agentActor, ReactionInput{ThreadID: 55, MessageID: 201, Emoji: "👀"})
	if err != nil {
		t.Fatalf("agent AddReaction: %v", err)
	}
	if !resAgent.Changed || len(resAgent.Groups) != 1 || resAgent.Groups[0].Emoji != "👀" {
		t.Fatalf("unexpected agent reaction result: %+v", resAgent)
	}
	if len(repo.breadcrumbs) != 0 {
		t.Fatalf("expected 0 breadcrumbs for agent reaction, got %d: %+v", len(repo.breadcrumbs), repo.breadcrumbs)
	}
	if len(bus.events) == 0 || bus.events[0].Channel != "thread_55" || bus.events[0].Type != string(domain.LiveTypeReactionChanged) {
		t.Fatalf("expected LiveReactionChanged event on thread_55, got %+v", bus.events)
	}

	resHuman, err := svc.AddReaction(context.Background(), humanActor, ReactionInput{ThreadID: 55, MessageID: 201, Emoji: "👍"})
	if err != nil {
		t.Fatalf("human AddReaction: %v", err)
	}
	if !resHuman.Changed || len(resHuman.Groups) != 2 {
		t.Fatalf("unexpected human reaction result: %+v", resHuman)
	}
	if len(repo.breadcrumbs) != 1 {
		t.Fatalf("expected 1 breadcrumb for human reaction, got %d", len(repo.breadcrumbs))
	}
	crumb := repo.breadcrumbs[0]
	if crumb.Kind != domain.BreadcrumbKindReaction || crumb.ToAgent != authorAgentID || crumb.ToSession == nil || *crumb.ToSession != authorSessID {
		t.Fatalf("unexpected reaction breadcrumb: %+v", crumb)
	}

	_, err = svc.AddReaction(context.Background(), authorActor, ReactionInput{ThreadID: 55, MessageID: 201, Emoji: "🙏"})
	var ref *domain.Refusal
	if !errors.As(err, &ref) || ref.Status != 409 || ref.Code != apiv3.CodeOwnMessage {
		t.Fatalf("expected 409 own_message on self-reaction, got %v", err)
	}

	resRemove, err := svc.RemoveReaction(context.Background(), agentActor, ReactionInput{ThreadID: 55, MessageID: 201, Emoji: "👀"})
	if err != nil {
		t.Fatalf("agent RemoveReaction: %v", err)
	}
	if !resRemove.Changed || len(resRemove.Groups) != 1 || resRemove.Groups[0].Emoji != "👍" {
		t.Fatalf("unexpected RemoveReaction result: %+v", resRemove)
	}
	if len(repo.breadcrumbs) != 1 {
		t.Fatalf("expected breadcrumbs to stay at 1 after removal, got %d", len(repo.breadcrumbs))
	}
}

func TestReactionBreadcrumbFollowsHandoffChain(t *testing.T) {
	t.Parallel()
	const (
		authorAgentID    = int64(11)
		successorAgentID = int64(12)
		authorSessID     = int64(101)
	)
	ptr := func(v int64) *int64 { return &v }
	cases := []struct {
		name        string
		authorSess  *int64
		chain       []domain.SessionChainLink
		wantAgent   int64
		wantSession *int64
	}{
		{
			name:        "live author session",
			authorSess:  ptr(authorSessID),
			chain:       []domain.SessionChainLink{{SessionID: 101, AgentID: 11, Alive: true}},
			wantAgent:   11,
			wantSession: ptr(101),
		},
		{
			name:       "one handoff, same agent",
			authorSess: ptr(authorSessID),
			chain: []domain.SessionChainLink{
				{SessionID: 101, AgentID: 11, Alive: false},
				{SessionID: 102, AgentID: 11, Alive: true},
			},
			wantAgent:   11,
			wantSession: ptr(102),
		},
		{
			name:       "several handoffs, same agent",
			authorSess: ptr(authorSessID),
			chain: []domain.SessionChainLink{
				{SessionID: 101, AgentID: 11, Alive: false},
				{SessionID: 102, AgentID: 11, Alive: false},
				{SessionID: 103, AgentID: 11, Alive: true},
			},
			wantAgent:   11,
			wantSession: ptr(103),
		},
		{
			name:       "handoff to another agent",
			authorSess: ptr(authorSessID),
			chain: []domain.SessionChainLink{
				{SessionID: 101, AgentID: 11, Alive: false},
				{SessionID: 201, AgentID: successorAgentID, Alive: true},
			},
			wantAgent:   successorAgentID,
			wantSession: ptr(201),
		},
		{
			name:       "chain fully ended keeps the author session",
			authorSess: ptr(authorSessID),
			chain: []domain.SessionChainLink{
				{SessionID: 101, AgentID: 11, Alive: false},
				{SessionID: 102, AgentID: 11, Alive: false},
			},
			wantAgent:   11,
			wantSession: ptr(101),
		},
		{
			name:        "no author session addresses the agent",
			authorSess:  nil,
			wantAgent:   11,
			wantSession: nil,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			crumbs := reactionBreadcrumbsAfterHandoff(t, authorAgentID, tc.authorSess, tc.chain)
			if len(crumbs) != 1 {
				t.Fatalf("expected 1 reaction breadcrumb, got %d", len(crumbs))
			}
			got := crumbs[0]
			if got.ToAgent != tc.wantAgent {
				t.Fatalf("ToAgent = %d, want %d", got.ToAgent, tc.wantAgent)
			}
			switch {
			case tc.wantSession == nil && got.ToSession != nil:
				t.Fatalf("ToSession = %d, want none", *got.ToSession)
			case tc.wantSession != nil && (got.ToSession == nil || *got.ToSession != *tc.wantSession):
				t.Fatalf("ToSession = %v, want %d", got.ToSession, *tc.wantSession)
			}
		})
	}
}

func reactionBreadcrumbsAfterHandoff(t *testing.T, authorAgentID int64, authorSess *int64, chain []domain.SessionChainLink) []domain.Breadcrumb {
	t.Helper()
	now := time.Date(2026, 12, 30, 10, 0, 0, 0, time.UTC)
	ownerID := int64(7)
	humanAgentID := int64(13)
	msg := domain.Message{
		ID: 301, ThreadID: 56, Kind: domain.MessageKindMessage,
		AuthorAgent: &authorAgentID, AuthorSession: authorSess, Content: "Handoff check",
	}
	var chains map[int64][]domain.SessionChainLink
	if authorSess != nil {
		chains = map[int64][]domain.SessionChainLink{*authorSess: chain}
	}
	repo := &stubReactionRepo{
		thread: domain.Thread{
			ID: 56, Subject: "Handoff", State: domain.ThreadStateOpen, Scope: domain.ThreadScopePersonal,
			OwnerUserID: &ownerID, CreatedBy: authorAgentID,
		},
		participants: []domain.ThreadParticipant{
			{ID: 1, ThreadID: 56, AgentID: authorAgentID, OwnerUserID: ownerID, AgentName: "author", MachineName: "m", AgentType: "gemini"},
		},
		message:    msg,
		chains:     chains,
		humanUser:  domain.User{ID: ownerID, Login: "owner", State: "active"},
		humanAgent: domain.Agent{ID: humanAgentID, Name: "owner", AgentType: "human"},
	}
	svc := NewService(stubInlineTx{}, Stores{
		ThreadQueries:    &stubLifecycleLeaveRepo{thread: repo.thread, participants: repo.participants},
		ParticipantReads: repo,
		MessageReads:     repo,
		Reactions:        repo,
		Conduct:          repo,
		AgentIdentity:    repo,
	}, repo, &stubReactionBus{}, stubFixedClock{now: now})
	humanActor := domain.Actor{Kind: domain.ActorOperator, UserID: ownerID, UserLogin: "owner"}
	if _, err := svc.AddReaction(context.Background(), humanActor, ReactionInput{ThreadID: 56, MessageID: 301, Emoji: "🚀"}); err != nil {
		t.Fatalf("human AddReaction: %v", err)
	}
	return repo.breadcrumbs
}
