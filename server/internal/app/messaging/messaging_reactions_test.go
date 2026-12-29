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
