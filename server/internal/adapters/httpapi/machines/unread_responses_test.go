package machines

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

// overviewRepo answers one machine with one open session; the other reads stay empty.
type unreadOverviewRepo struct{ machinesports.Overview }

func (r *unreadOverviewRepo) ListOverviewMachines(context.Context, bool, int64) ([]machinesports.OverviewMachineRow, error) {
	return []machinesports.OverviewMachineRow{{ID: 1, Name: "m", Kind: "dev", OwnerUserID: 7}}, nil
}
func (r *unreadOverviewRepo) ListMachineConfirmedRoots(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (r *unreadOverviewRepo) GetMachineTokenActivity(context.Context, int64) (machinesports.MachineTokenActivityRow, error) {
	return machinesports.MachineTokenActivityRow{}, nil
}
func (r *unreadOverviewRepo) ListMachineOverviewInstallations(context.Context, int64) ([]machinesports.OverviewInstallationRow, error) {
	return nil, nil
}
func (r *unreadOverviewRepo) ListMachineOpenSessions(context.Context, int64, string) ([]machinesports.OverviewMachineSessionRow, error) {
	return []machinesports.OverviewMachineSessionRow{{SessionID: 11, Code: "s1", AgentName: "a", AgentType: "claude"}}, nil
}

type unreadInventoryRepo struct {
	machinesports.OverviewInventory
}

func (r *unreadInventoryRepo) ListMachineInventoryChoices(context.Context, []int64) ([]machinesports.MachineInventoryChoiceRow, error) {
	return nil, nil
}
func (r *unreadInventoryRepo) ListMachineIgnoredRepos(context.Context, []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
	return nil, nil
}

type unreadAccountsRepo struct{ machinesports.OverviewAccounts }

func (r *unreadAccountsRepo) ListOverviewToolAccountChoices(context.Context, bool, int64) ([]machinesports.OverviewToolAccountChoiceRow, error) {
	return nil, nil
}
func (r *unreadAccountsRepo) ListOverviewQuotas(context.Context, bool, int64) ([]machinesports.OverviewQuotaRow, error) {
	return nil, nil
}
func (r *unreadAccountsRepo) ListOverviewToolAccountAliases(context.Context, bool, int64) ([]machinesports.OverviewAccountAliasRow, error) {
	return nil, nil
}
func (r *unreadAccountsRepo) ListOverviewToolAccounts(context.Context, bool, int64) ([]machinesports.OverviewToolAccountRow, error) {
	return nil, nil
}

// The machines overview hides a session whose project could not be read and names the
// failed read in the JSON it renders.
func TestMachinesOverviewNamesAnUnreadProjectIndex(t *testing.T) {
	clk := ports.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	svc := machinesapp.NewService(machinesapp.Stores{
		Overview:          &unreadOverviewRepo{},
		OverviewInventory: &unreadInventoryRepo{},
		OverviewAccounts:  &unreadAccountsRepo{},
	})
	h := &Handler{deps: Deps{
		Logger:   nil,
		Reads:    &httpx.ReadModel{Clock: clk},
		Clock:    clk,
		DBReady:  true,
		Machines: svc,
		LoadAccountMarks: func(context.Context, int64, bool) (map[int64]AccountMarks, error) {
			return nil, nil
		},
		LoadProjectIndex: func(context.Context, int64) (*domain.ProjectIndex, error) {
			return nil, errors.New("db unavailable")
		},
		LoadSessionSpaces: func(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
			return map[int64]domain.SpaceSet{11: {Unreadable: true}}, []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex}
		},
	}, refusedRepos: newRefusedRepoStore()}
	req := httptest.NewRequest(http.MethodGet, "/api/v3/machines?context=work", nil)
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
	rec := httptest.NewRecorder()
	h.handleMachinesParity(rec, req)
	var payload struct {
		Machines []struct {
			Sessions []apiv3.MachineSessionItem `json:"sessions"`
		} `json:"machines"`
		Unread []apiv3.UnreadPart `json:"unread"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode %s: %v", rec.Body.String(), err)
	}
	if len(payload.Machines) != 1 {
		t.Fatalf("machines = %d, want 1", len(payload.Machines))
	}
	if len(payload.Machines[0].Sessions) != 0 {
		t.Fatalf("an unreadable session stays in the machine overview: %+v", payload.Machines[0].Sessions)
	}
	if len(payload.Unread) != 1 || payload.Unread[0] != apiv3.UnreadPartProjectIndex {
		t.Fatalf("unread = %v, want [project_index]", payload.Unread)
	}
}
