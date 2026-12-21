package httpapi

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/app"
	"odea/server/internal/domain"
)

func TestNormalizeSystemEventDocumentEnglishAndFrench(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name      string
		event     string
		raw       any
		content   string
		causedBy  string
		wantEvent string
		wantQui   string
		wantTitre string
		check     func(t *testing.T, d map[string]any)
	}{
		{
			name:      "english deposited without event_data",
			event:     "document",
			content:   `Document "Architecture notes" deposited by api-core-gemini@host-a`,
			wantEvent: "document",
			wantQui:   "api-core-gemini@host-a",
			wantTitre: "Architecture notes",
		},
		{
			name:      "english deposited by guest without event_data",
			event:     "document",
			content:   `Document "External review" deposited by guest reviewer-1`,
			wantEvent: "document",
			wantQui:   "reviewer-1",
			wantTitre: "External review",
		},
		{
			name:      "english updated version without event_data",
			event:     "document",
			content:   `api-core-gemini@host-a updated "Architecture notes" (v2)`,
			wantEvent: "document",
			wantQui:   "api-core-gemini@host-a",
			wantTitre: "Architecture notes",
			check: func(t *testing.T, d map[string]any) {
				if d["version"] != float64(2) {
					t.Fatalf("expected version 2, got %#v", d["version"])
				}
			},
		},
		{
			name:      "english added files without event_data",
			event:     "document",
			content:   `api-core-gemini@host-a added 3 files to "Review deck"`,
			wantEvent: "document",
			wantQui:   "api-core-gemini@host-a",
			wantTitre: "Review deck",
			check: func(t *testing.T, d map[string]any) {
				if d["files"] != float64(3) {
					t.Fatalf("expected files=3, got %#v", d["files"])
				}
			},
		},
		{
			name:      "english deck opened without event_data",
			event:     "document",
			content:   `Deck "Sprint review" opened by api-core-gemini@host-a`,
			wantEvent: "document",
			wantQui:   "api-core-gemini@host-a",
			wantTitre: "Sprint review",
			check: func(t *testing.T, d map[string]any) {
				if d["deck"] != true {
					t.Fatalf("expected deck=true, got %#v", d["deck"])
				}
			},
		},
		{
			name:      "english finished archived restored pinned unpinned deleted feedback",
			event:     "document",
			content:   `operator-a@odea sent feedback on "Sprint review" (2 kept, 1 rejected) — odea deck read 1 2`,
			wantEvent: "document",
			wantQui:   "operator-a@odea",
			wantTitre: "Sprint review",
			check: func(t *testing.T, d map[string]any) {
				if d["feedback"] != true {
					t.Fatalf("expected feedback=true, got %#v", d["feedback"])
				}
				if d["summary"] != "2 kept, 1 rejected" {
					t.Fatalf("expected summary, got %#v", d["summary"])
				}
			},
		},
		{
			name:      "legacy french deposited without event_data",
			event:     "document",
			content:   `Document « Plan de migration » déposé par api-core-claude@host-a`,
			wantEvent: "document",
			wantQui:   "api-core-claude@host-a",
			wantTitre: "Plan de migration",
		},
		{
			name:      "legacy french updated without event_data",
			event:     "document",
			content:   `api-core-claude@host-a a mis à jour « Plan de migration » (v4)`,
			wantEvent: "document",
			wantQui:   "api-core-claude@host-a",
			wantTitre: "Plan de migration",
			check: func(t *testing.T, d map[string]any) {
				if d["version"] != float64(4) {
					t.Fatalf("expected version 4, got %#v", d["version"])
				}
			},
		},
		{
			name:      "legacy french added files without event_data",
			event:     "document",
			content:   `api-core-claude@host-a a ajouté 2 fichiers à « Revue UX »`,
			wantEvent: "document",
			wantQui:   "api-core-claude@host-a",
			wantTitre: "Revue UX",
			check: func(t *testing.T, d map[string]any) {
				if d["files"] != float64(2) {
					t.Fatalf("expected files=2, got %#v", d["files"])
				}
			},
		},
		{
			name:      "stored french event_data is read",
			event:     "document",
			raw:       map[string]any{"qui": "api-core-claude@host-a", "titre": "Spec", "travail": true},
			content:   "ignored",
			wantEvent: "document",
			wantQui:   "api-core-claude@host-a",
			wantTitre: "Spec",
			check: func(t *testing.T, d map[string]any) {
				if d["deck"] != true {
					t.Fatalf("expected deck=true, got %#v", d["deck"])
				}
			},
		},
		{
			name:      "unparseable document falls back cleanly to empty event",
			event:     "document",
			content:   "Some unstructured document notice",
			wantEvent: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ev, data := httpx.NormalizeSystemEvent(tc.event, tc.raw, tc.content, tc.causedBy)
			if ev != tc.wantEvent {
				t.Fatalf("event = %q, want %q (data=%#v)", ev, tc.wantEvent, data)
			}
			if tc.wantEvent == "" {
				if data != nil {
					t.Fatalf("expected nil data on fallback, got %#v", data)
				}
				return
			}
			if got := actorName(data); got != tc.wantQui {
				t.Fatalf("actor.name = %#v, want %q", got, tc.wantQui)
			}
			if data["title"] != tc.wantTitre {
				t.Fatalf("title = %#v, want %q", data["title"], tc.wantTitre)
			}
			if tc.check != nil {
				tc.check(t, data)
			}
		})
	}
}

