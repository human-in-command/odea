package structures

import (
	"cmp"
	"context"
	"errors"

	"odea/server/internal/domain"
)

func (s *Service) FillCrew(ctx context.Context, actor domain.Actor, crewID int64) (StructureView, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return StructureView{}, refusal
	}
	if refusal := domain.CheckSeatFilledByOwner(actor); refusal != nil {
		return StructureView{}, refusal
	}
	if s.fillSources == nil || s.launcher == nil {
		return StructureView{}, domain.Unavailable(errors.New("crew fill is not configured"))
	}
	crew, err := s.crews.GetCrewAtWork(ctx, editor.OwnerUserID, crewID)
	if err != nil {
		return StructureView{}, err
	}
	waitingRemoval := false
	if s.waiting != nil {
		waiting, err := s.waiting.GetWaitingChange(ctx, crewID)
		if err != nil {
			return StructureView{}, err
		}
		waitingRemoval = waiting != nil && waiting.Gesture == domain.CrewChangeRemove
	}
	if refusal := domain.CheckCrewFill(crew.IsPaused(), waitingRemoval); refusal != nil {
		return StructureView{}, refusal
	}
	fill, err := s.fillCrewSeats(ctx, editor.OwnerUserID, crewID)
	if err != nil {
		return StructureView{}, err
	}
	shown, err := s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: crew.StructureID}, nil)
	shown.Fill = fill
	return shown, err
}

func (s *Service) fillCrewSeats(ctx context.Context, ownerUserID, crewID int64) (*domain.CrewFillResult, error) {
	work, isWorking, err := s.works.ReadCrewWork(ctx, crewID, domain.AskedGesture{})
	if err != nil {
		return nil, err
	}
	if !isWorking {
		return nil, domain.ErrNotFound
	}
	if refusal := domain.CheckCrewFill(work.Situation.IsPaused(), work.WaitingRemoval); refusal != nil {
		return nil, refusal
	}
	result := &domain.CrewFillResult{CrewID: crewID, Seats: []domain.CrewFillSeat{}}
	for _, seat := range work.EmptySeatsTopDown() {
		outcome, filled, fillErr := s.fillOneSeat(ctx, ownerUserID, work, seat)
		if fillErr != nil {
			return nil, fillErr
		}
		if filled {
			work.Situation.Sessions = append(work.Situation.Sessions, domain.CrewSession{Seat: seat.Key})
		}
		if outcome != nil {
			result.Seats = append(result.Seats, *outcome)
		}
	}
	return result, nil
}

func (s *Service) fillOneSeat(ctx context.Context, ownerUserID int64, work domain.CrewWork, seat domain.Seat) (*domain.CrewFillSeat, bool, error) {
	failed := func(reason domain.CrewFillReason) (*domain.CrewFillSeat, bool, error) {
		return &domain.CrewFillSeat{Seat: seat.Key, Name: seat.Name, Status: domain.CrewFillFailed, Reason: reason}, false, nil
	}
	if !work.Situation.HasFreePlace(seat.Key, "") {
		return failed(domain.CrewFillNoPlace)
	}
	if _, canAuto := seat.Levels.WithoutMax(); !canAuto {
		return failed(domain.CrewFillLevelMax)
	}
	crewRepo, holders, machines, err := s.fillSources.ReadReinforcementSources(ctx, ownerUserID, work.CrewID, seat.Key)
	if err != nil {
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		return failed(domain.CrewFillLaunchFailed)
	}
	targets := domain.OrderReinforcementTargets(crewRepo, holders, machines, s.clock.Now().UTC())
	if len(targets) == 0 {
		if !domain.HasReinforcementProject(crewRepo, holders) {
			return failed(domain.CrewFillNoProject)
		}
		return failed(domain.CrewFillNoMachine)
	}
	request := domain.ReinforcementLaunchRequest{
		OwnerUserID: ownerUserID,
		CrewID:      work.CrewID,
		Seat:        seat.Key,
		Levels:      seat.Levels,
		Level:       seat.Levels.PreferredAutoLevel(),
		Role:        domain.CrewFillRole(seat),
		Brief:       domain.CrewFillBriefText,
		Reinforcement: domain.ReinforcementLaunch{
			Origin: domain.CrewFillOrigin(work, seat.Key),
		},
	}
	return s.tryFillTargets(ctx, seat, request, targets)
}

func (s *Service) tryFillTargets(
	ctx context.Context,
	seat domain.Seat,
	request domain.ReinforcementLaunchRequest,
	targets []domain.ReinforcementTarget,
) (*domain.CrewFillSeat, bool, error) {
	var failReason domain.CrewFillReason
	for _, target := range targets {
		request.Target = target
		actionID, launchErr := s.launcher.LaunchSeatReinforcement(ctx, request)
		if launchErr == nil {
			return &domain.CrewFillSeat{Seat: seat.Key, Name: seat.Name, Status: domain.CrewFillLaunched, ActionID: actionID}, true, nil
		}
		if errors.Is(launchErr, domain.ErrCrewFillNotNeeded) {
			return nil, true, nil
		}
		if errors.Is(launchErr, domain.ErrCrewFillWaitingRemoval) {
			return nil, false, domain.CheckCrewFill(false, true)
		}
		if errors.Is(launchErr, domain.ErrCrewFillPaused) {
			return nil, false, domain.CheckCrewFill(true, false)
		}
		if errors.Is(launchErr, domain.ErrCrewFillNoPlace) || errors.Is(launchErr, domain.ErrReinforcementNoPlace) {
			return &domain.CrewFillSeat{Seat: seat.Key, Name: seat.Name, Status: domain.CrewFillFailed, Reason: domain.CrewFillNoPlace}, false, nil
		}
		if ctx.Err() != nil {
			return nil, false, ctx.Err()
		}
		failReason = domain.PickCrewFillReason(failReason, domain.ClassifyCrewFillError(launchErr))
	}
	return &domain.CrewFillSeat{
		Seat:   seat.Key,
		Name:   seat.Name,
		Status: domain.CrewFillFailed,
		Reason: cmp.Or(failReason, domain.CrewFillLaunchFailed),
	}, false, nil
}
