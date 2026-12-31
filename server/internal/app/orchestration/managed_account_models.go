package orchestration

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"odea/shared/apiv3"
)

const maxManagedAccountModels = 300

func (s *Service) storeManagedAccountModelsInTx(txCtx context.Context, installationID int64, declared []apiv3.ManagedAccountModels, now time.Time) error {
	for _, account := range declared {
		if account.ToolAccountID <= 0 || len(account.Models) == 0 {
			continue
		}
		models, err := json.Marshal(account.Models[:min(len(account.Models), maxManagedAccountModels)])
		if err != nil {
			return fmt.Errorf("marshal models of managed account %d: %w", account.ToolAccountID, err)
		}
		if err := s.stores.ManagedCredentials.StoreManagedAccountModels(txCtx, installationID, account.ToolAccountID, models, now); err != nil {
			return err
		}
	}
	return nil
}
