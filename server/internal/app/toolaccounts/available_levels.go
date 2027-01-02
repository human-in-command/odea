package toolaccounts

import (
	"context"
	"sort"

	"odea/server/internal/domain"
)

func (s *Service) AvailableCognitiveLevels(ctx context.Context, ownerUserID int64) (map[domain.CognitiveLevel]bool, error) {
	byMachine, err := s.SpawnableInstallationsByOwner(ctx, ownerUserID)
	if err != nil {
		return nil, err
	}
	machineIDs := make([]int64, 0, len(byMachine))
	for id := range byMachine {
		machineIDs = append(machineIDs, id)
	}
	sort.Slice(machineIDs, func(i, j int) bool { return machineIDs[i] < machineIDs[j] })
	var installations []domain.Installation
	for _, id := range machineIDs {
		installations = append(installations, byMachine[id]...)
	}
	board, err := s.loadArbitrationBoard(ctx, ownerUserID, installations, false)
	if err != nil {
		return nil, err
	}
	if len(installations) == 0 {
		board.models = nil
	}
	available := make(map[domain.CognitiveLevel]bool, len(domain.AllLevelRanks))
	for _, rank := range domain.AllLevelRanks {
		selected := board.arb.Choose(board.models, board.accounts, rank, nil)
		if selected != nil && !board.arb.IsSaturatedModel(selected.Model, board.accounts) {
			available[domain.CognitiveLevel(domain.LevelRoles[rank])] = true
		}
	}
	return available, nil
}
