package apiv3

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSessionsWelcomeClosedLists(t *testing.T) {
	t.Parallel()

	for _, v := range AllSessionStartOutcomes() {
		if !v.Valid() {
			t.Fatalf("SessionStartOutcome(%q) invalid", v)
		}
	}
	if SessionStartOutcome("unknown").Valid() {
		t.Fatal("SessionStartOutcome(\"unknown\") must be invalid")
	}

	for _, v := range AllWelcomeAccesses() {
		if !v.Valid() {
			t.Fatalf("WelcomeAccess(%q) invalid", v)
		}
	}
	if WelcomeAccess("web").Valid() {
		t.Fatal("WelcomeAccess(\"web\") must be invalid")
	}

	for _, v := range AllWelcomeBirthKinds() {
		if !v.Valid() {
			t.Fatalf("WelcomeBirthKind(%q) invalid", v)
		}
	}
	if WelcomeBirthKind("clone").Valid() {
		t.Fatal("WelcomeBirthKind(\"clone\") must be invalid")
	}

	for _, v := range AllCapabilityStaleKinds() {
		if !v.Valid() {
			t.Fatalf("CapabilityStaleKind(%q) invalid", v)
		}
	}
	if CapabilityStaleKind("doc").Valid() {
		t.Fatal("CapabilityStaleKind(\"doc\") must be invalid")
	}

	for _, v := range AllLaunchModelSources() {
		if !v.Valid() {
			t.Fatalf("LaunchModelSource(%q) invalid", v)
		}
	}
	if LaunchModelSource("default").Valid() {
		t.Fatal("LaunchModelSource(\"default\") must be invalid")
	}

	for _, v := range AllThreadMandateModes() {
		if !v.Valid() {
			t.Fatalf("ThreadMandateMode(%q) invalid", v)
		}
	}
	if ThreadMandateMode("unknown").Valid() {
		t.Fatal("ThreadMandateMode(\"unknown\") must be invalid")
	}

	for _, v := range AllWelcomeRequestStates() {
		if !v.Valid() {
			t.Fatalf("WelcomeRequestState(%q) invalid", v)
		}
	}
	if WelcomeRequestState("failed").Valid() {
		t.Fatal("WelcomeRequestState(\"failed\") must be invalid")
	}

	for _, v := range AllWelcomeRepoQuestionKinds() {
		if !v.Valid() {
			t.Fatalf("WelcomeRepoQuestionKind(%q) invalid", v)
		}
	}
	if WelcomeRepoQuestionKind("missing").Valid() {
		t.Fatal("WelcomeRepoQuestionKind(\"missing\") must be invalid")
	}

	for _, v := range AllProjectStatuses() {
		if !v.Valid() {
			t.Fatalf("ProjectStatus(%q) invalid", v)
		}
	}
	if ProjectStatus("closed").Valid() {
		t.Fatal("ProjectStatus(\"closed\") must be invalid")
	}
}

