package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.ToolAccountActionsRepository = (*fakeUIRepo)(nil)
	_ uiports.ToolAccountActionsRepository = (*stubUIRepo)(nil)
)

func (s *stubUIRepo) GetToolAccountKeyAndProvider(context.Context, int64, int64) (string, string, error) {
	return "", "", nil
}

func (s *stubUIRepo) GetToolAccountProvider(context.Context, int64, int64) (string, error) {
	return "", nil
}

func (s *stubUIRepo) AttachToolAccountAlias(context.Context, uiports.AttachToolAccountParams) (string, error) {
	return "ui", nil
}

func (s *stubUIRepo) DetachToolAccountAlias(context.Context, int64, int64, string) error {
	return nil
}

func (s *stubUIRepo) ToolAccountExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (s *stubUIRepo) SetToolAccountChoice(context.Context, int64, string, string, time.Time, string) error {
	return nil
}

func (s *stubUIRepo) GetToolAccountCandidate(context.Context, int64, int64) (domain.ToolAccount, error) {
	return domain.ToolAccount{}, nil
}

func (s *stubUIRepo) ListParallelToolAccounts(context.Context, int64, int64, string) ([]domain.ToolAccount, error) {
	return nil, nil
}

func (s *stubUIRepo) UpdateToolAccountPreferredTool(context.Context, int64, int64, string) error {
	return nil
}

func (s *stubUIRepo) SetToolAccountBillingTier(context.Context, uiports.SetToolAccountBillingTierParams) (uiports.SetToolAccountBillingTierResult, error) {
	return uiports.SetToolAccountBillingTierResult{}, nil
}

func (s *stubUIRepo) SetProviderSuspendedChoice(context.Context, uiports.SetProviderSuspendedParams) error {
	return nil
}
