package httpapi

import (
	"encoding/json"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/shared/apiv3"
)

func TestSrvAnyBatch1WireParity(t *testing.T) {
	t.Run("presets and enrollments next_cursor null", func(t *testing.T) {
		gotPresets, err := json.Marshal(uiPresetsListResponse{Items: []uiPreset{}, Total: 0, HasMore: false, NextCursor: nil})
		if err != nil {
			t.Fatal(err)
		}
		wantPresets := `{"items":[],"total":0,"has_more":false,"next_cursor":null}`
		if string(gotPresets) != wantPresets {
			t.Fatalf("presets = %s, want %s", gotPresets, wantPresets)
		}

		gotEnroll, err := json.Marshal(uiEnrollmentsResponse{Items: []enrollmentJSON{}, Total: 0, HasMore: false, NextCursor: nil})
		if err != nil {
			t.Fatal(err)
		}
		wantEnroll := `{"items":[],"total":0,"has_more":false,"next_cursor":null}`
		if string(gotEnroll) != wantEnroll {
			t.Fatalf("enrollments = %s, want %s", gotEnroll, wantEnroll)
		}
	})

	t.Run("threadPinJSON null and non-null note with escaping", func(t *testing.T) {
		gotNull, err := json.Marshal(threadPinJSON{
			ThreadID: 12, Pinned: true, Already: false,
			Mark: threadPinMarkJSON{Kind: "pin", Note: nil, Since: "2026-12-19T10:00:00Z"},
		})
		if err != nil {
			t.Fatal(err)
		}
		wantNull := `{"thread_id":12,"pinned":true,"already":false,"mark":{"kind":"pin","note":null,"since":"2026-12-19T10:00:00Z"}}`
		if string(gotNull) != wantNull {
			t.Fatalf("got %s, want %s", gotNull, wantNull)
		}

		gotNote, err := json.Marshal(threadPinSetJSON{
			ThreadID: 12, Pinned: true,
			Mark: threadPinMarkJSON{Kind: "pin", Note: httpx.PtrOf("a < b & c"), Since: "2026-12-19T10:00:00Z"},
		})
		if err != nil {
			t.Fatal(err)
		}
		wantNote := `{"thread_id":12,"pinned":true,"mark":{"kind":"pin","note":"a \u003c b \u0026 c","since":"2026-12-19T10:00:00Z"}}`
		if string(gotNote) != wantNote {
			t.Fatalf("got %s, want %s", gotNote, wantNote)
		}
	})

	t.Run("invitationCreatedJSON nullable label and email", func(t *testing.T) {
		got, err := json.Marshal(invitationCreatedJSON{
			ID: 5, Code: "INV-1", Role: "member", TeamID: nil, Label: nil, Email: httpx.PtrOf("u@example.com"), ExpiresAt: "2026-12-20T00:00:00Z",
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"id":5,"code":"INV-1","role":"member","team_id":null,"label":null,"email":"u@example.com","expires_at":"2026-12-20T00:00:00Z"}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("requestActionJSON nil and non-nil announcement", func(t *testing.T) {
		gotNil, err := json.Marshal(requestActionJSON{OK: true, RequestID: 7, ThreadID: 3, Taken: false, Announcement: nil})
		if err != nil {
			t.Fatal(err)
		}
		wantNil := `{"ok":true,"request_id":7,"thread_id":3,"taken":false,"announcement":null}`
		if string(gotNil) != wantNil {
			t.Fatalf("got %s, want %s", gotNil, wantNil)
		}

		gotAnn, err := json.Marshal(requestActionJSON{
			OK: true, RequestID: 7, ThreadID: 3, Taken: true,
			Announcement: &announcementResponse{
				Mine: true, State: "taken", TakenAt: httpx.PtrOf("2026-12-19T10:00:00Z"),
				TakenBy: announcementTakenBySession{SessionID: httpx.PtrOf(int64(99))},
				Team:    announcementTeamJSON{ID: 2, Name: "Core"}, TeamID: 2,
			},
			TakeID: httpx.PtrOf(int64(11)),
		})
		if err != nil {
			t.Fatal(err)
		}
		wantAnn := `{"ok":true,"request_id":7,"thread_id":3,"taken":true,"announcement":{"mine":true,"state":"taken","taken_at":"2026-12-19T10:00:00Z","taken_by":{"session_id":99},"taken_by_agent":null,"taken_by_session":null,"team":{"id":2,"name":"Core"},"team_id":2},"take_id":11}`
		if string(gotAnn) != wantAnn {
			t.Fatalf("got %s, want %s", gotAnn, wantAnn)
		}
	})

	t.Run("launchOffersResponseJSON empty unavailable", func(t *testing.T) {
		got, err := json.Marshal(launchOffersResponseJSON{
			Active: true, Offers: []launchOfferJSON{}, Unavailable: []launchUnavailableOfferJSON{}, HasThread: false,
		})
		if err != nil {
			t.Fatal(err)
		}
		want := `{"active":true,"offers":[],"unavailable":[],"has_thread":false}`
		if string(got) != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	})

	t.Run("adminConsoleMachineJSON, installationVerify, joinRejected, workingThreadState", func(t *testing.T) {
		gotMach, err := json.Marshal(adminConsoleMachineJSON{Name: "m1", OwnerLogin: "alice", OwnerName: "Alice", Online: false, Retired: false, LastSeenAt: nil})
		if err != nil {
			t.Fatal(err)
		}
		wantMach := `{"name":"m1","owner_login":"alice","owner_name":"Alice","online":false,"retired":false,"last_seen_at":null}`
		if string(gotMach) != wantMach {
			t.Fatalf("got %s, want %s", gotMach, wantMach)
		}

		gotVer, err := json.Marshal(apiv3.InstallationVerifyResponse{State: "merged", MergedInto: httpx.PtrOf("m2")})
		if err != nil {
			t.Fatal(err)
		}
		wantVer := `{"state":"merged","merged_into":"m2"}`
		if string(gotVer) != wantVer {
			t.Fatalf("got %s, want %s", gotVer, wantVer)
		}

		gotRej, err := json.Marshal(threadJoinRejectedJSON{OK: true, ThreadID: 4, RejectedID: 8, Warned: "bob@m1", Reason: nil})
		if err != nil {
			t.Fatal(err)
		}
		wantRej := `{"ok":true,"thread_id":4,"rejected_id":8,"warned":"bob@m1","reason":null}`
		if string(gotRej) != wantRej {
			t.Fatalf("got %s, want %s", gotRej, wantRej)
		}

		gotWork, err := json.Marshal(workingThreadStateJSON{
			HasWorkingAgent: true, Direct: false, Via: httpx.PtrOf("sub"), WorkingAgents: []string{"a@m1"},
			HasBackgroundJob: false, BackgroundJobAgents: []string{},
		})
		if err != nil {
			t.Fatal(err)
		}
		wantWork := `{"has_working_agent":true,"direct":false,"via":"sub","working_agents":["a@m1"],"has_background_job":false,"background_job_agents":[]}`
		if string(gotWork) != wantWork {
			t.Fatalf("got %s, want %s", gotWork, wantWork)
		}
	})

	t.Run("eraseMessageJSON and compactRequestJSON", func(t *testing.T) {
		gotErase, err := json.Marshal(eraseMessageJSON{
			ID: 1, ThreadID: 2, Kind: "note", Content: "", Summary: nil, ReplyTo: httpx.PtrOf(int64(9)),
			CreatedAt: "2026-12-19T10:00:00Z", Deleted: true, DeletedAt: httpx.PtrOf("2026-12-19T10:01:00Z"),
			DeletedBy: httpx.PtrOf("alice"), DeletedReason: nil, Hidden: false, HiddenAt: nil, HiddenBy: nil, AlreadyDeleted: false,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantErase := `{"id":1,"thread_id":2,"kind":"note","content":"","summary":null,"reply_to":9,"created_at":"2026-12-19T10:00:00Z","deleted":true,"deleted_at":"2026-12-19T10:01:00Z","deleted_by":"alice","deleted_reason":null,"hidden":false,"hidden_at":null,"hidden_by":null,"already_deleted":false}`
		if string(gotErase) != wantErase {
			t.Fatalf("got %s, want %s", gotErase, wantErase)
		}

		gotCompact, err := json.Marshal(compactRequestJSON{
			ID: 10, Type: "session_compact", State: "requested", SessionID: 20,
			Lane: httpx.PtrOf("human"), Reason: httpx.PtrOf("full"), HumanLine: httpx.PtrOf("75%"), Percentage: httpx.PtrOf(75),
			RequestedAt: "2026-12-19T10:00:00Z", FinishedAt: nil, Result: nil,
		})
		if err != nil {
			t.Fatal(err)
		}
		wantCompact := `{"id":10,"type":"session_compact","state":"requested","session_id":20,"lane":"human","reason":"full","human_line":"75%","percentage":75,"requested_at":"2026-12-19T10:00:00Z","finished_at":null,"result":null}`
		if string(gotCompact) != wantCompact {
			t.Fatalf("got %s, want %s", gotCompact, wantCompact)
		}
	})
}
