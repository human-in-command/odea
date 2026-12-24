package messaging

import (
	"bytes"
	"encoding/json"
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
	"testing"
)

func TestSrvAnyBatch4WireParity(t *testing.T) {
	t.Run("announcementTaken and released keep byte output", func(t *testing.T) {
		taken := announcementTakenJSON{
			State:     domain.AnnouncementStateDone,
			TakenBy:   "bob",
			TakenAt:   "2026-12-19T10:00:00Z",
			Team:      httpx.AnnouncementTeamJSON{ID: 7, Name: "support"},
			SessionID: httpx.PtrOf(int64(3)),
			Mine:      true,
		}
		got, err := json.Marshal(taken)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"state":"done","taken_by":"bob","taken_at":"2026-12-19T10:00:00Z","team":{"id":7,"name":"support"},"session_id":3,"mine":true}`
		if string(got) != want {
			t.Fatalf("announcementTaken = %s, want %s", got, want)
		}

		releasedNil := announcementReleasedJSON{
			State: domain.AnnouncementStateActive,
			Team:  httpx.AnnouncementTeamJSON{ID: 1, Name: "t"},
			Mine:  false,
		}
		gotNil, err := json.Marshal(releasedNil)
		if err != nil {
			t.Fatal(err)
		}
		wantNil := `{"state":"active","released_at":null,"team":{"id":1,"name":"t"},"mine":false}`
		if string(gotNil) != wantNil {
			t.Fatalf("announcementReleased nil = %s, want %s", gotNil, wantNil)
		}

		releasedSet := announcementReleasedJSON{
			State:      domain.AnnouncementStateDone,
			ReleasedAt: httpx.PtrOf("2026-12-19T11:00:00Z"),
			Team:       httpx.AnnouncementTeamJSON{ID: 1, Name: "t"},
			Mine:       false,
		}
		gotSet, err := json.Marshal(releasedSet)
		if err != nil {
			t.Fatal(err)
		}
		wantSet := `{"state":"done","released_at":"2026-12-19T11:00:00Z","team":{"id":1,"name":"t"},"mine":false}`
		if string(gotSet) != wantSet {
			t.Fatalf("announcementReleased set = %s, want %s", gotSet, wantSet)
		}
	})

	t.Run("leaveThreadPayload and recipientStatusJSON nullable fields", func(t *testing.T) {
		leaveNil := leaveThreadPayload{
			ThreadID:        1,
			Removed:         "alice",
			SystemMessageID: 9,
		}
		gotNil, err := json.Marshal(leaveNil)
		if err != nil {
			t.Fatal(err)
		}
		wantNil := `{"thread_id":1,"removed":"alice","reason":null,"system_message_id":9}`
		if string(gotNil) != wantNil {
			t.Fatalf("leaveThread nil = %s, want %s", gotNil, wantNil)
		}

		leaveSet := leaveThreadPayload{
			ThreadID:        1,
			Removed:         "alice",
			Reason:          httpx.PtrOf("bye"),
			SystemMessageID: 9,
		}
		gotSet, err := json.Marshal(leaveSet)
		if err != nil {
			t.Fatal(err)
		}
		wantSet := `{"thread_id":1,"removed":"alice","reason":"bye","system_message_id":9}`
		if string(gotSet) != wantSet {
			t.Fatalf("leaveThread set = %s, want %s", gotSet, wantSet)
		}

		recipNil := recipientStatusJSON{
			Handle:            "a",
			State:             "active",
			Live:              true,
			Line:              "l",
			SessionsOpen:      1,
			SessionsListening: 2,
		}
		gotNil, err = json.Marshal(recipNil)
		if err != nil {
			t.Fatal(err)
		}
		wantNil = `{"handle":"a","session_code":null,"state":"active","live":true,"line":"l","sessions_open":1,"sessions_listening":2,"last_seen_at":null}`
		if string(gotNil) != wantNil {
			t.Fatalf("recipientStatus nil = %s, want %s", gotNil, wantNil)
		}

		recipSet := recipientStatusJSON{
			Handle:            "a",
			SessionCode:       httpx.PtrOf("sc"),
			State:             "active",
			Live:              true,
			Line:              "l",
			SessionsOpen:      1,
			SessionsListening: 2,
			LastSeenAt:        httpx.PtrOf("2026-12-19T10:00:00Z"),
		}
		gotSet, err = json.Marshal(recipSet)
		if err != nil {
			t.Fatal(err)
		}
		wantSet = `{"handle":"a","session_code":"sc","state":"active","live":true,"line":"l","sessions_open":1,"sessions_listening":2,"last_seen_at":"2026-12-19T10:00:00Z"}`
		if string(gotSet) != wantSet {
			t.Fatalf("recipientStatus set = %s, want %s", gotSet, wantSet)
		}
	})

	t.Run("wakeupJSON keeps byte output", func(t *testing.T) {
		w := wakeupJSON{
			ID:              1,
			ThreadID:        2,
			Number:          3,
			Body:            "check",
			FirstFireAt:     "2026-12-19T09:00:00Z",
			FirstAtTime:     "09:00",
			IntervalSeconds: httpx.PtrOf(300),
			Days:            httpx.PtrOf("mon"),
			EndsAt:          "2026-12-20T09:00:00Z",
			NextFireAt:      httpx.PtrOf("2026-12-19T09:05:00Z"),
			NextAt:          httpx.PtrOf("09:05"),
			NextLabel:       httpx.PtrOf("next"),
			FireCount:       0,
			Times:           1,
			MaxTimes:        5,
			MaxFires:        5,
			Cadence:         "fixed",
			EndLabel:        "end",
			FinishedLabel:   httpx.PtrOf("fin"),
			LastFiredAt:     httpx.PtrOf("2026-12-19T09:00:00Z"),
			LastAtTime:      httpx.PtrOf("09:00"),
			SetBy:           httpx.PtrOf("alice"),
			SetAt:           "2026-12-19T08:00:00Z",
			SetOn:           "2026-12-19",
			State:           "active",
			EndReason:       httpx.PtrOf("done"),
			FinishedAt:      httpx.PtrOf("2026-12-19T09:30:00Z"),
		}
		got, err := json.Marshal(w)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"id":1,"thread_id":2,"number":3,"body":"check","first_fire_at":"2026-12-19T09:00:00Z","first_at_time":"09:00","interval_seconds":300,"days":"mon","ends_at":"2026-12-20T09:00:00Z","next_fire_at":"2026-12-19T09:05:00Z","next_at":"09:05","next_label":"next","fire_count":0,"times":1,"max_times":5,"max_fires":5,"cadence":"fixed","end_label":"end","finished_label":"fin","last_fired_at":"2026-12-19T09:00:00Z","last_at_time":"09:00","set_by":"alice","withdrawn_by":null,"set_at":"2026-12-19T08:00:00Z","set_on":"2026-12-19","state":"active","end_reason":"done","finished_at":"2026-12-19T09:30:00Z"}`
		if string(got) != want {
			t.Fatalf("wakeupJSON = %s, want %s", got, want)
		}
	})

	t.Run("reactionResultJSON keeps byte output", func(t *testing.T) {
		r := reactionResultJSON{
			ThreadID:  1,
			MessageID: 2,
			Emoji:     "+1",
			Label:     "plus one",
			Set:       true,
			Change:    false,
			Changed:   true,
			Action:    "added",
			Notified:  false,
			Reactions: []httpx.ReactionGroupJSON{
				{
					Emoji:  "+1",
					Label:  "plus one",
					Count:  1,
					Actors: []string{"alice"},
					Who: []httpx.ReactionWhoJSON{
						{Name: "Alice", Me: true},
					},
					Mine: true,
				},
			},
		}
		got, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"thread_id":1,"message_id":2,"emoji":"+1","label":"plus one","set":true,"change":false,"changed":true,"action":"added","notified":false,"reactions":[{"emoji":"+1","label":"plus one","count":1,"actors":["alice"],"who":[{"name":"Alice","me":true}],"mine":true}]}`
		if string(got) != want {
			t.Fatalf("reactionResultJSON = %s, want %s", got, want)
		}
	})

	t.Run("threadDetailPresence sealed interface", func(t *testing.T) {
		var sessionPres threadDetailPresence = presenceString("online")
		got, err := json.Marshal(sessionPres)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != `"online"` {
			t.Fatalf("session presence = %s, want %q", got, "online")
		}

		var humanPres threadDetailPresence = threadDetailUserPresence{&httpx.UiUserPresence{
			State:      "online",
			LastSeenAt: httpx.PtrOf("2026-12-19T10:00:00Z"),
			SinceS:     httpx.PtrOf(int64(42)),
			Online:     true,
		}}
		got, err = json.Marshal(humanPres)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"state":"online","last_seen_at":"2026-12-19T10:00:00Z","since_s":42,"online":true}`
		if string(got) != want {
			t.Fatalf("human presence = %s, want %s", got, want)
		}
	})

	t.Run("messageSecretResponse state stays pending/erased on the wire", func(t *testing.T) {
		pending := messageSecretResponse{
			ErasedAt:   nil,
			ExpiresAt:  "2026-12-19T11:00:00Z",
			Received:   1,
			Recipients: 2,
			State:      domain.MessageSecretStatePending,
		}
		got, err := json.Marshal(pending)
		if err != nil {
			t.Fatal(err)
		}
		want := `{"erased_at":null,"expires_at":"2026-12-19T11:00:00Z","reason":null,"received":1,"recipients":2,"state":"pending"}`
		if string(got) != want {
			t.Fatalf("pending secret = %s, want %s", got, want)
		}

		erased := messageSecretResponse{
			ErasedAt:   httpx.PtrOf("2026-12-19T10:30:00Z"),
			ExpiresAt:  "2026-12-19T11:00:00Z",
			Reason:     httpx.PtrOf("timeout"),
			Received:   1,
			Recipients: 2,
			State:      domain.MessageSecretStateErased,
		}
		got, err = json.Marshal(erased)
		if err != nil {
			t.Fatal(err)
		}
		want = `{"erased_at":"2026-12-19T10:30:00Z","expires_at":"2026-12-19T11:00:00Z","reason":"timeout","received":1,"recipients":2,"state":"erased"}`
		if string(got) != want {
			t.Fatalf("erased secret = %s, want %s", got, want)
		}
	})

	t.Run("canonicalRawJSON treats JSON null as absent on omitempty fields", func(t *testing.T) {
		got := httpx.CanonicalRawJSON([]byte(`null`))
		if got != nil {
			t.Fatalf("canonicalRawJSON(null) = %v, want nil", got)
		}

		item := messageItemResponse{
			ID:        1,
			ThreadID:  2,
			Kind:      domain.MessageKindMessage,
			Content:   "hi",
			EventData: httpx.ServedEventData(got),
		}
		marshalled, err := json.Marshal(item)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(marshalled, []byte(`"event_data"`)) {
			t.Fatalf("event_data should be omitted when null, got %s", marshalled)
		}
	})
}
