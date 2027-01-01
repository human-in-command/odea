package toolaccounts

import (
	"context"
	"slices"
	"testing"

	"odea/server/internal/domain"
)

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
	h := newLiveSessionEnv()
	rec := &windowRecorder{lot1aOrchRepo: h.repo}
	h.svc.stores.Quotas = rec
	machine := domain.Actor{Kind: domain.ActorMachine, UserID: 1, MachineID: 10, MachineName: "devbox"}
	rec.choices = []domain.InventoryChoice{{MachineID: 10, Kind: "tool_account", Key: "anthropic:default"}}

	var quotas []ConnectorToolAccountQuotaInput
	for _, window := range []string{"jour", " Semaine ", "mois", "custom"} {
		quotas = append(quotas, ConnectorToolAccountQuotaInput{Window: window})
	}
	items := []ConnectorToolAccountInput{{Provider: "anthropic", Label: "anthropic", Type: "subscription", Identifier: "anthropic:default", Quotas: quotas}}
	if _, err := h.svc.PutConnectorToolAccounts(h.ctx, machine, items); err != nil {
		t.Fatalf("PutConnectorToolAccounts: %v", err)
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