func TestDeclareSessionResponseRoundTripAndExtraFields(t *testing.T) {
	t.Parallel()

	raw := `{
		"session_id": 42,
		"code": "ab12c",
		"outcome": "created",
		"adapter": "claude-code",
		"wake_mode": "push",
		"role": "worker",
		"relaunch_state": "none",
		"relaunch_of": null,
		"relaunch_of_code": null,
		"repository_id": 7,
		"identity": {
			"handle": "dev@sentinel",
			"name": "dev",
			"machine": "sentinel",
			"agent_type": "claude-code",
			"repo": "odea"
		},
		"ignored": [{
			"field": "role",
			"announced": "worker",
			"applied": "",
			"held_by": {"code": "cd34e", "role": "worker", "session_id": 19},
			"why": "already held"
		}],
		"future_field": "ignored"
	}`

	var got DeclareSessionResponse
	if err := json.Unmarshal([]byte(raw), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.SessionID != 42 || got.Outcome != SessionOutcomeCreated || got.Identity.Handle != "dev@sentinel" {
		t.Fatalf("unexpected decoded response: %+v", got)
	}
	if got.Ignored == nil || len(*got.Ignored) != 1 || (*got.Ignored)[0].HeldBy == nil || (*got.Ignored)[0].HeldBy.SessionID != 19 {
		t.Fatalf("unexpected ignored field: %+v", got.Ignored)
	}

	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var roundTrip DeclareSessionResponse
	if err := json.Unmarshal(encoded, &roundTrip); err != nil {
		t.Fatalf("round-trip unmarshal: %v", err)
	}
	if roundTrip.SessionID != got.SessionID || roundTrip.Identity != got.Identity {
		t.Fatalf("round-trip mismatch: %+v != %+v", roundTrip, got)
	}
}

func TestSessionWelcomeResponseRoundTrip(t *testing.T) {
	t.Parallel()

	ts := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	role := "dev"
	resp := SessionWelcomeResponse{
		SessionID: 42,
		Code:      "ab12c",
		Handle:    "dev@sentinel#ab12c",
		Machine:   "sentinel",
		Repo:      "odea",
		Role:      role,
		Text:      "Welcome sheet",
		Welcome:   "Welcome sheet",
		Lang:      "en",
		Identity: WelcomeIdentity{
			Handle:      "dev@sentinel",
			Name:        "dev",
			Machine:     "sentinel",
			AgentType:   "codex",
			Repo:        "odea",
			SessionID:   42,
			SessionCode: "ab12c",
			SessionRole: &role,
		},
		Session: WelcomeSessionInfo{
			ID:            42,
			Code:          "ab12c",
			Role:          &role,
			WakeMode:      WakeModePush,
			EffectiveMode: WakeModePush,
			Adapter:       "codex",
			StartedAt:     ts,
			RelaunchState: RelaunchStateNone,
		},
		Birth: WelcomeBirth{
			Kind: WelcomeBirthManual,
			LevelFallback: &LevelFallback{
				Requested: "expert",
				Obtained:  "standard",
				Reason:    "saturated",
			},
		},
		Invitations: []WelcomeInvitation{},
		Threads: WelcomeThreads{
			Items:  []WelcomeFreshThread{},
			Others: []WelcomeCompactThread{},
			Unread: []WelcomeCompactThread{},
		},
		Requests:              WelcomeRequests{Items: []WelcomeRequestItem{}},
		Breadcrumbs:           WelcomeBreadcrumbs{Items: []WelcomeBreadcrumbItem{}},
		Stale:                 []WelcomeStaleItem{},
		Gaps:                  WelcomeGaps{Items: []WelcomeGapItem{}},
		SharedExternalThreads: []int64{},
		ClientZDRThreads:      []int64{},
		Rules:                 []string{"rule"},
		BaseRules:             []string{"base"},
		Access:                WelcomeAccessCommand,
		News:                  []string{},
	}

	b, err := json.Marshal(resp)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got SessionWelcomeResponse
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.SessionID != 42 || got.Text != "Welcome sheet" || got.Access != WelcomeAccessCommand {
		t.Fatalf("unexpected decoded welcome: %+v", got)
	}
	if got.Birth.LevelFallback.Line() != "Level expert requested, standard obtained: saturated." {
		t.Fatalf("unexpected fallback line: %q", got.Birth.LevelFallback.Line())
	}
}

func TestRepositoryEndCheckResponseRoundTrip(t *testing.T) {
	t.Parallel()

	noAsk := RepositoryEndCheckResponse{
		Ask:      false,
		Reason:   "already_asked",
		Question: nil,
	}
	bNo, err := json.Marshal(noAsk)
	if err != nil {
		t.Fatal(err)
	}
	if string(bNo) != `{"ask":false,"reason":"already_asked","question":null}` {
		t.Fatalf("no-ask bytes = %s", bNo)
	}

	q := "Update sheet?"
	ver := 0
	ask := RepositoryEndCheckResponse{
		Ask:            true,
		Question:       &q,
		RepositoryID:   9,
		DisplayName:    "odea",
		CurrentVersion: &ver,
		Describe:       "odea projects describe odea ...",
		Edit:           "odea projects edit odea ...",
		Verify:         "odea projects verify odea",
	}
	bAsk, err := json.Marshal(ask)
	if err != nil {
		t.Fatal(err)
	}
	var gotAsk RepositoryEndCheckResponse
	if err := json.Unmarshal(bAsk, &gotAsk); err != nil {
		t.Fatal(err)
	}
	if !gotAsk.Ask || gotAsk.Question == nil || *gotAsk.Question != q || gotAsk.CurrentVersion == nil || *gotAsk.CurrentVersion != 0 {
		t.Fatalf("unexpected ask decoded: %+v", gotAsk)
	}
}
