package projects

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

func TestSrvAnyBatch2ProjectsWireParity(t *testing.T) {
	t.Run("httpx.ProjectSummaryJSON nullable fields", func(t *testing.T) {
		got, err := json.Marshal(httpx.ProjectSummaryJSON{
			ID: 1, CanonicalKey: "k", KeyAliases: []string{}, DisplayName: "Proj", Title: "T", Mission: "M",
			Status: "active", ProjectKey: nil, CurrentVersion: 1,
			ModifiedAt: nil, VerifiedAt: nil, Stale: false, Mark: nil,
			OpenDriftsCount: 0, Spaces: []string{}, AllSpaces: false, Presences: []httpx.PresenceJSON{},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"id":1,"canonical_key":"k","key_aliases":[],"display_name":"Proj","title":"T","mission":"M","status":"active","project_key":null,"current_version":1,"modified_at":null,"verified_at":null,"stale":false,"mark":null,"open_drifts_count":0,"spaces":[],"all_spaces":false,"presences":[]}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("driftJSON and httpx.PushDriftsPayload sealed union", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		d := driftToJSON(domain.RepositoryDrift{
			ID: 5, RepositoryID: 2, MachineID: 3, MachineName: "m1",
			Fingerprint: "fp", Kind: "unit", Subject: "s", Summary: "sum",
			Details: map[string]json.RawMessage{"b": json.RawMessage("2"), "a": json.RawMessage("1")}, DetectedAt: ts,
		})
		got, err := json.Marshal(httpx.PushDriftsPayload{
			Machine: "m1", Created: 1,
			Items: []httpx.PushDriftsItem{
				httpx.DriftPushItemJSON{DriftJSON: d, DisplayName: "Proj", DriftID: 5, Status: "created"},
				httpx.DriftPushNoDriftJSON{Fingerprint: "fp2", Status: "ignored"},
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

	t.Run("httpx.ServicesPayload sealed union", func(t *testing.T) {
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
		got, err := json.Marshal(httpx.ServicesPayload{Items: []httpx.ServiceItemJSON{ext, own}, Count: 2})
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
		al := buildForYouProjectAlertFallback(UIProjectAlert{
			ID: 3, RepositoryID: 4, RepositoryKey: "k", RepositoryName: "R",
			Kind: "drift", ActorLabel: "sys", Reason: "changed", CreatedAt: ts,
		}, nil)
		got, err := json.Marshal(al)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"color_hex":null,"color_slot":null,"project_name":null,"thread_id":null,"thread_subject":null,"id":3,"repository_id":4,"repository_key":"k","repository_name":"R","display_name":"R","spaces":[],"all_spaces":false,"kind":"drift","base_version":null,"new_version":null,"actor_label":"sys","reason":"changed","diff":[],"created_at":"2026-12-19T10:00:00Z"}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})
}
