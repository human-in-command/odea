package shared

import (
	"context"

	"odea/server/internal/domain"
)

type levelBoundsRule interface {
	LevelBounds(ctx context.Context, asked domain.AskedGesture) domain.SeatLevels
}

type levelBounds struct{}

type levelBoundsReader interface {
	ReadLevelBounds(ctx context.Context, asked domain.AskedGesture) (domain.SeatLevels, error)
}

func LevelBoundsOf(ctx context.Context, rule GestureRule, asked domain.AskedGesture) domain.SeatLevels {
	if bounded, ok := rule.(levelBoundsRule); ok {
		return bounded.LevelBounds(ctx, asked)
	}
	return domain.SeatLevels{}
}

func ReadLevelBoundsOf(ctx context.Context, rule GestureRule, asked domain.AskedGesture) (domain.SeatLevels, error) {
	if reader, ok := rule.(levelBoundsReader); ok {
		return reader.ReadLevelBounds(ctx, asked)
	}
	return LevelBoundsOf(ctx, rule, asked), nil
}

func WithLevelBounds(ctx context.Context, levels domain.SeatLevels) context.Context {
	return context.WithValue(ctx, levelBounds{}, levels)
}

func LevelBoundsIn(ctx context.Context) domain.SeatLevels {
	levels, _ := ctx.Value(levelBounds{}).(domain.SeatLevels)
	return levels
}

func (observer *GestureObserver) LevelBounds(ctx context.Context, asked domain.AskedGesture) domain.SeatLevels {
	levels, _ := observer.ReadLevelBounds(ctx, asked)
	return levels
}

func (observer *GestureObserver) ReadLevelBounds(ctx context.Context, asked domain.AskedGesture) (domain.SeatLevels, error) {
	var around domain.GestureSurroundings
	if err := observer.txMgr.WithinTx(ctx, func(txCtx context.Context) error {
		var err error
		around, err = observer.surroundings(txCtx, asked)
		return err
	}); err != nil {
		observer.logFailure(ctx, asked, err)
		return domain.SeatLevels{}, nil
	}
	for _, crewID := range around.CrewsTouchedBy(asked) {
		work, err := observer.work(ctx, crewID, asked, around.Origin)
		if err != nil {
			observer.logFailure(ctx, asked, err)
			if work.StopsUnread(asked) {
				return domain.SeatLevels{}, domain.Unavailable(err)
			}
			continue
		}
		if levels := work.LevelBounds(asked, around); work.CrewID != 0 && levels.IsBounded() {
			return levels, nil
		}
	}
	return domain.SeatLevels{}, nil
}
