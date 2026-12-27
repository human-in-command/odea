package session

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	sessionapp "odea/server/internal/app/session"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	"odea/shared/apiv3"
)

type pulseActivityTestRepo struct {
	pulseTestSessionRepo
	activityRows []sessionports.PulseSessionActivityRow
	activityErr  error
}

func (r *pulseActivityTestRepo) ListPulseSessionActivity(context.Context, int64, []int64, time.Time) ([]sessionports.PulseSessionActivityRow, error) {
	if r.activityErr != nil {
		return nil, r.activityErr
	}
	return r.activityRows, nil
}

func TestPulseHandlerIncludesSessionActivityAndHandlesReadFailure(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)

	t.Run("attaches computed activity on both PulseSession and PulseTreeNode", func(t *testing.T) {
		t.Parallel()
		repo := &pulseActivityTestRepo{
			pulseTestSessionRepo: pulseTestSessionRepo{
				agents: []sessionports.PulseAgentRow{{
					ID: 1, MachineID: 10, OwnerUserID: 42, OwnerName: "Alice",
					Name: "dev", Machine: "box", MachineKind: "machine", AgentType: "gemini",
					Handle: "dev@box", CreatedAt: now.Add(-2 * time.Hour), LastSeenAt: now,
				}},
				openSessions: []sessionports.PulseOpenSessionRow{{
					AgentID: 1, SessionID: 100, Code: "abc12", Adapter: "gemini",
					StartedAt: now.Add(-2 * time.Hour), LastSeenAt: now, WakeMode: domain.WakeModePush,
				}},
			},
			activityRows: []sessionports.PulseSessionActivityRow{{
				SessionID:              100,
				OpenThreads:            3,
				ActiveOpenThreads:      2,
				Interlocutors:          4,
				MessagesSent:           10,
				MessagesReceived:       14,
				WindowMessagesSent:     3,
				WindowMessagesReceived: 6,
			}},
		}
		h := NewHandler(Deps{
			Sessions: sessionapp.NewService(nil, sessionapp.Stores{Pulse: repo}, nil, nil, "test"),
			Reads:    &httpx.ReadModel{Clock: fixedClock{now: now}},
			Clock:    fixedClock{now: now},
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v3/pulse", nil)
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{UserID: 42, Kind: domain.ActorOperator}))
		rec := httptest.NewRecorder()
		h.handlePulseParity(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200: %s", rec.Code, rec.Body.String())
		}
		var resp apiv3.PulseResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if len(resp.Items) != 1 || len(resp.Items[0].Sessions) != 1 {
			t.Fatalf("unexpected items: %+v", resp.Items)
		}
		sessAct := resp.Items[0].Sessions[0].Activity
		if sessAct == nil {
			t.Fatal("expected PulseSession.Activity to be populated")
		}
		if sessAct.OpenThreads != 3 || sessAct.ActiveOpenThreads != 2 || sessAct.Interlocutors != 4 || sessAct.MessagesPerHour != 9.0 {
			t.Fatalf("unexpected session activity: %+v", sessAct)
		}
		if len(resp.Trees) != 1 || len(resp.Trees[0].Roots) != 1 || resp.Trees[0].Roots[0].Activity == nil {
			t.Fatalf("expected PulseTreeNode.Activity to be populated: %+v", resp.Trees)
		}
		if *resp.Trees[0].Roots[0].Activity != *sessAct {
			t.Fatalf("tree activity %+v != session activity %+v", resp.Trees[0].Roots[0].Activity, sessAct)
		}
	})

	t.Run("records UnreadPartSessionActivity on query error without failing pulse", func(t *testing.T) {
		t.Parallel()
		repo := &pulseActivityTestRepo{
			pulseTestSessionRepo: pulseTestSessionRepo{
				agents: []sessionports.PulseAgentRow{{
					ID: 1, MachineID: 10, OwnerUserID: 42, OwnerName: "Alice",
					Name: "dev", Machine: "box", MachineKind: "machine", AgentType: "gemini",
					Handle: "dev@box", CreatedAt: now.Add(-time.Hour), LastSeenAt: now,
				}},
				openSessions: []sessionports.PulseOpenSessionRow{{
					AgentID: 1, SessionID: 100, Code: "abc12", Adapter: "gemini",
					StartedAt: now.Add(-time.Hour), LastSeenAt: now, WakeMode: domain.WakeModePush,
				}},
			},
			activityErr: errors.New("activity query failed"),
		}
		h := NewHandler(Deps{
			Sessions: sessionapp.NewService(nil, sessionapp.Stores{Pulse: repo}, nil, nil, "test"),
			Reads:    &httpx.ReadModel{Clock: fixedClock{now: now}},
			Clock:    fixedClock{now: now},
		})
		req := httptest.NewRequest(http.MethodGet, "/api/v3/pulse", nil)
		req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{}, domain.Actor{UserID: 42, Kind: domain.ActorOperator}))
		rec := httptest.NewRecorder()
		h.handlePulseParity(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want 200", rec.Code)
		}
		var resp apiv3.PulseResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal: %v", err)
		}
		if !slices.Contains(resp.Unread, apiv3.UnreadPartSessionActivity) {
			t.Fatalf("Unread = %v, want %q", resp.Unread, apiv3.UnreadPartSessionActivity)
		}
		if resp.Items[0].Sessions[0].Activity != nil {
			t.Fatalf("expected nil Activity on read failure, got %+v", resp.Items[0].Sessions[0].Activity)
		}
	})
}

type fixedClock struct{ now time.Time }

func (c fixedClock) Now() time.Time { return c.now }
