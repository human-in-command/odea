package httpapi

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machineshttp "odea/server/internal/adapters/httpapi/machines"
	uihttp "odea/server/internal/adapters/httpapi/ui"
	"odea/server/internal/domain"
)

func TestSrvAnyBatch2WireParity(t *testing.T) {
	t.Run("health, telemetry, and availability nullable fields", func(t *testing.T) {
		gotHealth, err := json.Marshal(apiHealthResponseJSON{
			Status: "ok", ServerTime: "2026-12-19T10:00:00Z", Version: "dev",
			CanWrite: true, FakeClock: false, WriteCheckedAt: "2026-12-19T10:00:00Z",
			WriteError: nil, NotCovered: []string{},
		})
		if err != nil {
			t.Fatal(err)
		}
		wantHealth := `{"status":"ok","server_time":"2026-12-19T10:00:00Z","version":"dev","can_write":true,"fake_clock":false,"write_checked_at":"2026-12-19T10:00:00Z","write_error":null,"not_covered":[]}`
		if string(gotHealth) != wantHealth {
			t.Fatalf("health = %s, want %s", gotHealth, wantHealth)
		}

		gotMach := machineshttp.MachineToJSON(domain.Machine{
			ID: 1, Name: "m1", Kind: "host", CreatedAt: time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC),
		})
		rawMach, err := json.Marshal(gotMach)
		if err != nil {
			t.Fatal(err)
		}
		wantMach := `{"id":1,"machine":"m1","name":"m1","kind":"host","is_operator":false,"is_interface":false,"active_sessions":0,"created_at":"2026-12-19T10:00:00Z","retired":false,"retired_at":null,"active_token":null,"identities":[],"merged_into":null}`
		if string(rawMach) != wantMach {
			t.Fatalf("machine = %s, want %s", rawMach, wantMach)
		}

		gotAv, err := json.Marshal(uihttp.AvailabilityWithLaunchJSON{
			Availability: uihttp.AvailabilityItemJSON{
				ID: 7, Agent: uihttp.AvailabilityAgentJSON{ID: 1, Name: "a", Machine: "m1"},
				Team:      uihttp.AvailabilityTeamJSON{ID: 2, Name: "Core", Organization: "Org"},
				Direction: "out", ExpiresAt: nil, Active: true, GrantedAt: "2026-12-19T10:00:00Z",
				UpdatedAt: nil, Liaison: &uihttp.AvailabilityLiaisonJSON{SessionID: 9, Code: nil, Role: httpx.PtrOf("helper"), Open: true},
			},
			Launch: nil,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantAv := `{"availability":{"id":7,"agent":{"id":1,"name":"a","machine":"m1"},"team":{"id":2,"name":"Core","organization":"Org"},"direction":"out","expires_at":null,"active":true,"granted_at":"2026-12-19T10:00:00Z","updated_at":null,"liaison":{"session_id":9,"code":null,"role":"helper","open":true}},"launch":null}`
		if string(gotAv) != wantAv {
			t.Fatalf("availability = %s, want %s", gotAv, wantAv)
		}
	})
}
