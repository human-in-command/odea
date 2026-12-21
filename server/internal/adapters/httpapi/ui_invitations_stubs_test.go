package httpapi

import (
	"context"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIInvitationsRepository = (*fakeUIRepo)(nil)
	_ uiports.UIInvitationsRepository = (*stubUIRepo)(nil)
)

func (s *stubUIRepo) GetInvitationPreviewByHash(context.Context, string) (uiports.InvitationPreviewRow, error) {
	return uiports.InvitationPreviewRow{}, nil
}

func (s *stubUIRepo) ListUserDisplayNames(context.Context) ([]string, error) {
	return nil, nil
}

func (s *stubUIRepo) GetInvitationStatusByHash(context.Context, string) (uiports.InvitationStatusRow, error) {
	return uiports.InvitationStatusRow{}, nil
}

func (s *stubUIRepo) AcceptInvitationTx(
	context.Context,
	uiports.AcceptInvitationTxParams,
	func(uiports.LockedInvitationRow) error,
	func(uiports.LockedInvitationRow, func(string) (bool, error), func() ([]uiports.ExistingUserIdentity, error)) (uiports.ResolvedInvitationNewUser, error),
) (uiports.AcceptInvitationTxResult, error) {
	return uiports.AcceptInvitationTxResult{}, nil
}
