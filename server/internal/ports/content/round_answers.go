package content

import (
	"context"

	"odea/server/internal/domain"
)

type RoundAnswerRepository interface {
	SaveRoundAnswer(ctx context.Context, answer domain.DeckRoundAnswer) error
}
