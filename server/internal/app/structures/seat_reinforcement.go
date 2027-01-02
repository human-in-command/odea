package structures

import (
	"context"
	"errors"
	"fmt"
	"time"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	structuresports "odea/server/internal/ports/structures"
)

func (follower *SeatFollower) SetReinforcer(
	reinforcements structuresports.SeatReinforcementRepository,
	idle structuresports.ReinforcementIdleRepository,
	relays structuresports.RelayRepository,
	launcher structuresports.SeatReinforcementLauncher,
	stopper structuresports.SessionStopper,
) {
	follower.reinforcements, follower.idle, follower.relays, follower.launcher, follower.stopper = reinforcements, idle, relays, launcher, stopper
}

func (follower *SeatFollower) followReinforcements(ctx context.Context, work domain.CrewWork) (int, error) {
	if follower.reinforcements == nil || follower.launcher == nil {
		return 0, nil
	}
	now := follower.clock.Now().UTC()
	awaited, err := follower.waits.ListAwaitedRequests(ctx, work.CrewID)
	if err != nil {
		return 0, err
	}
	claimed, err := follower.reinforcements.ListClaimedCallingRequests(ctx, work.CrewID)
	if err != nil {
		return 0, err
	}
	acted := 0
	var failures []error
	for _, decision := range work.SeatReinforcements(awaited, claimed) {
		done, err := follower.applyReinforcementDecision(ctx, work, decision, now)
		if err != nil {
			failures = append(failures, err)
			continue
		}
		if done {
			acted++
		}
	}
	return acted, errors.Join(failures...)
}

func (follower *SeatFollower) applyReinforcementDecision(ctx context.Context, work domain.CrewWork, decision domain.SeatReinforcement, now time.Time) (bool, error) {
	switch decision.Step {
	case domain.ReinforcementStepNothing:
		if err := follower.reinforcements.ClearReinforcementAlert(ctx, work.CrewID, decision.Seat.Key); err != nil {
			return false, fmt.Errorf("clear alert for seat %s: %w", decision.Seat.Key, err)
		}
		return false, nil
	case domain.ReinforcementStepObserve:
		recorded, err := follower.reinforcements.RecordReinforcementObservation(
			ctx, decision.Observation(work, now), decision.CallingRequest.Request.MessageID,
		)
		if err != nil {
			return false, fmt.Errorf("observe reinforcement for seat %s: %w", decision.Seat.Key, err)
		}
		return recorded, nil
	case domain.ReinforcementStepTellAbove:
		told, err := follower.tellAboveOnce(ctx, work, decision, decision.Reason, now)
		if err != nil {
			return false, fmt.Errorf("alert above seat %s: %w", decision.Seat.Key, err)
		}
		return told, nil
	case domain.ReinforcementStepLaunch:
		done, err := follower.tryLaunchReinforcement(ctx, work, decision, now)
		if err != nil {
			return false, fmt.Errorf("reinforce seat %s: %w", decision.Seat.Key, err)
		}
		return done, nil
	default:
		return false, nil
	}
}

func (follower *SeatFollower) tryLaunchReinforcement(ctx context.Context, work domain.CrewWork, decision domain.SeatReinforcement, now time.Time) (bool, error) {
	existing, err := follower.reinforcements.GetReinforcementAlert(ctx, work.CrewID, decision.Seat.Key)
	if err != nil {
		return false, err
	}
	if existing != nil && existing.BlocksRetry(decision.PeakRequestID) {
		return follower.tellAboveOnce(ctx, work, decision, domain.ReinforcementNoAgent, now)
	}
	return follower.launchReinforcement(ctx, work, decision, now)
}

func (follower *SeatFollower) launchReinforcement(ctx context.Context, work domain.CrewWork, decision domain.SeatReinforcement, now time.Time) (bool, error) {
	crewRepo, holders, machines, err := follower.reinforcements.ReadReinforcementSources(ctx, work.Situation.Owner, work.CrewID, decision.Seat.Key)
	if err != nil {
		return false, err
	}
	targets := domain.OrderReinforcementTargets(crewRepo, holders, machines, now)
	if len(targets) == 0 {
		return follower.tellAboveOnce(ctx, work, decision, domain.ReinforcementNoAgent, now)
	}
	callingID := decision.CallingRequest.Request.MessageID
	req := domain.ReinforcementLaunchRequest{
		OwnerUserID: work.Situation.Owner,
		CrewID:      work.CrewID,
		Seat:        decision.Seat.Key,
		Levels:      decision.Seat.Levels,
		Level:       decision.PreferredLevel(),
		Role:        decision.LaunchRole(),
		Brief:       decision.BriefLine(),
		Reinforcement: domain.ReinforcementLaunch{
			Origin:           decision.Origin(work),
			CallingRequestID: &callingID,
		},
	}
	for _, target := range targets {
		req.Target = target
		_, err := follower.launcher.LaunchSeatReinforcement(ctx, req)
		if err == nil {
			shared.PublishUserEvent(ctx, follower.bus, follower.clock, work.Situation.Owner, domain.LiveStructuresChanged{})
			return true, nil
		}
		if errors.Is(err, domain.ErrReinforcementNotNeeded) {
			return false, nil
		}
		if errors.Is(err, domain.ErrReinforcementNoPlace) {
			return follower.tellAboveOnce(ctx, work, decision, domain.ReinforcementNoPlace, now)
		}
		if isReinforcementUnavailable(err) {
			continue
		}
		return false, err
	}
	return follower.tellAboveOnce(ctx, work, decision, domain.ReinforcementNoAgent, now)
}

