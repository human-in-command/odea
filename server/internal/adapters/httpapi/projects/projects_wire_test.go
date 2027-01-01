package projects

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func TestProjectsSharedWireParity(t *testing.T) {
	ts := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)

	t.Run("ProjectView and ProjectListResponse", func(t *testing.T) {
		view := httpx.ProjectViewJSON{
			ID:             7,
			CanonicalKey:   "forge.example.org/org/alpha",
			KeyAliases:     []string{},
			Spaces:         []string{},
			DisplayName:    "personal/alpha",
			Status:         apiv3.ProjectStatusActive,
			CurrentVersion: 2,
			CreatedAt:      ts.Format(time.RFC3339Nano),
			UpdatedAt:      ts.Format(time.RFC3339Nano),
			ActiveAgents:   []httpx.ActiveAgentJSON{},
			Presences:      []httpx.PresenceJSON{},
			Drifts:         []httpx.DriftJSON{},
			Activity:       domain.ProjectActivity{Score: 3},
			ActivityScore:  3,
		}
		got, err := json.Marshal(httpx.ProjectListPayload{
			Items: []httpx.ProjectViewJSON{view},
			Count: 1,
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"items":[{"id":7,"canonical_key":"forge.example.org/org/alpha","key_aliases":[],"spaces":[],"all_spaces":false,"client_zdr":false,"no_supervised":false,"display_name":"personal/alpha","color_key":"","color_slot":0,"color_hex":null,"status":"active","current_version":2,"modified_at":null,"verified_at":null,"verified_by":null,"mark":null,"mark_reason":null,"mark_at":null,"mark_by":null,"merged_into_id":null,"created_at":"2026-12-20T10:00:00Z","updated_at":"2026-12-20T10:00:00Z","sheet":null,"active_agents":[],"presences":[],"drifts":[],"mandate":null,"activity":{"score":3,"live_sessions":0,"recent_sessions":0,"open_threads":0,"recent_threads":0,"last_activity_at":null},"activity_score":3,"stale":false,"showable_outside":false}],"count":1}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("CheckSheetPayload", func(t *testing.T) {
		got, err := json.Marshal(httpx.CheckSheetPayload{
			OK: false,
			Issues: []domain.PreflightIssue{{
				Field:      "mission",
				Kind:       domain.PreflightIssueKindMachineName,
				Matched:    "Box1",
				Message:    "names machine",
				Suggestion: "use generic wording",
			}},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"ok":false,"issues":[{"field":"mission","kind":"machine_name","matched":"Box1","message":"names machine","suggestion":"use generic wording"}]}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("WhoHandlesResponse", func(t *testing.T) {
		got, err := json.Marshal(domain.WhoHandlesResponse{
			Topic: "proxy",
			Results: []domain.WhoHandlesResult{{
				RepositoryID:  7,
				DisplayName:   "infra/proxy",
				Title:         "Proxy",
				Mission:       "Routes HTTPS.",
				MatchKind:     "handles",
				Score:         10,
				ActivityScore: 2,
				Machines:      []domain.RepoMachineSummary{{Machine: "box1", Online: true}},
				ReferredBy:    []string{},
			}},
			Hint:      nil,
			OpenSeats: []domain.OpenSeatEntry{},
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"topic":"proxy","results":[{"repository_id":7,"display_name":"infra/proxy","title":"Proxy","mission":"Routes HTTPS.","match_kind":"handles","score":10,"activity_score":2,"machines":[{"machine":"box1","online":true}],"referred_by":[]}],"hint":null,"open_seats":[]}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("ProposeRepositoryResponse", func(t *testing.T) {
		got, err := json.Marshal(apiv3.ProposeRepositoryResponse{
			Status:    domain.RepoProposalStatusPending,
			MachineID: 3,
			Machine:   "box1",
			Key:       "/srv/alpha",
			Path:      "/srv/alpha",
			Name:      "alpha",
			State:     domain.RepoProposalStateDetected,
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"status":"pending","machine_id":3,"machine":"box1","key":"/srv/alpha","path":"/srv/alpha","name":"alpha","state":"detected","requested_at":null}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})
}
