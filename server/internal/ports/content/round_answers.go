package content

import (
	"context"

	"odea/server/internal/domain"
)

type RoundAnswerRepository interface {
	SaveRoundAnswer(ctx context.Context, answer domain.DeckRoundAnswer) error
	KeepStatusOnRound(ctx context.Context, blockID int64, version, round int) error
	HasLaterHumanChoice(ctx context.Context, blockID int64, round int) (bool, error)
}
