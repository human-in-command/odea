package ui

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
)

type stubLaunchRefusalRepo struct {
	refusals map[int64]domain.LaunchRefusal
}

func (r *stubLaunchRefusalRepo) RecordLaunchRefusal(_ context.Context, refusal domain.LaunchRefusal) (domain.LaunchRefusal, error) {
	r.refusals[refusal.ID] = refusal
	return refusal, nil
}

func (r *stubLaunchRefusalRepo) MarkLaunchRefusalSeen(_ context.Context, ownerUserID, refusalID int64, seenAt time.Time) (domain.LaunchRefusal, error) {
	item, ok := r.refusals[refusalID]
	if !ok || item.OwnerUserID != ownerUserID {
		return domain.LaunchRefusal{}, domain.ErrNotFound
	}
	item.SeenAt = &seenAt
	r.refusals[refusalID] = item
	return item, nil
}

func (r *stubLaunchRefusalRepo) ResolveLaunchRefusalsForHandoff(context.Context, int64, time.Time) error {
	return nil
}

func (r *stubLaunchRefusalRepo) ResolveLaunchRefusalsForSession(context.Context, int64, time.Time) error {
	return nil
}

type launchRefusalForYouViewsRepo struct {
	badgeForYouViewsRepo
}

func (r *launchRefusalForYouViewsRepo) ListRepoColorSlots(context.Context, int64) ([]uiports.UIRepoColorSlot, error) {
	return nil, nil
}

type launchRefusalForYouSectionsStub struct {
	uiports.UIForYouSectionsRepository
}

func (launchRefusalForYouSectionsStub) ListForYouItemThreads(context.Context, int64, []int64, []int64) (map[int64]int64, map[int64]int64, map[int64]string, error) {
	return map[int64]int64{}, map[int64]int64{}, map[int64]string{}, nil
}

type launchRefusalProjectIndexStub struct{}

func (launchRefusalProjectIndexStub) LoadProjectIndex(context.Context, int64) (*domain.ProjectIndex, error) {
	return domain.NewProjectIndex(nil, nil, nil, nil), nil
}

func (launchRefusalProjectIndexStub) ListSessionProjectRows(context.Context, []int64) ([]uiports.SessionProjectRow, error) {
	return nil, nil
}

type launchRefusalOverviewSessionsStub struct {
	uiports.UIOverviewSessionsRepository
}

func (launchRefusalOverviewSessionsStub) ListRepoColorSlots(context.Context, int64) ([]uiports.UIRepoColorSlot, error) {
	return nil, nil
}