func TestNormalizeSystemEventLifecycleAndParticipants(t *testing.T) {
	t.Parallel()

	t.Run("opened uses causedByHandle when content omits actor", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("opened", nil, "Thread opened: Weekly sync", "api-core-gemini@host-a")
		if ev != "opened" || actorName(d) != "api-core-gemini@host-a" {
			t.Fatalf("got (%q, %#v)", ev, d)
		}
	})

	t.Run("goal maps english keys from UI actions", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("goal", map[string]any{"goal": "Ship parity"}, "Thread goal set: Ship parity", "operator@odea")
		if ev != "goal" || actorName(d) != "operator@odea" || d["goal"] != "Ship parity" {
			t.Fatalf("got (%q, %#v)", ev, d)
		}
	})

	t.Run("renamed maps english old/new keys and rejects access change", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("renamed", map[string]any{"old": "Old", "new": "New"}, `Thread renamed to "New" by operator.`, "operator@odea")
		if ev != "renamed" || actorName(d) != "operator@odea" || d["old"] != "Old" || d["new"] != "New" {
			t.Fatalf("got (%q, %#v)", ev, d)
		}

		// Access changes are not handled by the client's renamed template, so fall back to raw content.
		ev2, d2 := httpx.NormalizeSystemEvent("renamed", map[string]any{"qui": "operator@odea", "acces": "libre"}, "operator@odea set the thread to open-access", "")
		if ev2 != "" || d2 != nil {
			t.Fatalf("expected fallback for acces rename, got (%q, %#v)", ev2, d2)
		}
	})

	t.Run("reopened keeps its optional reason", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("reopened", map[string]any{"reason": "Need follow-up"}, "Thread reopened: Need follow-up", "operator@odea")
		if ev != "reopened" || actorName(d) != "operator@odea" || d["reason"] != "Need follow-up" {
			t.Fatalf("got (%q, %#v)", ev, d)
		}

		// The reason is optional: without one the line still names who reopened.
		ev2, d2 := httpx.NormalizeSystemEvent("reopened", nil, "Thread reopened.", "operator@odea")
		if ev2 != "reopened" || actorName(d2) != "operator@odea" || d2["reason"] != nil {
			t.Fatalf("expected a line without reason, got (%q, %#v)", ev2, d2)
		}
	})

	t.Run("left names who left and why", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("left", nil, "api-core-gemini@host-a left the thread — reason: done", "")
		if ev != "left" {
			t.Fatalf("expected left, got %q", ev)
		}
		if d["who"] != "api-core-gemini@host-a" {
			t.Fatalf("expected who=api-core-gemini@host-a, got %#v", d["who"])
		}
		if d["reason"] != "done" {
			t.Fatalf("expected reason=done, got %#v", d["reason"])
		}
	})

	t.Run("invited parses Go messaging service join line with causedByHandle", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("invited", nil, "worker-claude@host-b joined the thread.", "api-core-gemini@host-a")
		if ev != "invited" || d["invitee"] != "worker-claude@host-b" || actorName(d) != "api-core-gemini@host-a" {
			t.Fatalf("got (%q, %#v)", ev, d)
		}
	})

	t.Run("removed handles Go format and worker availability expiry", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("removed", nil, "api-core-gemini@host-a removed worker-claude@host-b from the thread.", "")
		if ev != "removed" || actorName(d) != "api-core-gemini@host-a" || d["removed"] != "worker-claude@host-b" {
			t.Fatalf("got (%q, %#v)", ev, d)
		}

		ev2, d2 := httpx.NormalizeSystemEvent("removed", map[string]any{
			"by":      "availability",
			"removed": "worker-claude@host-b",
			"team":    "core",
			"owner":   "operator",
		}, "worker-claude@host-b is no longer available to team core (availability expired).", "")
		if ev2 != "removed" || d2["cause"] != "availability" || d2["removed"] != "worker-claude@host-b" || d2["team"] != "core" {
			t.Fatalf("got (%q, %#v)", ev2, d2)
		}
	})

	t.Run("gateway worker events map to the gateway detail", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("removed", map[string]any{
			"by":           "gateway",
			"who":          "guest-1",
			"stage":        "expired",
			"never_joined": true,
		}, `Guest gateway "guest-1" expired before the guest joined.`, "")
		if ev != "removed" || d["cause"] != "gateway" || gw(d)["step"] != "expired" || d["removed"] != "guest-1" || gw(d)["never_joined"] != true {
			t.Fatalf("got (%q, %#v)", ev, d)
		}

		ev2, d2 := httpx.NormalizeSystemEvent("invited", map[string]any{
			"by":    "gateway",
			"who":   "guest-1",
			"stage": "soon",
		}, `Guest gateway "guest-1" expires in 15 min.`, "")
		if ev2 != "invited" || d2["cause"] != "gateway" || gw(d2)["step"] != "soon" || gw(d2)["in"] != "15 min" {
			t.Fatalf("got (%q, %#v)", ev2, d2)
		}
	})

	t.Run("wake, block_status, question_closed, request_withdrawn, launch_failed", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("wake", map[string]any{"what": "occurrence", "n": 2, "text": "Check status", "who": "operator@odea"}, "Wake-up #2 (set by operator@odea): Check status", "")
		if ev != "wake" || d["number"] != float64(2) || d["text"] != "Check status" {
			t.Fatalf("wake occurrence got (%q, %#v)", ev, d)
		}

		evW, dW := httpx.NormalizeSystemEvent("wake", nil, "Wakeup #3 withdrawn.", "operator@odea")
		if evW != "wake" || dW["what"] != "stop" || dW["number"] != float64(3) || dW["reason"] != "withdrawn" {
			t.Fatalf("wake withdrawn got (%q, %#v)", evW, dW)
		}

		evB, dB := httpx.NormalizeSystemEvent("block_status", nil, `operator@odea marked "Intro paragraph": Kept (block 1 of "Spec")`, "")
		if evB != "block_status" || actorName(dB) != "operator@odea" || dB["excerpt"] != "Intro paragraph" || dB["label"] != "Kept" {
			t.Fatalf("block_status got (%q, %#v)", evB, dB)
		}

		evQ, dQ := httpx.NormalizeSystemEvent("question_closed", map[string]any{"request_id": 42}, "Question #42 closed by operator@odea: obsolete", "")
		if evQ != "question_closed" || actorName(dQ) != "operator@odea" || dQ["request_id"] != float64(42) {
			t.Fatalf("question_closed got (%q, %#v)", evQ, dQ)
		}

		evR, dR := httpx.NormalizeSystemEvent("request_withdrawn", nil, "api-core-gemini@host-a withdrew request #99 — reason: superseded", "")
		if evR != "request_withdrawn" || actorName(dR) != "api-core-gemini@host-a" || dR["request_id"] != float64(99) || dR["reason"] != "superseded" {
			t.Fatalf("request_withdrawn got (%q, %#v)", evR, dR)
		}

		evL, dL := httpx.NormalizeSystemEvent("launch_failed", map[string]any{"action": 7, "reason": "timeout", "machine": "host-a"}, "Spawn #7 failed on host-a: timeout.", "")
		if evL != "launch_failed" || dL["reason"] != "timeout" || dL["machine"] != "host-a" {
			t.Fatalf("launch_failed got (%q, %#v)", evL, dL)
		}
	})
}

