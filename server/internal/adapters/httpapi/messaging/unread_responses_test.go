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
	"odea/shared/apiv3"
)

// The stubs below embed their port interface and answer only what the thread
// list reads: one thread, no participant, no team, empty counts.

type threadListUnreadQueries struct {
	messagingports.ThreadQueryRepository
}

func (r *threadListUnreadQueries) ListThreads(context.Context, domain.ThreadFilter) ([]domain.Thread, int, error) {
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	return []domain.Thread{{ID: 10, Subject: "a thread", State: domain.ThreadStateOpen, CreatedAt: now, LastActivityAt: now}}, 1, nil
}
func (r *threadListUnreadQueries) ListThreadIDs(context.Context, domain.ThreadFilter) ([]int64, error) {
	return []int64{10}, nil
}

type threadListUnreadTeams struct {
	messagingports.TeamMembershipRepository
}

func (r *threadListUnreadTeams) ListUserTeamIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}

type threadListUnreadParticipants struct {
	messagingports.ParticipantReadRepository
}

func (r *threadListUnreadParticipants) ListParticipantsByThreads(context.Context, []int64) (map[int64][]domain.ThreadParticipant, error) {
	return map[int64][]domain.ThreadParticipant{}, nil
}

type threadListUnreadIdentities struct {
	messagingports.AgentIdentityRepository
}

func (r *threadListUnreadIdentities) GetAgentHandles(context.Context, []int64) (map[int64]string, error) {
	return map[int64]string{}, nil
}

type threadListUnreadViewer struct {
	messagingports.ThreadListViewerRepository
}

func (r *threadListUnreadViewer) GetHumanAgentIDForUser(context.Context, int64) (int64, error) {
	return 0, nil
}
func (r *threadListUnreadViewer) ListThreadPinsForUser(context.Context, int64, []int64) ([]messagingports.ThreadPinRow, error) {
	return nil, nil
}
func (r *threadListUnreadViewer) ListThreadLastMessagesRaw(context.Context, []int64, int64) ([]messagingports.ThreadLastMessageRaw, error) {
	return nil, nil
}

type threadListUnreadStats struct {
	messagingports.ThreadListStatsRepository
}

func (r *threadListUnreadStats) ListThreadMessageCounts(context.Context, []int64) ([]messagingports.ThreadMessageCountRow, error) {
	return nil, nil
}
func (r *threadListUnreadStats) ListThreadOpenRequestCounts(context.Context, []int64) ([]messagingports.ThreadCountRow, error) {
	return nil, nil
}
func (r *threadListUnreadStats) ListThreadGoalMessageCounts(context.Context, []int64, []time.Time) ([]messagingports.ThreadCountRow, error) {
	return nil, nil
}
func (r *threadListUnreadStats) ListThreadNextWakeupsRaw(context.Context, []int64) ([]messagingports.ThreadNextWakeupRaw, error) {
	return nil, nil
}

// unreadableThreadContexts marks every thread unreadable and names the failed read.
func unreadableThreadContexts(_ context.Context, _ int64, threadIDs []int64) map[int64]httpx.ThreadContext {
	out := make(map[int64]httpx.ThreadContext, len(threadIDs))
	for _, id := range threadIDs {
		out[id] = httpx.ThreadContext{
			Spaces: domain.SpaceSet{Unreadable: true},
			Unread: []apiv3.UnreadPart{apiv3.UnreadPartProjectIndex},
		}
	}
	return out
}

func threadListUnreadHandler(t *testing.T) *Handler {
	t.Helper()
	clk := ports.NewFakeClock(time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC))
	svc := messagingapp.NewService(nil, messagingapp.Stores{
		ThreadQueries:    &threadListUnreadQueries{},
		TeamMembership:   &threadListUnreadTeams{},
		ParticipantReads: &threadListUnreadParticipants{},
		AgentIdentity:    &threadListUnreadIdentities{},
		ThreadListViewer: &threadListUnreadViewer{},
		ThreadListStats:  &threadListUnreadStats{},
	}, nil, nil, clk)
	return NewHandler(Deps{
		Clock:     clk,
		Messaging: svc,
		Reads: &httpx.ReadModel{
			Clock:        clk,
			LoadContexts: unreadableThreadContexts,
		},
	})
}

// The thread list puts the project index down and reads `unread` in the JSON
// the handler renders: under a space filter the thread is hidden and named,
// without a filter it stays and is named.
func TestThreadListNamesAnUnreadProjectIndex(t *testing.T) {
	cases := []struct {
		name  string
		query string
		items int
	}{
		{"space filter", "/api/v3/threads?context=work", 0},
		{"later page", "/api/v3/threads?context=work&after=99", 0},
		{"no filter", "/api/v3/threads", 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := threadListUnreadHandler(t)
			req := httptest.NewRequest(http.MethodGet, c.query, nil)
			req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{},
				domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
			rec := httptest.NewRecorder()
			h.handleListThreads(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var payload struct {
				Items  []threadListItemResponse `json:"items"`
				Unread []apiv3.UnreadPart       `json:"unread"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode %s: %v", rec.Body.String(), err)
			}
			if len(payload.Items) != c.items {
				t.Fatalf("items = %d, want %d (body=%s)", len(payload.Items), c.items, rec.Body.String())
			}
			if len(payload.Unread) != 1 || payload.Unread[0] != apiv3.UnreadPartProjectIndex {
				t.Fatalf("unread = %v, want [project_index]", payload.Unread)
			}
		})
	}
}
