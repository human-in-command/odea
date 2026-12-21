package ui

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// GetUIDocument loads a visible document detail row for the authenticated UI operator.
func (s *Service) GetUIDocument(ctx context.Context, actor domain.Actor, docID int64) (uiports.UIDocumentDetailRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return uiports.UIDocumentDetailRow{}, err
	}
	row, err := s.stores.Account.GetUIDocument(ctx, docID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return uiports.UIDocumentDetailRow{}, domain.NotFound(apiv3.CodeNotFound, "Document not found.", "Verify the document ID.")
		}
		return uiports.UIDocumentDetailRow{}, err
	}
	return row, nil
}

// ListAuthFactors lists the authenticated operator's auth factors.
func (s *Service) ListAuthFactors(ctx context.Context, actor domain.Actor) ([]uiports.UIAuthFactorRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.stores.Account.ListAuthFactors(ctx, userID)
}

// ListAdminEnrollments returns active enrollments for platform administrators.
func (s *Service) ListAdminEnrollments(ctx context.Context, actor domain.Actor, stateFilter string, limit int) ([]domain.Enrollment, error) {
	if _, isAdmin, err := requireUIActor(actor); err != nil {
		return nil, err
	} else if !isAdmin {
		return nil, domain.Forbidden(
			apiv3.CodeNotPlatformAdmin,
			"Enrollment administration is restricted to the platform administrator.",
			"Authenticate as a platform administrator and retry.",
		)
	}
	now := s.clock.Now().UTC()
	return s.stores.Account.ListAdminEnrollments(ctx, stateFilter, limit, now)
}

// ListUILogins returns recent UI sign-in records for the caller (or all users when platform admin).
func (s *Service) ListUILogins(ctx context.Context, actor domain.Actor, limit int) ([]uiports.UILoginRow, error) {
	userID, isAdmin, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.stores.Account.ListUILogins(ctx, isAdmin, userID, limit)
}

// MarkUILoginSeen marks one of the authenticated operator's login records as seen.
func (s *Service) MarkUILoginSeen(ctx context.Context, actor domain.Actor, loginID int64) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	found, err := s.stores.Account.MarkUILoginSeen(ctx, loginID, userID, s.clock.Now().UTC())
	if err != nil {
		return err
	}
	if !found {
		return domain.NotFound(apiv3.CodeNotFound, "Login record not found.", "Verify the login ID.")
	}
	return nil
}

// ListUIMachineChoices lists persisted inventory decisions for the operator's non-retired machines.
func (s *Service) ListUIMachineChoices(ctx context.Context, actor domain.Actor) ([]uiports.UIMachineChoiceRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.stores.Account.ListUIMachineChoices(ctx, userID)
}
