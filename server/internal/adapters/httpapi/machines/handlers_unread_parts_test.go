package machines

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	machinesports "odea/server/internal/ports/machines"
	"odea/shared/apiv3"
)

// unreadStores serves one machine; the reads it fails are chosen by the test.
type unreadStores struct {
	err error
}

func (s unreadStores) ListOverviewMachines(context.Context, int64) ([]machinesports.OverviewMachineRow, error) {
	return []machinesports.OverviewMachineRow{{ID: 1, Name: "devbox", Kind: "machine", OwnerUserID: 7}}, nil
}
func (s unreadStores) ListMachineConfirmedRoots(context.Context, int64) ([]string, error) {
	return nil, nil
}
func (s unreadStores) GetMachineTokenActivity(context.Context, int64) (machinesports.MachineTokenActivityRow, error) {
	return machinesports.MachineTokenActivityRow{}, s.err
}
func (s unreadStores) ListMachineOverviewInstallations(context.Context, int64) ([]machinesports.OverviewInstallationRow, error) {
	return nil, nil
}
func (s unreadStores) ListMachineOpenSessions(context.Context, int64, string) ([]machinesports.OverviewMachineSessionRow, error) {
	return nil, nil
}
func (s unreadStores) ListMachineInventoryChoices(context.Context, []int64) ([]machinesports.MachineInventoryChoiceRow, error) {
	return nil, nil
}
func (s unreadStores) ListMachineIgnoredRepos(context.Context, []int64) ([]machinesports.MachineIgnoredRepoRow, error) {
	return nil, nil
}
func (s unreadStores) ListOverviewToolAccountChoices(context.Context, int64) ([]machinesports.OverviewToolAccountChoiceRow, error) {
	return nil, nil
}
func (s unreadStores) ListOverviewQuotas(context.Context, int64) ([]machinesports.OverviewQuotaRow, error) {
	return nil, s.err
}
func (s unreadStores) ListOverviewToolAccountAliases(context.Context, int64) ([]machinesports.OverviewAccountAliasRow, error) {
	return nil, nil
}
func (s unreadStores) ListOverviewToolAccounts(context.Context, int64) ([]machinesports.OverviewToolAccountRow, error) {
	return nil, nil
}
func (s unreadStores) GetMachineByID(context.Context, int64) (domain.Machine, error) {
	return domain.Machine{}, nil
}
func (s unreadStores) GetMachineByOwnerAndName(context.Context, int64, string) (domain.Machine, error) {
	return domain.Machine{}, nil
}
func (s unreadStores) CreateMachine(_ context.Context, m domain.Machine) (domain.Machine, error) {
	return m, nil
}
func (s unreadStores) ListMachines(context.Context, int64, bool) ([]domain.Machine, error) {
	return []domain.Machine{{ID: 1, Name: "devbox", Kind: "machine", OwnerUserID: 7}}, nil
}
func (s unreadStores) ListActiveMachineTokens(context.Context, []int64) ([]machinesports.AdminMachineTokenRow, error) {
	return nil, s.err
}
func (s unreadStores) ListMergedIntoNames(context.Context, []int64) (map[int64]string, error) {
	return nil, nil
}
func (s unreadStores) ListMachineAgentIdentities(context.Context, []int64, time.Time) ([]machinesports.AdminMachineIdentityRow, error) {
	return nil, nil
}

func getWithUnreadStores(t *testing.T, path string, fail error) map[string]json.RawMessage {
	t.Helper()
	clk := ports.NewFakeClock(time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC))
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	stores := unreadStores{err: fail}
	machines := machinesapp.NewService(machinesapp.Stores{
		Machines: stores, Overview: stores, OverviewInventory: stores,
		OverviewAccounts: stores, AdminDetails: stores, Logger: logger,
	})
	machines.SetSpawnableInstallations(func(context.Context, int64) (map[int64][]domain.Installation, error) {
		return map[int64][]domain.Installation{}, nil
	})
	mux := http.NewServeMux()
	Register(mux, Deps{
		Clock:            clk,
		Logger:           logger,
		DBReady:          true,
		Reads:            &httpx.ReadModel{},
		Machines:         machines,
		LoadAccountMarks: func(context.Context, int64) (map[int64]AccountMarks, error) { return nil, nil },
		LoadSessionSpaces: func(context.Context, int64, []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
			return nil, nil
		},
	})
	req := httptest.NewRequest(http.MethodGet, path, nil)
	actor := domain.Actor{Kind: domain.ActorOperator, UserID: 7, PlatformAdmin: true}
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d: %s", rec.Code, rec.Body.String())
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body
}

func unreadOfWire(t *testing.T, raw json.RawMessage) []apiv3.UnreadPart {
	t.Helper()
	var parts []apiv3.UnreadPart
	if err := json.Unmarshal(raw, &parts); err != nil {
		t.Fatalf("unread = %q: %v", raw, err)
	}
	return parts
}

func TestMachineRoutesNameUnreadParts(t *testing.T) {
	t.Parallel()

	body := getWithUnreadStores(t, "/api/v3/machines", errors.New("boom"))
	if got := unreadOfWire(t, body["unread"]); !slices.Equal(got, []apiv3.UnreadPart{apiv3.UnreadPartQuotas}) {
		t.Errorf("overview unread = %v", got)
	}
	var machines []map[string]json.RawMessage
	if err := json.Unmarshal(body["machines"], &machines); err != nil || len(machines) != 1 {
		t.Fatalf("machines = %s: %v", body["machines"], err)
	}
	if got := unreadOfWire(t, machines[0]["unread"]); !slices.Equal(got, []apiv3.UnreadPart{apiv3.UnreadPartTokenActivity}) {
		t.Errorf("machine unread = %v", got)
	}

	admin := getWithUnreadStores(t, "/api/v3/admin/machines", errors.New("boom"))
	if got := unreadOfWire(t, admin["unread"]); !slices.Equal(got, []apiv3.UnreadPart{apiv3.UnreadPartMachineTokens}) {
		t.Errorf("admin unread = %v", got)
	}
}

func TestMachineRoutesOmitUnreadWhenReadsSucceed(t *testing.T) {
	t.Parallel()

	for _, path := range []string{"/api/v3/machines", "/api/v3/admin/machines"} {
		body := getWithUnreadStores(t, path, nil)
		if raw, ok := body["unread"]; ok {
			t.Errorf("%s: unread = %s, want the field absent", path, raw)
		}
		var machines []map[string]json.RawMessage
		if err := json.Unmarshal(body["machines"], &machines); err != nil || len(machines) != 1 {
			t.Fatalf("%s: machines = %s: %v", path, body["machines"], err)
		}
		if raw, ok := machines[0]["unread"]; ok {
			t.Errorf("%s: machine unread = %s, want the field absent", path, raw)
		}
	}
}
