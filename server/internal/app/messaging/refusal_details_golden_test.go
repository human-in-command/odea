package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/server/internal/testgolden"
)

type goldenConduct struct {
	messagingports.GovernanceConductRepository
	open   []domain.OpenHumanQuestion
	recent []domain.ConductRecentMessage
}

func (r goldenConduct) ListOpenHumanQuestions(context.Context, int64, []int64) ([]domain.OpenHumanQuestion, error) {
	return r.open, nil
}

func (r goldenConduct) ListRecentMessagesForConduct(context.Context, int64, int) ([]domain.ConductRecentMessage, error) {
	return r.recent, nil
}

type goldenMessageReads struct {
	messagingports.MessageReadRepository
	message domain.Message
}

func (r goldenMessageReads) GetMessage(context.Context, int64) (domain.Message, error) {
	return r.message, nil
}

type goldenReceipts struct {
	messagingports.ReceiptRepository
}

func (goldenReceipts) GetSessionLiveness(context.Context, int64) (domain.SessionLiveness, error) {
	return domain.SessionLiveness{WakeMode: "pull"}, nil
}

type goldenDelivery struct {
	messagingports.MessageDeliveryRepository
}

func (goldenDelivery) ListUnreceivedMessages(context.Context, int64, int64, time.Time, int64, int64, int64, int) ([]domain.UnreceivedMessage, int, error) {
	return []domain.UnreceivedMessage{{ID: 40, Kind: domain.MessageKindMessage, Content: "hello", AuthorName: "lead", AuthorType: "human"}}, 3, nil
}

type goldenThreadWrites struct {
	messagingports.ThreadWriteRepository
}

func (goldenThreadWrites) LockThread(context.Context, int64) error { return nil }

type goldenThreadQueries struct {
	messagingports.ThreadQueryRepository
}

func (goldenThreadQueries) GetThread(context.Context, int64) (domain.Thread, error) {
	team := int64(3)
	return domain.Thread{ID: 9, Scope: domain.ThreadScopeTeam, TeamID: &team, TeamVisibility: "participants"}, nil
}

// A participant of a team thread who is not a member of its team.
type goldenGrants struct {
	messagingports.ThreadGrantRepository
}

func (goldenGrants) UserIsHumanParticipantInThread(context.Context, int64, int64) (bool, error) {
	return true, nil
}

type goldenTeams struct {
	messagingports.TeamMembershipRepository
}

func (goldenTeams) IsTeamMember(context.Context, int64, int64) (bool, error) { return false, nil }

// The details of the refusals a writer meets are part of the wire.
func TestRefusalDetailsGolden(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	th := domain.Thread{ID: 9}
	sessionID := int64(5)
	author := resolvedActorIdentity{agentID: 4, sessionID: &sessionID}
	session := domain.Actor{Kind: domain.ActorSession, SessionID: sessionID, UserID: 1}

	got := map[string]*domain.Refusal{}
	keep := func(name string, err error) {
		t.Helper()
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) {
			t.Fatalf("%s: %v is not a refusal", name, err)
		}
		got[name] = refusal
	}

	open := &Service{stores: Stores{Conduct: goldenConduct{open: []domain.OpenHumanQuestion{{ID: 31, AuthorHandle: "dev@m", CreatedAt: now, Excerpt: "which <one>?"}}}}}
	keep("question_already_open", open.validatePostQuestionPreflights(ctx, session, th, PostMessageInput{Question: true}, []int64{2}))
	keep("self_contained", open.validatePostSelfContainedQuestion(PostMessageInput{Question: true}, th))
	withdrawn := &Service{stores: Stores{MessageReads: goldenMessageReads{message: domain.Message{ThreadID: 9, Kind: domain.MessageKindRequest, WithdrawnAt: &now}}}}
	keep("already_withdrawn", withdrawn.validatePostReplacedQuestions(ctx, th, PostMessageInput{Replaces: []int64{31}}))

	expired := &Service{stores: Stores{MessageReads: goldenMessageReads{message: domain.Message{ThreadID: 9, Kind: domain.MessageKindRequest, WithdrawnAt: &now, ExpiredAt: &now}}}}
	keep("already_expired", expired.validatePostReplacedQuestions(ctx, th, PostMessageInput{Replaces: []int64{31}}))

	recent := make([]domain.ConductRecentMessage, 3)
	for i := range recent {
		recent[i] = domain.ConductRecentMessage{AuthorAgent: &author.agentID, AuthorSession: &sessionID, Kind: domain.MessageKindMessage, CreatedAt: now}
	}
	journal := &Service{stores: Stores{Conduct: goldenConduct{recent: recent}}}
	journal.conduct.JournalRefuseAt = 2
	_, _, err := journal.evaluatePostConduct(ctx, session, th, author, domain.MessageKindMessage, false, PostMessageInput{}, nil, "", "text", "", now)
	keep("journal", err)

	blind := &Service{stores: Stores{Receipts: goldenReceipts{}, MessageDelivery: goldenDelivery{}}}
	_, _, err = blind.checkPostBlindWrite(ctx, session, th, author, nil, 0, now)
	keep("not_received", err)

	goal := &Service{stores: Stores{ThreadWrites: goldenThreadWrites{}, ThreadQueries: goldenThreadQueries{}, ThreadGrants: goldenGrants{}, TeamMembership: goldenTeams{}}}
	_, err = goal.lockAuthorizedThreadForGoal(ctx, domain.Actor{Kind: domain.ActorOperator, UserID: 2}, 9, true)
	keep("thread_not_operable", err)

	testgolden.Assert(t, "refusal_details", got)
}
