package messaging

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func questionExpiresAt(timing domain.QuestionTiming, now time.Time) *time.Time {
	if !timing.Timed {
		return nil
	}
	expiresAt := now.Add(timing.ExpiresIn)
	return &expiresAt
}

func (s *Service) preparePostQuestionTiming(txCtx context.Context, actor domain.Actor, th domain.Thread, author resolvedActorIdentity, in PostMessageInput, humanRecipientIDs []int64, now time.Time) (domain.QuestionTiming, error) {
	timing, err := domain.ValidateQuestionTiming(in.Urgency, in.ExpiresIn, in.Question, len(humanRecipientIDs) > 0)
	if err != nil {
		return domain.QuestionTiming{}, err
	}
	if actor.Kind != domain.ActorSession || author.sessionID == nil || s.stores.QuestionTiming == nil || len(humanRecipientIDs) == 0 {
		return timing, nil
	}
	if !timing.Timed && timing.Urgency != apiv3.QuestionUrgencyBlocking {
		return timing, nil
	}
	counts, err := s.stores.QuestionTiming.CountOpenQuestionTiming(txCtx, th.ID, *author.sessionID, now, now.Add(-domain.QuestionTimedBudgetWindow), in.Replaces)
	if err != nil {
		return domain.QuestionTiming{}, err
	}
	if err := domain.EvaluateQuestionUrgency(timing, counts); err != nil {
		return domain.QuestionTiming{}, err
	}
	return timing, nil
}

func (s *Service) validatePostSelfContainedQuestion(input PostMessageInput, thread domain.Thread) error {
	if input.Question && !input.Confirm {
		whatToDo := `Are you sure your question is fully self-contained (problem, context, impact of each option, or exact text to validate included — without "see above")? ` +
			`If yes, re-run with --confirm (request.confirm: true). Otherwise, rewrite it so it stands on its own, then pass --confirm.`
		if input.ExpiresIn != "" {
			whatToDo += " The question expires: say in it which fallback you take if no answer comes."
		}
		return domain.Conflict(
			apiv3.CodeSelfContainedConfirmReq,
			`Heads-up: the user may not currently be looking at the discussion thread — your question lands alone in "For You" (without your previous messages).`,
			whatToDo,
		).WithDetail("thread_id", thread.ID)
	}
	return nil
}

func (s *Service) observeWakeIfNeeded(ctx context.Context, th domain.Thread, actor domain.Actor, isReq bool, in PostMessageInput, recipients []resolvedTarget) error {
	if !isReq || in.Announcement {
		return nil
	}
	return s.observeTowards(ctx, domain.AskGesture(domain.StructureGestureWake, th.ID, actor), recipients...)
}

func (s *Service) observeEnterThreadIfNeeded(ctx context.Context, th domain.Thread, actor domain.Actor, in PostMessageInput, part *domain.ThreadParticipant) error {
	if !in.AuthorParticipant || part != nil {
		return nil
	}
	return s.observeGesture(ctx, domain.AskGesture(domain.StructureGestureEnterThread, th.ID, actor))
}

// Must run before the message audience is computed. An existing participation is kept as is.
func (s *Service) addPostAuthorParticipant(txCtx context.Context, actor domain.Actor, thread domain.Thread, author resolvedActorIdentity, present *domain.ThreadParticipant, add bool, now time.Time) error {
	if !add {
		return nil
	}
	if _, superseded, err := s.supersededThreadParticipant(txCtx, actor, thread.ID, present); err != nil || superseded {
		return err
	}
	_, _, err := s.stores.ParticipantWrites.AddParticipant(txCtx, domain.ThreadParticipant{
		ThreadID:  thread.ID,
		AgentID:   author.agentID,
		Role:      "member",
		JoinedAt:  now,
		ReadsFrom: 0,
	})
	return err
}
