package ui

import (
	"context"
	"testing"
	"time"

	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/server/internal/testgolden"
)

type goldenLaunchRepo struct {
	uiports.UILaunchRepository
	installations []uiports.LaunchInstallationRow
}

func (r goldenLaunchRepo) ListLaunchInventoryChoices(context.Context, int64) ([]uiports.LaunchInventoryChoice, error) {
	return nil, nil
}

func (r goldenLaunchRepo) ListSuspensionMarks(context.Context, int64) ([]domain.ToolAccount, error) {
	return nil, nil
}

func (r goldenLaunchRepo) ListLaunchInstallations(context.Context, int64) ([]uiports.LaunchInstallationRow, error) {
	return r.installations, nil
}

func (r goldenLaunchRepo) ListLaunchMachines(context.Context, int64) ([]uiports.LaunchMachineRow, error) {
	return nil, nil
}

func (r goldenLaunchRepo) UserHasAnyThread(context.Context, int64) (bool, error) { return true, nil }

// The launch offers read models and repositories from stored capability
// documents, and lend models between machines of one subscription.
func TestLaunchOfferCapabilitiesGolden(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	docs := []string{
		`{"subscription": " s1 ", "note": {"z": 1, "a": "<x>&"}, "n": 1.50,
		  "models": [" m1 ", "", {"id": "m2", "z": 1e3, "a": "<y>", "default": true, "zdr": false}, {"id": " "}, {"label": "no id"}, 5, null],
		  "repositories": [{"name": " app ", "path": " /srv/app "}, "/srv/text", "", null, {"name": "only-name"}, {"name": 3, "path": "/srv/odd"}, 7]}`,
		`{"subscription": "s1", "models": [{"id": "m3"}, {"id": "m2", "zdr": true}], "repositories": "none"}`,
		`{"subscription": 4, "models": null, "repositories_detail": [{"path": "/srv/detail-not-offered"}]}`,
		`{"Models": ["other case"]}`,
		`[1]`,
		``,
	}
	var rows []uiports.LaunchInstallationRow
	for i, doc := range docs {
		rows = append(rows, uiports.LaunchInstallationRow{Installation: domain.Installation{
			ID: int64(i + 1), MachineID: int64(i + 1), MachineName: "m", Tool: "claude-code", Capabilities: []byte(doc),
		}})
	}
	clock := ports.NewFakeClock(now)
	h := &Handler{deps: Deps{
		DBReady: true,
		Clock:   clock,
		UI:      uiapp.NewService(uiapp.Stores{Launch: goldenLaunchRepo{installations: rows}}, clock, "test"),
	}}
	offers, blockers, _, err := h.queryLaunchOffers(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	testgolden.Assert(t, "launch_offers", offers)
	testgolden.Assert(t, "launch_blockers", blockers)
}
