package orchestration

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	orchestrationapp "odea/server/internal/app/orchestration"
	"odea/server/internal/domain"
	orchestrationports "odea/server/internal/ports/orchestration"
	"odea/shared/apiv3"
)

type stubConnectorConfigRepo struct {
	orchestrationports.ConnectorConfigRepository
}

func (stubConnectorConfigRepo) ListInventoryChoicesByMachine(context.Context, int64) ([]domain.InventoryChoice, error) {
	return nil, nil
}

func (stubConnectorConfigRepo) ListMachineFolders(context.Context, int64, int) ([]string, error) {
	return nil, nil
}

type stubConfigInstallationRepo struct {
	orchestrationports.InstallationRepository
}

func (stubConfigInstallationRepo) ListInstallationsByMachine(context.Context, int64) ([]domain.Installation, error) {
	return nil, nil
}

func TestHandleConnectorConfigAnnouncesTimezone(t *testing.T) {
	newYork, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	tokyo, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatal(err)
	}

	svc := orchestrationapp.NewService(stubTxManager{}, orchestrationapp.Stores{
		ConnectorConfig: stubConnectorConfigRepo{},
		Installations:   stubConfigInstallationRepo{},
	}, nil, nil, nil, nil, stubClock{now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)})

	for _, tc := range []struct {
		name string
		loc  *time.Location
		want string
	}{
		{name: "nil defaults to UTC", loc: nil, want: "UTC"},
		{name: "west of UTC", loc: newYork, want: "America/New_York"},
		{name: "east of UTC", loc: tokyo, want: "Asia/Tokyo"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			handler := NewHandler(Deps{
				Clock:                   stubClock{now: time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)},
				Logger:                  slog.New(slog.NewTextHandler(io.Discard, nil)),
				Location:                tc.loc,
				Orchestration:           svc,
				PublishedPublicKey:      func() string { return "" },
				ServedVersionForMachine: func(string) string { return "" },
			})
			actor := domain.Actor{Kind: domain.ActorMachine, MachineID: 7, MachineName: "workstation", UserLogin: "alice"}
			req := httptest.NewRequest(http.MethodGet, "/api/v3/connector/config", nil)
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, actor))
			rec := httptest.NewRecorder()
			handler.handleConnectorConfig(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
			}
			var got apiv3.ConnectorConfigResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if got.Timezone != tc.want {
				t.Fatalf("timezone = %q, want %q", got.Timezone, tc.want)
			}
		})
	}
}
