package uiapitest

import (
	"context"
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

func TestNewTestUIServiceWiresStubUIRepo(t *testing.T) {
	t.Parallel()
	svc := uiapp.NewService(uiapp.Stores{Views: &targetedUIViewsStub{}}, ports.NewFakeClock(time.Unix(0, 0)), "test")
	if svc == nil {
		t.Fatal("expected non-nil ui service")
	}
}

type targetedUIViewsStub struct {
	uiports.ViewsRepository
	forYou uiports.UIForYouData
}

func (s *targetedUIViewsStub) GetForYou(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return s.forYou, nil
}
func (s *targetedUIViewsStub) GetForYouWithoutAlerts(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return s.forYou, nil
}
