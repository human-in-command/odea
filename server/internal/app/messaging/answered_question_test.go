package messaging

import (
	"context"
	"errors"
	"testing"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

type answeredRequestStore struct {
	messagingports.RequestRepository
}

func (answeredRequestStore) WithdrawRequest(context.Context, int64, int64, string, time.Time) (domain.Message, error) {
	return domain.Message{}, domain.ErrAlreadyAnswered
}

func TestAnsweredQuestionCannotBeReplaced(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 12, 30, 9, 0, 0, 0, time.UTC)
	th := domain.Thread{ID: 9}
	author := int64(4)
	answered := domain.Message{ThreadID: 9, Kind: domain.MessageKindRequest, AuthorAgent: &author, AnsweredAt: &now}
	actor := domain.Actor{Kind: domain.ActorSession}
	identity := resolvedActorIdentity{agentID: author}

	refusalOf := func(name string, err error) *domain.Refusal {
		t.Helper()
		var refusal *domain.Refusal
		if !errors.As(err, &refusal) {
			t.Fatalf("%s: %v is not a refusal", name, err)
		}
		return refusal
	}

	validate := &Service{stores: Stores{MessageReads: goldenMessageReads{message: answered}}}
	got := refusalOf("validate", validate.validatePostReplacedQuestions(ctx, th, PostMessageInput{Replaces: []int64{31}}))
	if got.Code != apiv3.CodeAlreadyResolved {
		t.Fatalf("replacing an answered question: code %q, want %q", got.Code, apiv3.CodeAlreadyResolved)
	}

	race := &Service{stores: Stores{MessageReads: goldenMessageReads{message: domain.Message{ThreadID: 9, Kind: domain.MessageKindRequest, AuthorAgent: &author}}, Requests: answeredRequestStore{}}}
	got = refusalOf("apply", race.applyPostMessageReplaces(ctx, actor, th, identity, 50, PostMessageInput{Replaces: []int64{31}}, now))
	if got.Code != apiv3.CodeAlreadyResolved {
		t.Fatalf("answered between check and write: code %q, want %q", got.Code, apiv3.CodeAlreadyResolved)
	}
}
