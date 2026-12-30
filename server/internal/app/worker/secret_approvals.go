package worker

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

func (s *Service) closeStaleSecretApprovals(ctx context.Context, now time.Time) (int, error) {
	if s.stores.SecretApprovals == nil {
		return 0, nil
	}
	pending, err := s.stores.SecretApprovals.ListPendingSecretApprovals(ctx)
	if err != nil {
		return 0, err
	}
	destroyed := 0
	for _, approval := range pending {
		state, stale := domain.StaleSecretApproval(approval, now)
		if !stale {
			continue
		}
		var closed bool
		err := s.tx.WithinTx(ctx, func(txCtx context.Context) error {
			var txErr error
			closed, txErr = s.destroyUnapprovedSecret(txCtx, approval, state, now)
			return txErr
		})
		if err != nil {
			return destroyed, err
		}
		if closed {
			destroyed++
		}
	}
	return destroyed, nil
}

func (s *Service) destroyUnapprovedSecret(ctx context.Context, approval domain.SecretShareApproval, state domain.SecretShareApprovalState, now time.Time) (bool, error) {
	closed, err := s.stores.SecretApprovals.CloseSecretApproval(ctx, approval.SecretID, state, nil, now)
	if err != nil || !closed {
		return false, err
	}
	if _, err := s.stores.Secrets.EraseSecret(ctx, approval.SecretID, domain.SecretApprovalEraseReason(state), now); err != nil {
		return false, err
	}
	if !approval.SenderOpen {
		return true, nil
	}
	_, err = s.stores.ThreadOutputs.InsertBreadcrumb(ctx, approval.SenderAgentID, &approval.SenderSessionID, nil,
		domain.BreadcrumbKindSignal, domain.SecretApprovalSenderLine(approval, state), nil, now)
	return err == nil, err
}
