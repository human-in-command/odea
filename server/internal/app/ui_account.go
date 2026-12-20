package app

import (
	"context"
	"errors"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// GetUIDocument loads a visible document detail row for the authenticated UI operator.
func (s *UIService) GetUIDocument(ctx context.Context, actor domain.Actor, docID int64) (ports.UIDocumentDetailRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return ports.UIDocumentDetailRow{}, err
	}
	row, err := s.repo.GetUIDocument(ctx, docID, userID)
	if err != nil {
		if errors.Is(err, domain.ErrNotFound) {
			return ports.UIDocumentDetailRow{}, domain.NotFound(apiv3.CodeNotFound, "Document not found.", "Verify the document ID.")
		}
		return ports.UIDocumentDetailRow{}, err
	}
	return row, nil
}

// ListAuthFactors lists the authenticated operator's auth factors.
func (s *UIService) ListAuthFactors(ctx context.Context, actor domain.Actor) ([]ports.UIAuthFactorRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.repo.ListAuthFactors(ctx, userID)
}

// ListAdminEnrollments returns active enrollments for platform administrators.
func (s *UIService) ListAdminEnrollments(ctx context.Context, actor domain.Actor, stateFilter string, limit int) ([]domain.Enrollment, error) {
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
	return s.repo.ListAdminEnrollments(ctx, stateFilter, limit, now)
}

// ListUILogins returns recent UI sign-in records for the caller (or all users when platform admin).
func (s *UIService) ListUILogins(ctx context.Context, actor domain.Actor, limit int) ([]ports.UILoginRow, error) {
	userID, isAdmin, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.repo.ListUILogins(ctx, isAdmin, userID, limit)
}

// MarkUILoginSeen marks one of the authenticated operator's login records as seen.
func (s *UIService) MarkUILoginSeen(ctx context.Context, actor domain.Actor, loginID int64) error {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return err
	}
	found, err := s.repo.MarkUILoginSeen(ctx, loginID, userID, s.clock.Now().UTC())
	if err != nil {
		return err
	}
	if !found {
		return domain.NotFound(apiv3.CodeNotFound, "Login record not found.", "Verify the login ID.")
	}
	return nil
}

// ListUIMachineChoices lists persisted inventory decisions for the operator's non-retired machines.
func (s *UIService) ListUIMachineChoices(ctx context.Context, actor domain.Actor) ([]ports.UIMachineChoiceRow, error) {
	userID, _, err := requireUIActor(actor)
	if err != nil {
		return nil, err
	}
	return s.repo.ListUIMachineChoices(ctx, userID)
}
