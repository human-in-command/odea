package messaging

import (
	"context"
	"fmt"
	"strings"
	"time"

	"odea/server/internal/domain"
	messagingports "odea/server/internal/ports/messaging"
	"odea/shared/apiv3"
)

const statusUnprocessableEntity = 422

// CreateDecisionParityInput carries validated decision fields for CreateDecisionParity.
type CreateDecisionParityInput struct {
	ThreadID       int64
	Text           string
	SaidByHuman    bool
	SaidBy         string
	MessageID      *int64
	ActorAgentID   int64
	ActorSessionID *int64
}

// CreateDecisionParityResult holds the created decision ID, timestamp, and resolved speaker.
type CreateDecisionParityResult struct {
	ID          int64
	CreatedAt   time.Time
	SaidByHuman bool
	Speaker     *messagingports.DecisionHumanSpeaker
}

type threadParticipantsForDecision struct {
	humans       []messagingports.DecisionHumanSpeaker
	otherHandles map[string]struct{}
}

func (p threadParticipantsForDecision) humanHandles() []string {
	handles := make([]string, 0, len(p.humans))
	for _, h := range p.humans {
		handles = append(handles, h.Handle)
	}
	return handles
}

// CreateDecisionParity checks thread state, optional human speaker attribution,
// optional message readability, and inserts a decision row.
func (s *Service) CreateDecisionParity(
	ctx context.Context,
	actor domain.Actor,
	th domain.ThreadSummary,
	in CreateDecisionParityInput,
) (CreateDecisionParityResult, error) {
	if err := CheckDecisionThreadState(th, in.ThreadID); err != nil {
		return CreateDecisionParityResult{}, err
	}
	rawSaidBy := strings.TrimSpace(in.SaidBy)
	saidByHuman := in.SaidByHuman || rawSaidBy != ""
	var speaker *messagingports.DecisionHumanSpeaker
	if saidByHuman {
		var err error
		speaker, err = s.resolveDecisionSpeaker(ctx, actor, in.ThreadID, in.ActorAgentID, in.ActorSessionID, rawSaidBy)
		if err != nil {
			return CreateDecisionParityResult{}, err
		}
	}
	// An automatic answer is not the person speaking: a decision that cites
	// one is never recorded as said by them.
	if in.MessageID != nil {
		cited, err := s.checkDecisionMessage(ctx, actor, in.ThreadID, *in.MessageID)
		if err != nil {
			return CreateDecisionParityResult{}, err
		}
		if cited.Automatic {
			saidByHuman, speaker = false, nil
		}
	}
	var saidByAgent *int64
	if speaker != nil {
		saidByAgent = &speaker.ID
	}
	now := s.clock.Now().UTC()
	decID, err := s.stores.Decisions.InsertDecisionRecord(ctx, messagingports.CreateDecisionRecordParams{
		ThreadID:    in.ThreadID,
		Text:        in.Text,
		SaidByHuman: saidByHuman,
		AuthorAgent: in.ActorAgentID,
		SessionID:   in.ActorSessionID,
		MessageID:   in.MessageID,
		SaidByAgent: saidByAgent,
		CreatedAt:   now,
	})
	if err != nil {
		return CreateDecisionParityResult{}, err
	}
	return CreateDecisionParityResult{
		ID:          decID,
		CreatedAt:   now,
		SaidByHuman: saidByHuman,
		Speaker:     speaker,
	}, nil
}

// CheckDecisionThreadState refuses creating decisions in archived or closed threads.
func CheckDecisionThreadState(th domain.ThreadSummary, threadID int64) error {
	if th.State == domain.ThreadStateArchived {
		return domain.Conflict(
			apiv3.CodeThreadArchived,
			fmt.Sprintf("Thread %d is archived: it is read only.", threadID),
			fmt.Sprintf("Open a new thread that refers to it (refers_to: %d).", threadID),
		)
	}
	if th.State == domain.ThreadStateClosed {
		return domain.Conflict(
			apiv3.CodeThreadClosed,
			fmt.Sprintf("Thread %d is closed.", threadID),
			"Reopen the thread before recording new decisions.",
		)
	}
	return nil
}

func (s *Service) checkDecisionMessage(ctx context.Context, actor domain.Actor, threadID, messageID int64) (domain.CitedMessage, error) {
	unreadable := domain.NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("Message %d is not a message of thread %d that you can read.", messageID, threadID),
		"Omit `message_id`, or provide a readable message from this thread.",
	)
	if messageID <= 0 {
		return domain.CitedMessage{}, unreadable
	}
	cited, err := s.stores.Decisions.GetCitedMessage(ctx, messageID)
	if err != nil || cited.ThreadID != threadID {
		return domain.CitedMessage{}, unreadable
	}
	if actor.Kind == domain.ActorSession && actor.AgentID > 0 {
		readsFrom, _ := s.stores.Decisions.GetParticipantReadsFrom(ctx, threadID, actor.AgentID, sessionIDPtr(actor.SessionID))
		if messageID < readsFrom {
			return domain.CitedMessage{}, unreadable
		}
	}
	return cited, nil
}

