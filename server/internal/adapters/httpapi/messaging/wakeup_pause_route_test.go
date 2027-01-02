package messaging

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

type wakeupPauseRouteTx struct{ ports.TxManager }

func (wakeupPauseRouteTx) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type wakeupPauseRouteRepo struct {
	wakeup domain.Wakeup
}

func (r *wakeupPauseRouteRepo) ReadWakeupPauseContext(context.Context, int64, int, int64, *int64) (messagingports.WakeupPauseContext, error) {
	return messagingports.WakeupPauseContext{OwnerUserID: 7}, nil
}

func (r *wakeupPauseRouteRepo) PauseWakeup(_ context.Context, _ int64, _ int, _ domain.SeatKey, now time.Time) (domain.Wakeup, error) {
	at := now
	r.wakeup.PausedAt = &at
	return r.wakeup, nil
}

func (r *wakeupPauseRouteRepo) ResumeWakeup(_ context.Context, _ int64, _ int, _ time.Time, _ *time.Location) (domain.Wakeup, *domain.MissedWakeupNotice, error) {
	r.wakeup.PausedAt = nil
	r.wakeup.PausedBySeat = ""
	return r.wakeup, nil, nil
}

func TestPauseAndResumeWakeupRoutesMaskForeignAgents(t *testing.T) {
	t.Parallel()
	clk := ports.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	due := clk.Now().Add(time.Hour)

	for _, tc := range []struct {
		label      string
		wakeup     domain.Wakeup
		withReads  bool
		wantSetBy  *string
		wantNoLeak string
	}{
		{
			label: "foreign owner agent is masked",
			wakeup: domain.Wakeup{
				ThreadID: 10, Number: 1, State: string(domain.WakeupStateActive),
				Body: "Check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: clk.Now(),
				SetByAgent: 12, SetByName: "x", SetByMachine: "m9", SetByType: "codex",
			},
			withReads:  true,
			wantSetBy:  httpx.PtrOf("Pub"),
			wantNoLeak: "x@m9",
		},
		{
			label: "own agent keeps full handle",
			wakeup: domain.Wakeup{
				ThreadID: 10, Number: 1, State: string(domain.WakeupStateActive),
				Body: "Check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: clk.Now(),
				SetByAgent: 11, SetByName: "a", SetByMachine: "m1", SetByType: "claude",
			},
			withReads: true,
			wantSetBy: httpx.PtrOf("a@m1"),
		},
		{
			label: "unreadable agent is omitted rather than leaked",
			wakeup: domain.Wakeup{
				ThreadID: 10, Number: 1, State: string(domain.WakeupStateActive),
				Body: "Check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: clk.Now(),
				SetByAgent: 99, SetByName: "secret", SetByMachine: "private-box", SetByType: "codex",
			},
			withReads:  true,
			wantSetBy:  nil,
			wantNoLeak: "secret@private-box",
		},
		{
			label: "missing read model omits set_by rather than leaking",
			wakeup: domain.Wakeup{
				ThreadID: 10, Number: 1, State: string(domain.WakeupStateActive),
				Body: "Check", FirstFireAt: due, EndsAt: &due, NextFireAt: &due, SetAt: clk.Now(),
				SetByAgent: 12, SetByName: "x", SetByMachine: "m9", SetByType: "codex",
			},
			withReads:  false,
			wantSetBy:  nil,
			wantNoLeak: "x@m9",
		},
	} {
		t.Run(tc.label, func(t *testing.T) {
			repo := &wakeupPauseRouteRepo{wakeup: tc.wakeup}
			svc := messagingapp.NewService(wakeupPauseRouteTx{}, messagingapp.Stores{
				ThreadQueries: &wakeupListThreads{},
			}, nil, nil, clk)
			svc.SetWakeupPauses(repo)

			deps := Deps{Clock: clk, Messaging: svc}
			if tc.withReads {
				deps.Reads = &httpx.ReadModel{Clock: clk, Messaging: wakeupListIdentities{}}
			}
			handler := NewHandler(deps)

			for _, step := range []struct {
				name       string
				methodPath string
				call       func(http.ResponseWriter, *http.Request)
				wantPaused bool
			}{
				{"pause", "/api/v3/threads/10/wakeups/1/pause", handler.handlePauseWakeup, true},
				{"resume", "/api/v3/threads/10/wakeups/1/resume", handler.handleResumeWakeup, false},
			} {
				req := httptest.NewRequest(http.MethodPost, step.methodPath, nil)
				req.SetPathValue("thread_id", "10")
				req.SetPathValue("number", "1")
				req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{},
					domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
				rec := httptest.NewRecorder()
				step.call(rec, req)
				if rec.Code != http.StatusOK {
					t.Fatalf("%s: status = %d, body = %s", step.name, rec.Code, rec.Body.String())
				}
				var payload struct {
					Wakeup struct {
						SetBy  *string `json:"set_by"`
						Paused bool    `json:"paused"`
					} `json:"wakeup"`
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
					t.Fatalf("%s: decode: %v", step.name, err)
				}
				if payload.Wakeup.Paused != step.wantPaused {
					t.Errorf("%s: paused = %t, want %t", step.name, payload.Wakeup.Paused, step.wantPaused)
				}
				if tc.wantSetBy == nil {
					if payload.Wakeup.SetBy != nil {
						t.Errorf("%s: set_by = %q, want nil", step.name, *payload.Wakeup.SetBy)
					}
				} else if payload.Wakeup.SetBy == nil || *payload.Wakeup.SetBy != *tc.wantSetBy {
					t.Errorf("%s: set_by = %v, want %q", step.name, payload.Wakeup.SetBy, *tc.wantSetBy)
				}
				if tc.wantNoLeak != "" && payload.Wakeup.SetBy != nil && *payload.Wakeup.SetBy == tc.wantNoLeak {
					t.Errorf("%s: leaked private handle %q", step.name, tc.wantNoLeak)
				}
			}
		})
	}
}