func isReinforcementUnavailable(err error) bool {
	if errors.Is(err, domain.ErrOutsideLevels) {
		return true
	}
	var refusal *domain.Refusal
	return errors.As(err, &refusal)
}

func (follower *SeatFollower) tellAboveOnce(ctx context.Context, work domain.CrewWork, decision domain.SeatReinforcement, reason domain.ReinforcementReason, now time.Time) (bool, error) {
	var sessionID int64
	if lineages := work.AboveLineages(decision.Seat.Key); len(lineages) > 0 && follower.relays != nil {
		chosen, err := follower.relays.ChooseLeastLoaded(ctx, lineages)
		if err != nil {
			return false, err
		}
		sessionID = chosen
	}
	existing, err := follower.reinforcements.GetReinforcementAlert(ctx, work.CrewID, decision.Seat.Key)
	if err != nil {
		return false, err
	}
	var peakPtr *int64
	if decision.PeakRequestID > 0 {
		peak := decision.PeakRequestID
		peakPtr = &peak
	}
	if existing != nil && !existing.NeedsTell(reason, sessionID > 0) {
		if peakPtr != nil && (existing.LastRequestID == nil || *peakPtr > *existing.LastRequestID) {
			updated := *existing
			updated.LastRequestID = peakPtr
			if err := follower.reinforcements.SaveReinforcementAlert(ctx, updated); err != nil {
				return false, err
			}
		}
		return false, nil
	}
	if sessionID > 0 {
		if err := follower.relays.TellRelay(ctx, sessionID, decision.AlertLine(reason), now); err != nil {
			return false, err
		}
	}
	var toldID *int64
	if sessionID > 0 {
		toldID = &sessionID
	}
	if err := follower.reinforcements.SaveReinforcementAlert(ctx, domain.ReinforcementAlert{
		CrewID:        work.CrewID,
		Seat:          decision.Seat.Key,
		Reason:        reason,
		ToldAt:        now,
		ToldSessionID: toldID,
		LastRequestID: peakPtr,
	}); err != nil {
		return false, err
	}
	return sessionID > 0, nil
}

func (follower *SeatFollower) followReinforcementIdle(ctx context.Context, work domain.CrewWork) (int, error) {
	if follower.idle == nil || follower.stopper == nil || work.IsRemoved || work.Mode != domain.CrewBlocks || !work.IsValidated || work.Situation.IsPaused() {
		return 0, nil
	}
	now := follower.clock.Now().UTC()
	candidates, err := follower.idle.ListReinforcementIdleCandidates(ctx, work.CrewID, now.Add(-seatStopRetryAfter))
	if err != nil {
		return 0, err
	}
	stopped := 0
	var failures []error
	for _, candidate := range candidates {
		seat, planned := work.Situation.Plan.SeatOf(candidate.Seat)
		if !planned {
			continue
		}
		step, markAt := candidate.IdleStep(seat, now)
		switch step {
		case domain.ReinforcementIdleNothing:
		case domain.ReinforcementIdleClear:
			if err := follower.idle.SetReinforcementIdleSince(ctx, candidate.HoldID, nil); err != nil {
				failures = append(failures, fmt.Errorf("clear idle mark of reinforcement hold %d: %w", candidate.HoldID, err))
			}
		case domain.ReinforcementIdleMark:
			markTime := markAt
			if err := follower.idle.SetReinforcementIdleSince(ctx, candidate.HoldID, &markTime); err != nil {
				failures = append(failures, fmt.Errorf("mark idle reinforcement hold %d: %w", candidate.HoldID, err))
			}
		case domain.ReinforcementIdleStop:
			if err := follower.stopper.StopSeatSession(ctx, domain.StoppingSession{
				SessionID:   candidate.SessionID,
				CrewID:      candidate.CrewID,
				OwnerUserID: candidate.OwnerUserID,
				Reason:      domain.ReinforcementStopReason,
			}); err != nil {
				failures = append(failures, fmt.Errorf("stop idle reinforcement session %d: %w", candidate.SessionID, err))
				continue
			}
			stopped++
		}
	}
	return stopped, errors.Join(failures...)
}