func TestBuildMessagesPageJSONSystemEventParity(t *testing.T) {
	t.Parallel()

	rt := &Router{}
	now := time.Date(2026, 12, 2, 15, 0, 0, 0, time.UTC)
	page := app.MessagePage{
		Items: []domain.Message{
			{
				ID:        1,
				ThreadID:  10,
				Kind:      domain.MessageKindSystem,
				Content:   `Document "Parity Report" deposited by api-core-gemini@host-a`,
				Event:     "document",
				CreatedAt: now,
			},
			{
				ID:        2,
				ThreadID:  10,
				Kind:      domain.MessageKindSystem,
				Content:   "Unstructured document line",
				Event:     "document",
				CreatedAt: now,
			},
			{
				ID:        3,
				ThreadID:  10,
				Kind:      domain.MessageKindSystem,
				Content:   "api-core-gemini@host-a left the thread.",
				Event:     "left",
				CreatedAt: now,
			},
		},
		Total: 3,
	}

	raw, err := json.Marshal(rt.buildMessagesPageJSON(context.Background(), domain.Actor{Kind: domain.ActorOperator, UserID: 1}, 10, page))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Items []map[string]any `json:"items"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		t.Fatal(err)
	}
	items := resp.Items
	if len(items) != 3 {
		t.Fatalf("expected 3 items, got %#v", items)
	}

	// Item 0: parsed document event with structured qui + titre.
	if items[0]["event"] != "document" {
		t.Fatalf("item[0].event = %#v, want document", items[0]["event"])
	}
	ed0, ok := items[0]["event_data"].(map[string]any)
	if !ok || actorName(ed0) != "api-core-gemini@host-a" || ed0["title"] != "Parity Report" {
		t.Fatalf("item[0].event_data = %#v", items[0]["event_data"])
	}

	// Item 1: unparseable document event omits event and event_data for safe raw content fallback.
	if _, hasEvent := items[1]["event"]; hasEvent {
		t.Fatalf("item[1] should omit event on fallback, got %#v", items[1]["event"])
	}
	if _, hasData := items[1]["event_data"]; hasData {
		t.Fatalf("item[1] should omit event_data on fallback, got %#v", items[1]["event_data"])
	}

	// Item 2: left event names who left.
	if items[2]["event"] != "left" {
		t.Fatalf("item[2].event = %#v, want left", items[2]["event"])
	}
	ed2, ok := items[2]["event_data"].(map[string]any)
	if !ok {
		t.Fatalf("item[2].event_data = %#v", items[2]["event_data"])
	}
	if ed2["who"] != "api-core-gemini@host-a" {
		t.Fatalf("item[2].event_data.who = %#v", ed2["who"])
	}
}

func TestNormalizeSystemEventLegacyFallbacksWithoutRegex(t *testing.T) {
	t.Parallel()

	t.Run("closed by with conclusion and creator marker", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("closed", nil, "Thread closed by operator@odea. Conclusion: shipped", "")
		if ev != "closed" || actorName(d) != "operator@odea" || d["conclusion"] != "shipped" {
			t.Fatalf("got (%q, %#v)", ev, d)
		}
		ev2, d2 := httpx.NormalizeSystemEvent("fermeture", nil, "Fil fermé par chef@h, pas son créateur (absent). Conclusion : livré", "")
		if ev2 != "closed" || actorName(d2) != "chef@h" || d2["conclusion"] != "livré" {
			t.Fatalf("FR creator marker got (%q, %#v)", ev2, d2)
		}
	})

	t.Run("closed cold extracts days in both languages", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("closed_cold", nil, "Thread closed after no message for 21 d (inactivity).", "")
		if ev != "closed_cold" || d["days"] != float64(21) {
			t.Fatalf("EN got (%q, %#v)", ev, d)
		}
		ev2, d2 := httpx.NormalizeSystemEvent("fermeture_froid", nil, "Fil fermé : aucun message depuis 14 j.", "")
		if ev2 != "closed_cold" || d2["days"] != float64(14) {
			t.Fatalf("FR got (%q, %#v)", ev2, d2)
		}
	})

	t.Run("renamed thread with arrow in both languages", func(t *testing.T) {
		ev, d := httpx.NormalizeSystemEvent("renamed", nil, `Thread renamed by operator@odea: "Old" -> "New"`, "")
		if ev != "renamed" || d["old"] != "Old" || d["new"] != "New" || actorName(d) != "operator@odea" {
			t.Fatalf("EN got (%q, %#v)", ev, d)
		}
		ev2, d2 := httpx.NormalizeSystemEvent("renommage", nil, `Fil renommé par chef@h : « Ancien » → « Nouveau »`, "")
		if ev2 != "renamed" || d2["old"] != "Ancien" || d2["new"] != "Nouveau" {
			t.Fatalf("FR got (%q, %#v)", ev2, d2)
		}
	})

	t.Run("launch family fallbacks", func(t *testing.T) {
		_, d := httpx.NormalizeSystemEvent("launch", nil, `Spawn requested by operator@odea: action #4, role "dev"`, "")
		if actorName(d) != "operator@odea" || d["role"] != "dev" {
			t.Fatalf("launch got %#v", d)
		}
		_, d2 := httpx.NormalizeSystemEvent("launch_done", nil, "Session spawned on host-b (claude)", "")
		if d2["machine"] != "host-b" {
			t.Fatalf("launch_done got %#v", d2)
		}
		_, d3 := httpx.NormalizeSystemEvent("lancement_echec", nil, "Lancement #9 échoué sur host-c : quota épuisé.", "")
		if d3["machine"] != "host-c" || d3["reason"] != "quota épuisé" {
			t.Fatalf("launch_failed FR got %#v", d3)
		}
	})

	t.Run("end family fallbacks", func(t *testing.T) {
		_, d := httpx.NormalizeSystemEvent("end_requested", nil, "Termination requested by operator@odea for session abcde (action #12)", "")
		if actorName(d) != "operator@odea" || d["session"] != "abcde" {
			t.Fatalf("end_requested got %#v", d)
		}
		_, d2 := httpx.NormalizeSystemEvent("end_failed", nil, "Termination of session abcde failed: busy (action #13)", "")
		if d2["session"] != "abcde" || d2["reason"] != "busy" {
			t.Fatalf("end_failed got %#v", d2)
		}
	})

	t.Run("mandate and wake fallbacks", func(t *testing.T) {
		_, d := httpx.NormalizeSystemEvent("mandat", nil, "Mandat : cheffe@h parle désormais pour l'équipe", "")
		if actorName(d) != "cheffe@h" {
			t.Fatalf("mandate got %#v", d)
		}
		_, d2 := httpx.NormalizeSystemEvent("wake", nil, "⏰ Wake-up #5 set by operator@odea: Vérifier la CI — chaque heure", "")
		if d2["number"] != float64(5) || d2["what"] != "set" || d2["text"] != "Vérifier la CI" || d2["cadence"] != "chaque heure" {
			t.Fatalf("wake set got %#v", d2)
		}
		_, d3 := httpx.NormalizeSystemEvent("wake", nil, "Wakeup #6 stopped (obsolete).", "")
		if d3["what"] != "stop" || d3["reason"] != "obsolete" {
			t.Fatalf("wake stop got %#v", d3)
		}
	})

	t.Run("block remark and document remark fallbacks", func(t *testing.T) {
		_, d := httpx.NormalizeSystemEvent("block_remark", nil, `operator@odea wrote a remark on "Intro" (block 2 of "Spec")`, "")
		if actorName(d) != "operator@odea" || d["excerpt"] != "Intro" || d["block_id"] != float64(2) || d["title"] != "Spec" {
			t.Fatalf("block_remark got %#v", d)
		}
		_, d2 := httpx.NormalizeSystemEvent("document_remarque", nil, `chef@h a écrit une remarque sur « Plan »`, "")
		if actorName(d2) != "chef@h" || d2["title"] != "Plan" {
			t.Fatalf("document_remark got %#v", d2)
		}
	})

	t.Run("structured event_data wins over prose", func(t *testing.T) {
		_, d := httpx.NormalizeSystemEvent("closed", map[string]any{"qui": "structured@h", "conclusion": "real"},
			"Thread closed by prose@odea. Conclusion: prose", "")
		if actorName(d) != "structured@h" || d["conclusion"] != "real" {
			t.Fatalf("structured priority got %#v", d)
		}
	})
}

// actorName is the name of the actor an event's data carries.
func actorName(d map[string]any) string {
	a, _ := d["actor"].(map[string]any)
	n, _ := a["name"].(string)
	return n
}

// gw is the gateway detail of an event's data.
func gw(d map[string]any) map[string]any {
	g, _ := d["gateway"].(map[string]any)
	return g
}
