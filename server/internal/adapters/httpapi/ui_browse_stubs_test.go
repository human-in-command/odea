package httpapi

import (
	"context"
	"time"

	uiports "odea/server/internal/ports/ui"
)

var (
	_ uiports.UIBrowseRepository = (*fakeUIRepo)(nil)
	_ uiports.UIBrowseRepository = (*stubUIRepo)(nil)
)

func (s *fakeUIRepo) GetBrowseMachine(context.Context, int64, string) (uiports.UIBrowseMachine, error) {
	return uiports.UIBrowseMachine{}, nil
}
func (s *fakeUIRepo) FindBrowseInstallation(context.Context, int64, string) (uiports.UIBrowseInstallation, error) {
	return uiports.UIBrowseInstallation{}, nil
}
func (s *fakeUIRepo) CreateBrowseAction(context.Context, int64, string, string, []byte, time.Time) (int64, error) {
	return 0, nil
}
func (s *fakeUIRepo) GetBrowseActionState(context.Context, int64) (string, []byte, error) {
	return "", nil, nil
}
func (s *fakeUIRepo) CancelRequestedBrowseAction(context.Context, int64, []byte, time.Time) error {
	return nil
}

func (s *stubUIRepo) GetBrowseMachine(context.Context, int64, string) (uiports.UIBrowseMachine, error) {
	return uiports.UIBrowseMachine{}, nil
}
func (s *stubUIRepo) FindBrowseInstallation(context.Context, int64, string) (uiports.UIBrowseInstallation, error) {
	return uiports.UIBrowseInstallation{}, nil
}
func (s *stubUIRepo) CreateBrowseAction(context.Context, int64, string, string, []byte, time.Time) (int64, error) {
	return 0, nil
}
func (s *stubUIRepo) GetBrowseActionState(context.Context, int64) (string, []byte, error) {
	return "", nil, nil
}
func (s *stubUIRepo) CancelRequestedBrowseAction(context.Context, int64, []byte, time.Time) error {
	return nil
}
