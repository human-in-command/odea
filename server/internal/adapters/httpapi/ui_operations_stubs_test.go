package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIOperationsRepository = (*fakeUIRepo)(nil)
	_ uiports.UIOperationsRepository = (*stubUIRepo)(nil)
)

func (s *stubUIRepo) ListOpenThreadPermissions(context.Context, int64, int64, time.Time) ([]uiports.ThreadPermissionRow, error) {
	return nil, nil
}

func (s *stubUIRepo) ListOpenThreadSessionIDs(context.Context, int64) (map[int64]struct{}, error) {
	return nil, nil
}

func (s *stubUIRepo) EnsureReconnectTable(context.Context) error {
	return nil
}

func (s *stubUIRepo) OwnedActiveMachineExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (s *stubUIRepo) CreateReconnectStream(context.Context, uiports.CreateReconnectStreamParams) error {
	return nil
}

func (s *stubUIRepo) GetReconnectStream(context.Context, string, int64) (uiports.ReconnectStreamView, error) {
	return uiports.ReconnectStreamView{}, domain.ErrNotFound
}

func (s *stubUIRepo) GetSessionForCompact(context.Context, int64) (uiports.CompactSessionRow, error) {
	return uiports.CompactSessionRow{}, domain.ErrNotFound
}

func (s *stubUIRepo) FindOpenCompactAction(context.Context, int64) (*uiports.CompactActionRow, error) {
	return nil, nil
}

func (s *stubUIRepo) CreateCompactAction(context.Context, uiports.CreateCompactActionParams) (int64, error) {
	return 0, nil
}
