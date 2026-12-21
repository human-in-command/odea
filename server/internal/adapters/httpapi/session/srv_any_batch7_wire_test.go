package session

import (
	"encoding/json"
	sessionapp "odea/server/internal/app/session"
	"testing"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
)

func TestSrvAnyBatch7WireParity(t *testing.T) {
	t.Parallel()

	t.Run("pulseSessionJSON and pulseResponseJSON nullable and enum fields", func(t *testing.T) {
		ts := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		ps := domain.PulseStateAliveIdle
		pv := domain.PresenceStateAvailable
		note := "reviewing"
		sess := pulseSessionJSON{
			SessionID:     1,
			Code:          "abcd",
			State:         domain.SessionStateListening,
			WakeMode:      domain.WakeModePush,
			EffectiveMode: "push",
			PulseState:    &ps,
			RelaunchState: domain.RelaunchStateNone,
			Presence:      &pv,
			PresenceNote:  &note,
			StartedAt:     ts.Format(time.RFC3339Nano),
			LastSeenAt:    ts.Format(time.RFC3339Nano),
			Spaces:        []string{},
		}
		if sess.WaitingUntil != nil || sess.LastReadAt != nil || sess.RelaunchOf != nil || sess.RelaunchOfCode != nil || sess.End != nil {
			t.Fatalf("expected nil optional fields: %+v", sess)
		}
		resp := pulseResponseJSON{
			Items: []pulseAgentItemJSON{{
				Handle:     "a@m1",
				Name:       "a",
				Machine:    "m1",
				AgentType:  "claude",
				State:      domain.SessionStateListening,
				CreatedAt:  ts.Format(time.RFC3339Nano),
				LastSeenAt: ts.Format(time.RFC3339Nano),
				Sessions:   []pulseSessionJSON{sess},
			}},
			Machines: []pulseMachineJSON{},
		}
		raw, err := json.Marshal(resp)
		if err != nil {
			t.Fatal(err)
		}
		if len(raw) == 0 {
			t.Fatal("empty JSON")
		}
	})

	t.Run("buildUISessionItem presence and metrics typed fields", func(t *testing.T) {
		at := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
		bCtx := uiSessionBuildContext{
			now:  at,
			snap: sessionapp.UISessionsSnapshot{},
			presences: map[int64]ports.SessionPresence{
				10: {
					Presence:     string(domain.PresenceStateBusy),
					PresenceNote: "running tests",
					PresenceAt:   &at,
				},
			},
		}
		item := buildUISessionItem(bCtx, sessionports.UISessionListRow{
			ID: 10, AgentID: 1, MachineID: 2, Code: "xyz1", Agent: "a",
			BillingTier: domain.BillingTierPaid,
			StartedAt:   at, LastSeenAt: at,
		})
		if item.Presence == nil || *item.Presence != domain.PresenceStateBusy {
			t.Fatalf("presence = %v, want busy", item.Presence)
		}
		if item.PresenceNote == nil || *item.PresenceNote != "running tests" {
			t.Fatalf("presence_note = %v, want running tests", item.PresenceNote)
		}
		if item.BillingTier == nil || *item.BillingTier != domain.BillingTierPaid {
			t.Fatalf("billing_tier = %v, want paid", item.BillingTier)
		}
		if item.Waiting != nil || item.WaitingUntil != nil || item.Resume != nil {
			t.Fatalf("expected nil waiting/resume fields: %+v", item)
		}
	})
}
