package httpapi

import (
	"context"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIThreadAdminRepository = (*fakeUIRepo)(nil)
	_ uiports.UIThreadAdminRepository = (*stubUIRepo)(nil)
)

func (f *fakeUIRepo) GetUIThreadForAdmin(context.Context, int64, int64) (uiports.UIAdminThreadMeta, error) {
	return uiports.UIAdminThreadMeta{}, nil
}
func (f *fakeUIRepo) IsUIThreadTeamOperable(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) ListUIThreadPendingRequests(context.Context, int64) ([]uiports.UIThreadPendingRecipientRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) CloseUIThreadTx(context.Context, uiports.CloseUIThreadTxParams) (int64, string, bool, error) {
	return 0, "", false, nil
}
func (f *fakeUIRepo) ReopenUIThreadTx(context.Context, uiports.ReopenUIThreadTxParams) (int64, string, bool, error) {
	return 0, "", false, nil
}
func (f *fakeUIRepo) RenameUIThread(context.Context, uiports.RenameUIThreadParams) (int64, error) {
	return 0, nil
}

func (s *stubUIRepo) GetUIThreadForAdmin(context.Context, int64, int64) (uiports.UIAdminThreadMeta, error) {
	return uiports.UIAdminThreadMeta{}, nil
}
func (s *stubUIRepo) IsUIThreadTeamOperable(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (s *stubUIRepo) ListUIThreadPendingRequests(context.Context, int64) ([]uiports.UIThreadPendingRecipientRow, error) {
	return nil, nil
}
func (s *stubUIRepo) CloseUIThreadTx(context.Context, uiports.CloseUIThreadTxParams) (int64, string, bool, error) {
	return 0, "", false, nil
}
func (s *stubUIRepo) ReopenUIThreadTx(context.Context, uiports.ReopenUIThreadTxParams) (int64, string, bool, error) {
	return 0, "", false, nil
}
func (s *stubUIRepo) RenameUIThread(context.Context, uiports.RenameUIThreadParams) (int64, error) {
	return 0, nil
}
