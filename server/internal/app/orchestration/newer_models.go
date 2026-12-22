package orchestration

import (
	"context"
	"strings"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// newerModels lists the declared models newer than the one a level uses, less those
// the owner turned down (#1742).
func (s *Service) newerModels(ctx context.Context, ownerUserID int64, board *arbitrationBoard, installations []domain.Installation) ([]domain.NewerModel, error) {
	hidden, err := s.stores.LevelsPanel.ListHiddenNewerModels(ctx, ownerUserID)
	if err != nil {
		return nil, err
	}
	serving := shared.ResolveDeclaredModelsForAccounts(installations, board.toolAccounts, board.choices, board.overrides)
	return domain.NewerModels(serving, installations, board.toolAccounts, hidden), nil
}

// HideNewerModel keeps the current model of a level over a newer one: that one is not
// offered again. Adopting it is the per-level choice (SetUIModelSelectionLevels).
func (s *Service) HideNewerModel(ctx context.Context, actor domain.Actor, in domain.HiddenNewerModel) error {
	if err := requireUIModelSelectionOperator(actor); err != nil {
		return err
	}
	in.Tool = domain.NormalizeToolAlias(in.Tool)
	in.Provider = strings.ToLower(strings.TrimSpace(in.Provider))
	in.Model = strings.TrimSpace(in.Model)
	if in.Tool == "" || in.Provider == "" || in.Model == "" || !domain.IsValidLevelRank(in.Rank) || in.Rank == domain.MaxRank {
		return domain.InvalidInput(
			apiv3.CodeInvalidField,
			"A newer model is named by its tool, provider, level (10 to 40) and model.",
			"Send the values of one item of newer_models.",
			apiv3.FieldProblem{Name: "rank", Problem: "tool, provider, rank and model are required"},
		)
	}
	return s.stores.LevelsPanel.HideNewerModel(ctx, actor.UserID, in, s.clock.Now().UTC())
}
