package orchestration

import (
	"context"
	"slices"
	"testing"

	"odea/server/internal/domain"
)

// windowRecorder keeps the window names the service writes.
type windowRecorder struct {
	*lot1aOrchRepo
	written []string
}

func (r *windowRecorder) UpsertQuota(_ context.Context, _ int64, w domain.QuotaWindow) (domain.QuotaWindow, error) {
	r.written = append(r.written, w.WindowName)
	return w, nil
}

// A released connector still says "jour", "semaine" or "mois": the window is
// stored under its English name, and one the server does not know as sent.
func TestConnectorQuotaWindowsAreStoredUnderTheirEnglishName(t *testing.T) {
	h := newWakeTestHarness(t, "claude-opus-5-5", "high")
	rec := &windowRecorder{lot1aOrchRepo: h.repo.lot1aOrchRepo}
	h.svc.stores.Quotas = rec
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}

	var items []QuotaItemInput
	for _, window := range []string{"jour", " Semaine ", "mois", "custom"} {
		items = append(items, QuotaItemInput{Provider: "anthropic", WindowName: window})
	}
	if _, err := h.svc.UpsertConnectorQuotas(h.ctx, machine, items); err != nil {
		t.Fatalf("UpsertConnectorQuotas: %v", err)
	}
	if want := []string{"day", "week", "month", "custom"}; !slices.Equal(rec.written, want) {
		t.Fatalf("stored windows = %v, want %v", rec.written, want)
	}
}

// The tool accounts push names its windows before anything reads them.
func TestToolAccountPushWindowsTakeTheirEnglishName(t *testing.T) {
	items := []ConnectorToolAccountInput{{Quotas: []ConnectorToolAccountQuotaInput{{Window: "jour"}, {Window: "custom"}}}}
	translateConnectorQuotaWindows(items)
	if got := []string{items[0].Quotas[0].Window, items[0].Quotas[1].Window}; !slices.Equal(got, []string{"day", "custom"}) {
		t.Fatalf("windows = %v", got)
	}
}