func sessionIDPtr(id int64) *int64 {
	if id <= 0 {
		return nil
	}
	v := id
	return &v
}

func (s *Service) resolveDecisionSpeaker(
	ctx context.Context,
	actor domain.Actor,
	threadID, actorAgentID int64,
	actorSessionID *int64,
	rawSaidBy string,
) (*messagingports.DecisionHumanSpeaker, error) {
	info, err := s.stores.Decisions.GetThreadMandateSpeakerInfo(ctx, threadID)
	if err != nil {
		return nil, err
	}
	if actor.Kind != domain.ActorOperator && !actor.CanAdmin() {
		isHolder := info.MandateHolder != nil && *info.MandateHolder == actorAgentID &&
			(info.MandateSession == nil || (actorSessionID != nil && *info.MandateSession == *actorSessionID))
		if !isHolder {
			return nil, domain.Forbidden(
				apiv3.CodeNotMandateHolder,
				fmt.Sprintf("Only the mandate holder of thread %d records what the human said.", threadID),
				"Record the decision without said_by_human, or take the mandate first.",
			).WithDetail("thread_id", threadID)
		}
	}
	participants, err := s.listParticipantsForDecision(ctx, threadID)
	if err != nil {
		return nil, err
	}
	if rawSaidBy != "" {
		return namedDecisionSpeaker(participants, rawSaidBy, threadID)
	}
	return s.impliedDecisionSpeaker(ctx, participants, info.OwnerUserID, threadID)
}

func (s *Service) listParticipantsForDecision(ctx context.Context, threadID int64) (threadParticipantsForDecision, error) {
	out := threadParticipantsForDecision{otherHandles: make(map[string]struct{})}
	rows, err := s.stores.Decisions.ListParticipantsForDecision(ctx, threadID)
	if err != nil {
		return out, err
	}
	for _, row := range rows {
		if domain.IsHumanAgentType(row.AgentType) {
			out.humans = append(out.humans, messagingports.DecisionHumanSpeaker{
				ID:     row.AgentID,
				Name:   row.AgentName,
				Handle: domain.FormatHumanHandle(strings.ToLower(row.AgentName)),
			})
			continue
		}
		h := strings.ToLower(row.AgentName)
		if row.MachineName != "" {
			h += "@" + strings.ToLower(row.MachineName)
		} else {
			h += "@" + domain.HumanAddressSuffix
		}
		out.otherHandles[h] = struct{}{}
		out.otherHandles[domain.FormatHumanHandle(strings.ToLower(row.AgentName))] = struct{}{}
	}
	return out, nil
}

func namedDecisionSpeaker(p threadParticipantsForDecision, rawSaidBy string, threadID int64) (*messagingports.DecisionHumanSpeaker, error) {
	wanted := strings.ToLower(strings.TrimSpace(rawSaidBy))
	if !strings.Contains(wanted, "@") {
		wanted = domain.FormatHumanHandle(wanted)
	}
	for i := range p.humans {
		if p.humans[i].Handle == wanted {
			h := p.humans[i]
			return &h, nil
		}
	}
	if _, isNonHuman := p.otherHandles[wanted]; isNonHuman {
		return nil, domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("`%s` is not a human: \"said_by\" names a human participant of the thread.", rawSaidBy),
			"Name a human participant of the thread (`name@odea`), or omit `said_by`.",
			apiv3.FieldProblem{Name: "said_by", Problem: "not a human"},
		)
	}
	return nil, domain.NewRefusal(
		statusUnprocessableEntity,
		apiv3.CodeHumanNotParticipant,
		fmt.Sprintf("`%s` is not a human participant of thread %d.", rawSaidBy, threadID),
		"Name a human participant of the thread, or invite them first.",
	).WithDetail("thread_id", threadID).WithDetail("humans", p.humanHandles())
}

func (s *Service) impliedDecisionSpeaker(ctx context.Context, p threadParticipantsForDecision, ownerUserID *int64, threadID int64) (*messagingports.DecisionHumanSpeaker, error) {
	switch {
	case len(p.humans) == 1:
		h := p.humans[0]
		return &h, nil
	case len(p.humans) > 1:
		handles := p.humanHandles()
		return nil, domain.NewRefusal(
			statusUnprocessableEntity,
			apiv3.CodeHumanRequired,
			fmt.Sprintf("Thread %d has several humans (%s): which one said this decision cannot be guessed.", threadID, strings.Join(handles, ", ")),
			"Name them explicitly via `said_by` (`name@odea`).",
		).WithDetail("thread_id", threadID).WithDetail("humans", handles)
	}
	if ownerUserID != nil && *ownerUserID > 0 {
		if owners, err := s.stores.Decisions.ListOwnerHumanSpeakers(ctx, *ownerUserID); err == nil && len(owners) == 1 {
			return &owners[0], nil
		}
	}
	return nil, domain.NewRefusal(
		statusUnprocessableEntity,
		apiv3.CodeHumanRequired,
		fmt.Sprintf("Cannot identify which human said this decision in thread %d.", threadID),
		"Invite a human participant or specify `said_by` (`name@odea`).",
	).WithDetail("thread_id", threadID).WithDetail("humans", []string{})
}
