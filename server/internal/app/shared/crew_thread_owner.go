package shared

import (
	"context"

	"odea/server/internal/domain"
)

func (observer *GestureObserver) FindCrewOwner(ctx context.Context, threadID int64) int64 {
	asked := domain.AskedGesture{Kind: domain.StructureGestureWake, Thread: threadID}
	var owner int64
	if err := observer.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		around, err := observer.surroundings(txCtx, asked)
		if err != nil {
			return err
		}
		for _, crewID := range around.CrewsOfThread() {
			work, isWorking, err := observer.observations.ReadCrewWork(txCtx, crewID, asked)
			if err != nil {
				return err
			}
			if isWorking && work.Mode == domain.CrewBlocks {
				owner = work.Situation.Owner
			}
		}
		return nil
	}); err != nil {
		observer.logFailure(ctx, asked, err)
		return 0
	}
	return owner
}
