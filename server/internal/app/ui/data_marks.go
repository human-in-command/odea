package ui

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// LoadAccountMarks reads the owner's data marks on tool accounts, or all
// owners' marks when all is true.
func (s *Service) LoadAccountMarks(ctx context.Context, ownerUserID int64, all bool) (map[int64]uiports.AccountMarks, error) {
	return s.stores.DataMarks.LoadAccountMarks(ctx, ownerUserID, all)
}

// SetToolAccountMarks validates and applies data marks (zdr, supervised) to an
// operator-owned tool account and returns its resulting marks.
func (s *Service) SetToolAccountMarks(ctx context.Context, actor domain.Actor, accountID int64, zdr *string, supervised *bool) (uiports.AccountMarks, error) {
	if zdr == nil && supervised == nil {
		return uiports.AccountMarks{}, domain.InvalidInput(apiv3.CodeInvalidField, "No mark was given.", "Send zdr (yes or no), supervised (true or false), or both.")
	}
	states := make(map[string]string, 2)
	if zdr != nil {
		mark, ok := domain.ParseZDRMark(*zdr)
		if !ok {
			return uiports.AccountMarks{}, domain.InvalidInput(apiv3.CodeInvalidField, "zdr must be yes or no.", "Send {\"zdr\": \"yes\"} or {\"zdr\": \"no\"}.",
				apiv3.FieldProblem{Name: "zdr", Problem: "must be yes or no"})
		}
		if mark == domain.ZDRMarkYes {
			states["zdr"] = domain.ChoiceStateConfirmed
		} else {
			states["zdr"] = domain.ChoiceStateExcluded
		}
	}
	if supervised != nil {
		states["supervised"] = domain.ChoiceStateExcluded
		if *supervised {
			states["supervised"] = domain.ChoiceStateConfirmed
		}
	}
	exists, err := s.stores.DataMarks.ToolAccountOwnedExists(ctx, accountID, actor.UserID)
	if err != nil {
		return uiports.AccountMarks{}, fmt.Errorf("lookup tool account: %w", err)
	}
	if !exists {
		return uiports.AccountMarks{}, domain.NotFound(apiv3.CodeNotFound, "Tool account not found.", "Verify account_id.")
	}
	by := actor.UserLogin
	if by == "" {
		by = "operator"
	}
	if err := s.stores.DataMarks.ApplyToolAccountMarks(ctx, accountID, states, s.clock.Now().UTC(), by); err != nil {
		return uiports.AccountMarks{}, err
	}
	marks, err := s.stores.DataMarks.LoadAccountMarks(ctx, actor.UserID, false)
	if err != nil {
		return uiports.AccountMarks{}, err
	}
	return marks[accountID], nil
}
