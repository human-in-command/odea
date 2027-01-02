package messaging

import (
	"context"
	"fmt"
	"slices"
	"time"

	"odea/server/internal/domain"
)

func prepareTemplateInput(input CreateThreadInput) (CreateThreadInput, error) {
	if input.Template == "" {
		return prepareSeatInput(input)
	}
	if namesSeat(input.Participants) {
		return prepareSeatInput(input)
	}
	if refusal := domain.RefuseTemplateMix(input.WithoutMe, input.TeamID != nil && *input.TeamID > 0); refusal != nil {
		return input, refusal
	}
	if input.Access == "" {
		input.Access = domain.ThreadAccessInvitation
	}
	return input, nil
}

func (s *Service) readTemplateOpening(ctx context.Context, actor domain.Actor, creator resolvedActorIdentity, input CreateThreadInput, goal string, now time.Time) (domain.TemplateOpening, error) {
	if namesSeat(input.Participants) {
		return s.readSeatOpening(ctx, actor, creator, input, goal, now)
	}
	if input.Template == "" {
		return domain.TemplateOpening{Goal: goal}, nil
	}
	if creator.sessionID == nil {
		return domain.TemplateOpening{}, domain.RefuseTemplateWithoutSeat()
	}
	opener, found, err := s.stores.CrewTemplates.FindSeatedOpener(ctx, *creator.sessionID)
	if err != nil {
		return domain.TemplateOpening{}, err
	}
	if !found {
		return domain.TemplateOpening{}, domain.RefuseTemplateWithoutSeat()
	}
	var named []int64
	for _, raw := range input.Participants {
		target, err := s.resolveTargetInScope(ctx, actor, raw, 0, nil)
		if err != nil {
			return domain.TemplateOpening{}, err
		}
		if target.sessionID != nil {
			named = append(named, *target.sessionID)
		}
	}
	return opener.OpenFrom(domain.PlanThreadKey(input.Template), goal, named, now)
}

func withTemplateParticipants(input CreateThreadInput, opening domain.TemplateOpening) CreateThreadInput {
	input.Participants = slices.Clone(input.Participants)
	if opening.Addressed.CrewID != 0 {
		input.Participants, input.TeamID = nil, opening.TeamID
	}
	for _, entering := range opening.Entering {
		input.Participants = append(input.Participants, entering.Address)
	}
	return input
}

func (s *Service) installTemplate(ctx context.Context, thread domain.Thread, opening domain.TemplateOpening, last domain.Message, now time.Time) (domain.Message, error) {
	if opening.Origin.Key == "" {
		return last, nil
	}
	opening.Origin.ThreadID = thread.ID
	if err := s.stores.CrewTemplates.RecordCrewThread(ctx, opening.Origin); err != nil {
		return last, err
	}
	if opening.HasOwner && thread.OwnerUserID != nil {
		if err := s.stores.CrewTemplates.EnterOwnerAtOpening(ctx, thread.ID, *thread.OwnerUserID, now); err != nil {
			return last, err
		}
	}
	if err := s.stores.CrewTemplates.PinThreadDocuments(ctx, thread.ID, opening.Pins, now); err != nil {
		return last, err
	}
	origin := opening.Origin.Origin()
	origin.Constraint = string(domain.PlanThreadConstraintWakeups)
	for _, wakeup := range opening.Wakeups {
		wakeup.ThreadID = thread.ID
		posted, err := s.stores.Wakeups.CreateWakeup(ctx, wakeup)
		if err != nil {
			return last, err
		}
		if err := s.stores.CrewTemplates.RecordCrewWakeup(ctx, posted.ID, origin); err != nil {
			return last, err
		}
		if last, err = s.postTemplateWakeupLine(ctx, thread, posted, now); err != nil {
			return last, err
		}
	}
	return last, s.stores.ThreadWrites.UpdateThreadLastActivity(ctx, thread.ID, &last.ID, now)
}

func (s *Service) postTemplateWakeupLine(ctx context.Context, thread domain.Thread, posted domain.Wakeup, now time.Time) (domain.Message, error) {
	firstFire := posted.FirstFireAt.UTC().Format(time.RFC3339)
	event, eventData, err := domain.EncodeEventFields(domain.WakeEvent{
		Actor: domain.SystemEventActor(), Cadence: domain.WakeCadenceLabel(posted.IntervalSeconds, posted.Days), HasNumber: true,
		NextFireAt: firstFire, Number: posted.Number, Seats: posted.TargetSeats, Text: posted.Body, What: domain.WakeWhatSet,
	})
	if err != nil {
		return domain.Message{}, fmt.Errorf("encode wake-up %d of thread %d: %w", posted.Number, thread.ID, err)
	}
	return s.stores.MessageWrites.CreateMessage(ctx, domain.Message{
		ThreadID: thread.ID, OwnerUserID: thread.OwnerUserID, TeamID: thread.TeamID, Kind: domain.MessageKindSystem,
		Content: wakeupSetContent(thread, posted, ""), Event: event, EventData: eventData, CreatedAt: now,
	})
}
