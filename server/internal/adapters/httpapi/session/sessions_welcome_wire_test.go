package session_test

import (
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

// TestSessionsWelcomeWireBytes freezes the exact JSON wire bytes for Batch 1C
// responses after moving DeclareSessionResponse, SessionWelcomeResponse, and
// RepositoryEndCheckResponse (plus shared Welcome* types) to shared/apiv3.
func TestSessionsWelcomeWireBytes(t *testing.T) {
	t.Parallel()

	t.Run("declare_session_response", func(t *testing.T) {
		relaunchOf := int64(10)
		relaunchCode := "xy98z"
		repoID := int64(5)
		resp := apiv3.DeclareSessionResponse{
			SessionID:      42,
			Code:           "ab12c",
			Outcome:        domain.SessionOutcomeCreated,
			Adapter:        "claude-code",
			WakeMode:       domain.WakeModePush,
			Role:           "worker",
			RelaunchState:  domain.RelaunchStateNone,
			RelaunchOf:     &relaunchOf,
			RelaunchOfCode: &relaunchCode,
			RepositoryID:   &repoID,
			Identity: apiv3.DeclareSessionIdentity{
				Handle:    "dev@sentinel",
				Name:      "dev",
				Machine:   "sentinel",
				AgentType: "claude-code",
				Repo:      "odea",
			},
			Ignored: &[]apiv3.SessionIgnoredField{{
				Field:     "role",
				Announced: "worker",
				Applied:   "",
				HeldBy:    &apiv3.RoleHolderSummary{Code: "cd34e", Role: "worker", SessionID: 19},
				Why:       "already held",
			}},
			SessionSecretOutcome: apiv3.SessionSecretNone,
		}
		got, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"session_id":42,"code":"ab12c","outcome":"created","adapter":"claude-code","wake_mode":"push","role":"worker","relaunch_state":"none","relaunch_of":10,"relaunch_of_code":"xy98z","repository_id":5,"identity":{"handle":"dev@sentinel","name":"dev","machine":"sentinel","agent_type":"claude-code","repo":"odea"},"ignored":[{"field":"role","announced":"worker","held_by":{"code":"cd34e","role":"worker","session_id":19},"why":"already held"}],"session_secret_outcome":"none"}`
		if string(got) != want {
			t.Fatalf("declare session got %s, want %s", got, want)
		}
	})

	t.Run("session_welcome_response", func(t *testing.T) {
		ts := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
		role := "worker"
		resp := apiv3.SessionWelcomeResponse{
			SessionID: 42,
			Code:      "ab12c",
			Handle:    "dev@sentinel#ab12c",
			Machine:   "sentinel",
			Repo:      "odea",
			Role:      role,
			Text:      "Welcome",
			Welcome:   "Welcome",
			Lang:      "en",
			Identity: domain.WelcomeIdentity{
				Handle:      "dev@sentinel",
				Name:        "dev",
				Machine:     "sentinel",
				AgentType:   "codex",
				Repo:        "odea",
				SessionID:   42,
				SessionCode: "ab12c",
				SessionRole: &role,
			},
			Session: domain.WelcomeSessionInfo{
				ID:            42,
				Code:          "ab12c",
				Role:          &role,
				WakeMode:      domain.WakeModePush,
				EffectiveMode: domain.WakeModePush,
				Adapter:       "codex",
				StartedAt:     ts,
				RelaunchState: domain.RelaunchStateNone,
			},
			Birth: domain.WelcomeBirth{
				Kind: domain.WelcomeBirthManual,
			},
			Invitations:           []domain.WelcomeInvitation{},
			Threads:               domain.WelcomeThreads{Items: []domain.WelcomeFreshThread{}, Others: []domain.WelcomeCompactThread{}, Unread: []domain.WelcomeCompactThread{}},
			Requests:              domain.WelcomeRequests{Items: []domain.WelcomeRequestItem{}},
			Breadcrumbs:           domain.WelcomeBreadcrumbs{Items: []domain.WelcomeBreadcrumbItem{}},
			Stale:                 []domain.WelcomeStaleItem{},
			Gaps:                  domain.WelcomeGaps{Items: []domain.WelcomeGapItem{}},
			SharedExternalThreads: []int64{},
			ClientZDRThreads:      []int64{},
			Rules:                 []string{},
			BaseRules:             []string{},
			Commands:              "odea help",
			Short:                 false,
			Access:                domain.WelcomeAccessCommand,
			BaseURL:               "https://odea.test",
			InboxPending:          0,
			Waiting:               domain.WelcomeWaiting{},
			QuestionHuman:         domain.WelcomeAskHuman{},
			News:                  []string{},
		}
		got, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"session_id":42,"code":"ab12c","handle":"dev@sentinel#ab12c","machine":"sentinel","repo":"odea","role":"worker","text":"Welcome","welcome":"Welcome","lang":"en","identity":{"handle":"dev@sentinel","name":"dev","machine":"sentinel","agent_type":"codex","repo":"odea","session_id":42,"session_code":"ab12c","session_role":"worker"},"session":{"id":42,"code":"ab12c","role":"worker","wake_mode":"push","effective_mode":"push","adapter":"codex","os":null,"shell":null,"started_at":"2026-12-20T10:00:00Z","relaunch_of":null,"relaunch_of_code":null,"relaunch_state":"none","presence":null,"presence_note":null,"presence_at":null},"birth":{"kind":"manual"},"invitations":[],"threads":{"items":[],"total":0,"others":[],"others_total":0,"hidden":0,"more":false,"unread":[],"unread_messages":0,"unread_threads":0},"requests":{"items":[],"total":0,"more":false},"breadcrumbs":{"items":[],"total":0,"more":false},"stale":[],"gaps":{"tool":"","items":[]},"repository":null,"shared_external_threads":[],"client_zdr_threads":[],"rules":[],"base_rules":[],"commands":"odea help","short":false,"access":"command","base_url":"https://odea.test","inbox_pending":0,"waiting":{"requests":0,"inbox":0,"unread_messages":0,"unread_threads":0},"question_human":{"handle":null,"name":null},"news":[]}`
		if string(got) != want {
			t.Fatalf("session welcome got %s, want %s", got, want)
		}
	})

	t.Run("repository_end_check_response", func(t *testing.T) {
		noAsk, err := json.Marshal(apiv3.RepositoryEndCheckResponse{
			Ask:      false,
			Reason:   "already_asked",
			Question: nil,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantNoAsk := `{"ask":false,"reason":"already_asked","question":null}`
		if string(noAsk) != wantNoAsk {
			t.Fatalf("no-ask got %s, want %s", noAsk, wantNoAsk)
		}

		q := "Update sheet?"
		ver := 0
		ask, err := json.Marshal(apiv3.RepositoryEndCheckResponse{
			Ask:            true,
			Question:       &q,
			RepositoryID:   9,
			DisplayName:    "odea",
			CurrentVersion: &ver,
			Describe:       "odea projects describe odea",
			Edit:           "odea projects edit odea",
			Verify:         "odea projects verify odea",
		})
		if err != nil {
			t.Fatal(err)
		}
		wantAsk := `{"ask":true,"question":"Update sheet?","repository_id":9,"display_name":"odea","current_version":0,"describe":"odea projects describe odea","edit":"odea projects edit odea","verify":"odea projects verify odea"}`
		if string(ask) != wantAsk {
			t.Fatalf("ask got %s, want %s", ask, wantAsk)
		}
	})
}
