package structures

import (
	"context"
	"errors"

	"odea/server/internal/domain"
)

func (s *Service) Place(ctx context.Context, actor domain.Actor, crewID int64, key domain.SeatKey, sessionID int64) (StructureView, error) {
	if refusal := domain.CheckSeatFilledByOwner(actor); refusal != nil {
		return StructureView{}, refusal
	}
	editor := domain.StructureEditor{OwnerUserID: actor.UserID}
	var structureID int64
	if err := s.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		crew, err := s.lockCrew(txCtx, actor.UserID, crewID, 0)
		if err != nil {
			return err
		}
		structureID = crew.StructureID
		version, err := s.versions.GetStructureVersion(txCtx, actor.UserID, crew.StructureID, crew.Version)
		if err != nil {
			return err
		}
		snapshot := version.Snapshot().Structure
		if _, planned := snapshot.Plan.SeatOf(key); !planned {
			return domain.SeatNotOfCrew(key)
		}
		if err := s.refuseSeated(txCtx, actor.UserID, sessionID); err != nil {
			return err
		}
		now := s.clock.Now()
		if _, err := s.seats.HoldSeat(txCtx, actor.UserID, crewID, key, sessionID, domain.SeatPlacement{ByOwner: true}, now); err != nil {
			return placementRefusal(err)
		}
		holders, err := s.seats.ListSeatHolders(txCtx, crewID)
		if err != nil {
			return err
		}
		human, err := s.owners.GetOwnerHuman(txCtx, actor.UserID)
		if err != nil {
			return err
		}
		held := &domain.WelcomeSeat{Structure: snapshot.Name, Crew: crew.Name, Plan: snapshot.Plan, Seat: key, Holders: holders}
		return s.seats.TellSession(txCtx, sessionID, domain.LineToPlacedSession(held, human), now)
	}); err != nil {
		return StructureView{}, err
	}
	return s.tellAndView(ctx, editor, domain.StructureVersion{StructureID: structureID}, nil)
}

func (s *Service) refuseSeated(ctx context.Context, ownerUserID, sessionID int64) error {
	key, crewID, err := s.seats.GetSessionSeat(ctx, ownerUserID, sessionID)
	if err != nil || key == "" {
		return err
	}
	crew, err := s.crews.GetCrew(ctx, ownerUserID, crewID)
	if err != nil {
		return err
	}
	version, err := s.versions.GetStructureVersion(ctx, ownerUserID, crew.StructureID, crew.Version)
	if err != nil {
		return err
	}
	snapshot := version.Snapshot().Structure
	name := string(key)
	if seat, planned := snapshot.Plan.SeatOf(key); planned {
		name = seat.Name
	}
	return domain.SeatAlreadyHeld(name, crew.Name)
}

func placementRefusal(err error) error {
	switch {
	case errors.Is(err, domain.ErrNotFound):
		return domain.SeatSessionNotFound()
	case errors.Is(err, domain.ErrSeatForLiaison):
		return domain.SeatRefusedToLiaison()
	}
	return err
}
