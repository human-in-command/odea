package handoff

import (
	"context"
	"fmt"
	"slices"
	"strings"

	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
)

func (s *Service) handoffAccount(ctx context.Context, sess domain.SessionDetail, request RequestHandoffInput, currentTool, inheritedModel string) (*domain.ToolAccount, error) {
	named := request.ToolAccountID > 0
	if sess.OwnerUserID <= 0 || (!named && !inheritsHandoffAccount(sess, request, currentTool)) {
		return nil, nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return nil, fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err)
	}
	accountID := request.ToolAccountID
	if !named {
		accountID = *sess.ToolAccountID
	}
	acc, ok := orchestrationapp.FindOwnerAccountByID(accounts, accountID)
	if !ok && named {
		return nil, domain.ExplicitAccountNotFoundRefusal(accountID)
	}
	keyed := orchestrationapp.IsAPIKeyAccount(acc)
	if !ok || (!named && !keyed) {
		return nil, nil
	}
	tool := domain.NormalizeToolAlias(strings.TrimSpace(request.Tool))
	if tool == "" || tool == "auto" {
		tool = currentTool
	}
	model := strings.TrimSpace(request.Model)
	if model == "" {
		model = inheritedModel
	}
	ref, err := s.checkHandoffAccount(ctx, sess, acc, tool, model, keyed)
	if err != nil {
		return nil, err
	}
	if ref != nil && named {
		return nil, ref
	}
	if ref != nil {
		return nil, nil
	}
	return &acc, nil
}

func inheritsHandoffAccount(sess domain.SessionDetail, request RequestHandoffInput, currentTool string) bool {
	tool := domain.NormalizeToolAlias(strings.TrimSpace(request.Tool))
	sameTool := tool == "" || tool == "auto" || strings.EqualFold(tool, currentTool)
	return sess.ToolAccountID != nil && *sess.ToolAccountID > 0 && sameTool && strings.TrimSpace(request.Level) == ""
}

func (s *Service) checkHandoffAccount(ctx context.Context, sess domain.SessionDetail, acc domain.ToolAccount, tool, model string, keyed bool) (*domain.Refusal, error) {
	insts, err := s.stores.Installations.ListInstallationsByMachine(ctx, sess.MachineID)
	if err != nil {
		return nil, fmt.Errorf("list installations for machine %d: %w", sess.MachineID, err)
	}
	inst := orchestrationapp.BoundInstallation(insts, tool, acc.ID)
	if inst == nil {
		return s.launches.UnboundAccountRefusal(ctx, acc, insts, tool, sess.MachineID, sess.MachineName)
	}
	declared := orchestrationapp.DeclaredModelsForAccount(*inst, acc.ID)
	served := len(declared) == 0 || slices.ContainsFunc(declared, func(id string) bool {
		return domain.CanonicalModelID(id) == domain.CanonicalModelID(model)
	})
	if domain.IsToolOwnPick(model) || !served {
		return domain.ExplicitAccountModelRequiredRefusal(acc, sess.MachineName, tool, declared), nil
	}
	if !keyed {
		return nil, nil
	}
	quotas, err := s.stores.Quotas.ListQuotasByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return nil, fmt.Errorf("list quotas for owner %d: %w", sess.OwnerUserID, err)
	}
	if ref := domain.CheckExplicitAccountLaunch(acc, sess.MachineName, tool, model, quotas, s.clock.Now().UTC()); ref != nil {
		return ref, nil
	}
	return s.launches.CheckAccountAccess(ctx, acc, *inst, sess.MachineID, sess.MachineName)
}

// An API-key account is kept even when set aside: another must not pay in its place.
func (s *Service) storedHandoffAccount(ctx context.Context, sess domain.SessionDetail, params handoffParameters) (int64, error) {
	if params.ToolAccountID <= 0 || sess.OwnerUserID <= 0 || strings.TrimSpace(params.Model) == "" {
		return 0, nil
	}
	accounts, err := s.stores.ToolAccounts.ListToolAccountsByOwner(ctx, sess.OwnerUserID)
	if err != nil {
		return 0, domain.ReadFailed(fmt.Errorf("list tool accounts for owner %d: %w", sess.OwnerUserID, err))
	}
	acc, ok := orchestrationapp.FindOwnerAccountByID(accounts, params.ToolAccountID)
	if !ok {
		return 0, nil
	}
	setAside := acc.EndedAt != nil ||
		domain.StoredChoiceNeedsArbitration(domain.ChoiceOdea, &acc.ID, acc.Provider, params.Tool, params.Model, accounts, s.clock.Now().UTC())
	if setAside && !orchestrationapp.IsAPIKeyAccount(acc) {
		return 0, nil
	}
	return acc.ID, nil
}