func TestHandleUIForYouIncludesLaunchRefusalsAndEnrichedHandoffs(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 11, 0, 0, 0, time.UTC)
	clock := ports.NewFakeClock(now)
	machID := int64(10)
	sessID := int64(50)
	handoffID := int64(88)
	threadWork := int64(101)
	threadPersonal := int64(102)
	abandonedAt := now.Add(-5 * time.Minute)

	svc := uiapp.NewService(uiapp.Stores{
		Views: &launchRefusalForYouViewsRepo{
			badgeForYouViewsRepo: badgeForYouViewsRepo{
				data: uiports.UIForYouData{
					UnseenHandoffs: []uiports.UIUnseenHandoff{
						{
							ID:           77,
							SessionID:    sessID,
							SessionCode:  "ab12c",
							State:        domain.HandoffStateAbandoned,
							TriggerKind:  domain.HandoffTriggerAuto,
							AbandonCause: string(domain.HandoffAbandonLaunchRefused),
							Reason:       "No eligible tool accepted the launch.",
							Machine:      "workstation",
							MachineID:    &machID,
							TriedTools:   []string{"claude-code", "codex"},
							RequestedAt:  now.Add(-10 * time.Minute),
							AbandonedAt:  &abandonedAt,
							Meta:         &uiports.UIForYouHandoffMetaRow{PrevName: "Worker"},
						},
					},
					LaunchRefusals: []domain.LaunchRefusal{
						{
							ID:            1,
							OwnerUserID:   7,
							Kind:          domain.LaunchRefusalKindHibernateWake,
							MachineID:     machID,
							MachineName:   "workstation",
							SessionID:     &sessID,
							SessionCode:   "ab12c",
							SessionName:   "Worker",
							HandoffID:     &handoffID,
							ThreadID:      &threadWork,
							ThreadSubject: "Work thread",
							Repo:          "odea",
							ReasonCode:    "repository_needs_approval",
							Reason:        "Project /srv/odea is not approved.",
							TriedTools:    []string{"claude-code", "codex"},
							OccurredAt:    now.Add(-2 * time.Minute),
						},
						{
							ID:            2,
							OwnerUserID:   7,
							Kind:          domain.LaunchRefusalKindAutoLaunch,
							MachineID:     machID,
							MachineName:   "workstation",
							ThreadID:      &threadPersonal,
							ThreadSubject: "Personal thread",
							Repo:          "notes",
							ReasonCode:    "launch_refused",
							Reason:        "All tools refused.",
							TriedTools:    []string{"gemini"},
							OccurredAt:    now.Add(-time.Minute),
						},
					},
				},
			},
		},
		ForYouSections:   launchRefusalForYouSectionsStub{},
		ProjectIndex:     launchRefusalProjectIndexStub{},
		OverviewSessions: launchRefusalOverviewSessionsStub{},
	}, clock, "test")

	reads := &httpx.ReadModel{
		Clock: clock,
		UI:    viewsStub{},
		LoadContexts: func(_ context.Context, _ int64, threadIDs []int64) map[int64]httpx.ThreadContext {
			out := map[int64]httpx.ThreadContext{}
			for _, id := range threadIDs {
				switch id {
				case threadWork:
					out[id] = httpx.ThreadContext{Spaces: domain.SpaceSet{Keys: []string{"work"}}}
				case threadPersonal:
					out[id] = httpx.ThreadContext{Spaces: domain.SpaceSet{Keys: []string{"personal"}}}
				}
			}
			return out
		},
	}

	handler := NewHandler(Deps{Clock: clock, UI: svc, Reads: reads})

	rec := httptest.NewRecorder()
	handler.handleUIForYou(rec, operatorRequest("/api/v3/ui/for-you"))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var payload ForYouPayloadJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if payload.Badge != 3 {
		t.Fatalf("badge = %d, want 3 (1 abandoned handoff + 2 launch refusals)", payload.Badge)
	}
	if len(payload.AbandonedHandoffs) != 1 {
		t.Fatalf("abandoned_handoffs len = %d, want 1", len(payload.AbandonedHandoffs))
	}
	ho := payload.AbandonedHandoffs[0]
	if ho.Machine != "workstation" || ho.MachineID == nil || *ho.MachineID != machID || !slices.Equal(ho.TriedTools, []string{"claude-code", "codex"}) {
		t.Fatalf("unexpected abandoned handoff: %+v", ho)
	}
	if len(payload.LaunchRefusals) != 2 {
		t.Fatalf("launch_refusals len = %d, want 2", len(payload.LaunchRefusals))
	}
	lr0 := payload.LaunchRefusals[0]
	if lr0.Kind != domain.LaunchRefusalKindHibernateWake || lr0.Repo != "odea" || lr0.Machine != "workstation" || lr0.Session == nil || lr0.Session.Code != "ab12c" {
		t.Fatalf("unexpected launch refusal[0]: %+v", lr0)
	}
	lr1 := payload.LaunchRefusals[1]
	if lr1.Kind != domain.LaunchRefusalKindAutoLaunch || lr1.Repo != "notes" || lr1.Session != nil {
		t.Fatalf("unexpected launch refusal[1]: %+v", lr1)
	}

	recPersonal := httptest.NewRecorder()
	handler.handleUIForYou(recPersonal, operatorRequest("/api/v3/ui/for-you?context=work"))
	if recPersonal.Code != http.StatusOK {
		t.Fatalf("work status = %d", recPersonal.Code)
	}
	var workPayload ForYouPayloadJSON
	if err := json.Unmarshal(recPersonal.Body.Bytes(), &workPayload); err != nil {
		t.Fatalf("decode work: %v", err)
	}
	for _, item := range workPayload.LaunchRefusals {
		if item.ID == 2 {
			t.Fatalf("personal launch refusal should be filtered out in work space")
		}
	}
}

func TestHandleUILaunchRefusalSeen(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC)
	clock := ports.NewFakeClock(now)
	repo := &stubLaunchRefusalRepo{
		refusals: map[int64]domain.LaunchRefusal{
			42: {ID: 42, OwnerUserID: 7, Kind: domain.LaunchRefusalKindHibernateWake, MachineID: 10},
			99: {ID: 99, OwnerUserID: 8, Kind: domain.LaunchRefusalKindHibernateWake, MachineID: 11},
		},
	}
	svc := uiapp.NewService(uiapp.Stores{LaunchRefusals: repo}, clock, "test")
	handler := NewHandler(Deps{Clock: clock, UI: svc})

	mux := http.NewServeMux()
	handler.registerRoutes(mux)

	req := operatorRequest("/api/v3/ui/launch-refusals/42/seen")
	req.Method = http.MethodPost
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d body = %s", rec.Code, rec.Body.String())
	}
	var out LaunchRefusalSeenResponseJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if !out.OK || out.ID != 42 || out.SeenAt == "" {
		t.Fatalf("unexpected seen response: %+v", out)
	}

	reqForeign := operatorRequest("/api/v3/ui/launch-refusals/99/seen")
	reqForeign.Method = http.MethodPost
	recForeign := httptest.NewRecorder()
	mux.ServeHTTP(recForeign, reqForeign)
	if recForeign.Code != http.StatusNotFound {
		t.Fatalf("foreign status = %d, want 404", recForeign.Code)
	}
}
