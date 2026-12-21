package httpapi

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

func TestSrvAnyBatch2ProjectsWireParity(t *testing.T) {
	t.Run("projectSummaryJSON nullable fields", func(t *testing.T) {
		got, err := json.Marshal(projectSummaryJSON{
			ID: 1, CanonicalKey: "k", KeyAliases: []string{}, DisplayName: "Proj", Title: "T", Mission: "M",
			Status: "active", ProjectKey: nil, CurrentVersion: 1,
			ModifiedAt: nil, VerifiedAt: nil, Stale: false, Mark: nil,
			OpenDriftsCount: 0, Spaces: []string{}, AllSpaces: false, Presences: []presenceJSON{},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"id":1,"canonical_key":"k","key_aliases":[],"display_name":"Proj","title":"T","mission":"M","status":"active","project_key":null,"current_version":1,"modified_at":null,"verified_at":null,"stale":false,"mark":null,"open_drifts_count":0,"spaces":[],"all_spaces":false,"presences":[]}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("driftJSON and pushDriftsPayload sealed union", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		d := driftToJSON(domain.RepositoryDrift{
			ID: 5, RepositoryID: 2, MachineID: 3, MachineName: "m1",
			Fingerprint: "fp", Kind: "unit", Subject: "s", Summary: "sum",
			Details: map[string]any{"b": 2, "a": 1}, DetectedAt: ts,
		})
		got, err := json.Marshal(pushDriftsPayload{
			Machine: "m1", Created: 1,
			Items: []pushDriftsItem{
				driftPushItemJSON{driftJSON: d, DisplayName: "Proj", DriftID: 5, Status: "created"},
				driftPushNoDriftJSON{Fingerprint: "fp2", Status: "ignored"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"machine":"m1","created":1,"deduplicated":0,"ignored":0,"recorded":0,"items":[{"id":5,"repository_id":2,"machine_id":3,"machine":"m1","fingerprint":"fp","kind":"unit","subject":"s","summary":"sum","details":{"a":1,"b":2},"detected_at":"2026-12-19T10:00:00Z","resolved_at":null,"resolved_by":null,"resolution":null,"display_name":"Proj","drift_id":5,"status":"created"},{"repository_id":null,"drift_id":null,"fingerprint":"fp2","status":"ignored"}]}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("servicesPayload sealed union", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		ext := serviceToJSON(domain.PublishedService{
			ID: 1, PublicName: "pub", Description: "d", AudienceKind: "all", AudienceTarget: "", State: "published",
			PublishedAt: &ts, External: true,
		})
		own := serviceToJSON(domain.PublishedService{
			ID: 2, RepositoryID: 9, RepositoryDisplayName: "R", PublicName: "priv", Description: "d2",
			AudienceKind: "team", AudienceTarget: "core", State: "draft",
			CreatedAt: ts, CreatedBy: "alice", UpdatedAt: ts, External: false,
		})
		got, err := json.Marshal(servicesPayload{Items: []serviceItemJSON{ext, own}, Count: 2})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"items":[{"id":1,"public_name":"pub","description":"d","audience_kind":"all","audience_target":"","state":"published","published_at":"2026-12-19T10:00:00Z","own":false},{"id":2,"repository_id":9,"repository_display_name":"R","public_name":"priv","description":"d2","audience_kind":"team","audience_target":"core","state":"draft","exposure":null,"exposure_measured_at":null,"exposure_measured_by":null,"exposure_audit":null,"created_at":"2026-12-19T10:00:00Z","created_by":"alice","updated_at":"2026-12-19T10:00:00Z","published_at":null,"published_by":null,"withdrawn_at":null,"withdrawn_by":null,"own":true}],"count":2}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("forYouProjectAlertFallback empty diff", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		al := buildForYouProjectAlertFallback(ports.UIProjectAlert{
			ID: 3, RepositoryID: 4, RepositoryKey: "k", RepositoryName: "R",
			Kind: "drift", ActorLabel: "sys", Reason: "changed", CreatedAt: ts,
		}, nil)
		got, err := json.Marshal(al)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"id":3,"repository_id":4,"repository_key":"k","repository_name":"R","display_name":"R","spaces":[],"all_spaces":false,"kind":"drift","base_version":null,"new_version":null,"actor_label":"sys","reason":"changed","diff":[],"created_at":"2026-12-19T10:00:00Z"}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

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

		gotMach := machineToJSON(domain.Machine{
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

		gotAv, err := json.Marshal(availabilityWithLaunchJSON{
			Availability: availabilityItemJSON{
				ID: 7, Agent: availabilityAgentJSON{ID: 1, Name: "a", Machine: "m1"},
				Team:      availabilityTeamJSON{ID: 2, Name: "Core", Organization: "Org"},
				Direction: "out", ExpiresAt: nil, Active: true, GrantedAt: "2026-12-19T10:00:00Z",
				UpdatedAt: nil, Liaison: &availabilityLiaisonJSON{SessionID: 9, Code: nil, Role: httpx.PtrOf("helper"), Open: true},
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
