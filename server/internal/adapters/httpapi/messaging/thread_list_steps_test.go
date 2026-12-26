package messaging

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	messagingports "odea/server/internal/ports/messaging"
)

func TestAnnouncementToJSONSteps(t *testing.T) {
	agent, sess, other := int64(5), int64(9), int64(10)
	actor := domain.Actor{UserID: 1, AgentID: agent, SessionID: sess}
	human := httpx.AgentIdentityRow{AgentID: agent, OwnerUserID: 1, AgentType: "human", Handle: "louis@odea"}
	known := map[int64]httpx.AgentIdentityRow{agent: human}

	open := httpx.AnnouncementToJSON(actor, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TeamID: 2}), known, nil)
	if open.State != "open" || open.TakenBy != nil || open.Mine {
		t.Errorf("open: %+v", open)
	}
	mine := httpx.AnnouncementToJSON(actor, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TakenByAgent: &agent, TakenBySession: &sess}), known, nil)
	if mine.State != "taken" || !mine.Mine {
		t.Errorf("taken by the caller's session: %+v", mine)
	}
	otherSession := httpx.AnnouncementToJSON(actor, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TakenByAgent: &agent, TakenBySession: &other}), known, nil)
	if otherSession.Mine {
		t.Errorf("another session of the same agent must not be mine: %+v", otherSession)
	}
	ownHuman := httpx.AnnouncementToJSON(domain.Actor{UserID: 1}, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TakenByAgent: &agent}), known, nil)
	if !ownHuman.Mine {
		t.Errorf("own human agent without a session must be mine: %+v", ownHuman)
	}
	unknown := httpx.AnnouncementToJSON(actor, httpx.AnnouncementRow(messagingports.AnnouncementRow{MsgID: 1, TakenByAgent: &agent, TakenBySession: &sess}), nil, nil)
	if _, ok := unknown.TakenBy.(httpx.AnnouncementTakenBySession); !ok {
		t.Errorf("unknown taker must be reduced to its session: %+v", unknown)
	}
}

func TestThreadListEntryMode(t *testing.T) {
	cases := []struct {
		name   string
		th     domain.ThreadDetail
		caller bool
		want   string
	}{
		{"participant", domain.ThreadDetail{Scope: "team"}, true, "participant"},
		{"team", domain.ThreadDetail{Scope: "team"}, false, "team"},
		{"free", domain.ThreadDetail{Access: "free"}, false, "free"},
		{"request", domain.ThreadDetail{Access: "invitation"}, false, "request"},
	}
	for _, c := range cases {
		if got := threadListEntryMode(c.th, c.caller); got != c.want {
			t.Errorf("%s: got %q want %q", c.name, got, c.want)
		}
	}
}

func TestSelectContextPageIDsParity(t *testing.T) {
	t.Parallel()
	work := httpx.ThreadContext{Spaces: domain.SpaceSet{Keys: []string{"work"}}}
	pers := httpx.ThreadContext{Spaces: domain.SpaceSet{Keys: []string{"personal"}}}

	t.Run("overflow within same chunk sets cursor to last kept id", func(t *testing.T) {
		ids := []int64{10, 9, 8, 7}
		known := map[int64]httpx.ThreadContext{10: work, 9: pers, 8: work, 7: work}
		kept, _, hasMore, cursor := selectContextPageIDs(ids, known, "work", 2)
		if !reflect.DeepEqual(kept, []int64{10, 8}) || !hasMore || cursor != "8" {
			t.Fatalf("got kept=%v hasMore=%v cursor=%q, want [10 8] true 8", kept, hasMore, cursor)
		}
	})

	t.Run("exact end across chunks returns hasMore=false", func(t *testing.T) {
		ids := []int64{10, 9, 8, 7}
		known := map[int64]httpx.ThreadContext{10: work, 9: pers, 8: pers, 7: work}
		kept, _, hasMore, cursor := selectContextPageIDs(ids, known, "work", 2)
		if !reflect.DeepEqual(kept, []int64{10, 7}) || hasMore || cursor != "" {
			t.Fatalf("got kept=%v hasMore=%v cursor=%q, want [10 7] false ''", kept, hasMore, cursor)
		}
	})

	t.Run("scan bound sets cursor to last scanned id", func(t *testing.T) {
		ids := make([]int64, threadContextScanPagesMax*2+1)
		known := make(map[int64]httpx.ThreadContext, len(ids))
		for i := range ids {
			id := int64(len(ids) - i)
			ids[i] = id
			known[id] = pers
		}
		kept, _, hasMore, cursor := selectContextPageIDs(ids, known, "work", 2)
		if len(kept) != 0 || !hasMore || cursor != "2" {
			t.Fatalf("got kept=%v hasMore=%v cursor=%q, want [] true '2'", kept, hasMore, cursor)
		}
	})
}

type consolidatedListQueries struct {
	messagingports.ThreadQueryRepository
	listThreadsCalls int
	listIDsCalls     int
	byIDsCalls       int
	threads          []domain.Thread
}

func (r *consolidatedListQueries) ListThreads(context.Context, domain.ThreadFilter) ([]domain.Thread, int, error) {
	r.listThreadsCalls++
	return r.threads, len(r.threads), nil
}
func (r *consolidatedListQueries) ListThreadIDs(context.Context, domain.ThreadFilter) ([]int64, error) {
	r.listIDsCalls++
	out := make([]int64, len(r.threads))
	for i, th := range r.threads {
		out[i] = th.ID
	}
	return out, nil
}
func (r *consolidatedListQueries) ListThreadsByIDs(_ context.Context, ids []int64) ([]domain.Thread, error) {
	r.byIDsCalls++
	want := make(map[int64]struct{}, len(ids))
	for _, id := range ids {
		want[id] = struct{}{}
	}
	var out []domain.Thread
	for _, th := range r.threads {
		if _, ok := want[th.ID]; ok {
			out = append(out, th)
		}
	}
	return out, nil
}

type consolidatedListBundle struct {
	calls int
}

func (b *consolidatedListBundle) LoadThreadListBundle(_ context.Context, in messagingports.ThreadListBundleInput) (messagingports.ThreadListBundle, error) {
	b.calls++
	return messagingports.ThreadListBundle{
		HumanAgentID: 55,
		MessageCounts: []messagingports.ThreadMessageCountRow{
			{ThreadID: in.ThreadIDs[0], AuthorAgentID: 55, Count: 4},
		},
	}, nil
}

type consolidatedListTeams struct {
	messagingports.ThreadViewRepository
	teamCalls int
}

func (v *consolidatedListTeams) LookupThreadTeams(context.Context, []int64) (map[int64]messagingports.ThreadTeamMeta, error) {
	v.teamCalls++
	return map[int64]messagingports.ThreadTeamMeta{
		9: {ID: 9, Name: "Core", OrgID: 1, OrgName: "Org", ContextTags: []string{"work"}},
	}, nil
}

type consolidatedListTeamTags struct {
	calls int
}

func (c *consolidatedListTeamTags) TeamContextTagsByIDs(context.Context, []int64) (map[int64][]string, error) {
	c.calls++
	return map[int64][]string{}, nil
}

func TestHandleListThreadsUsesConsolidatedPaths(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)
	teamID := int64(9)
	queries := &consolidatedListQueries{
		threads: []domain.Thread{
			{ID: 10, Subject: "Work thread", Scope: "team", TeamID: &teamID, CreatedBy: 55, State: domain.ThreadStateOpen, CreatedAt: now, LastActivityAt: now},
			{ID: 20, Subject: "Personal thread", Scope: "personal", CreatedBy: 55, State: domain.ThreadStateOpen, CreatedAt: now, LastActivityAt: now},
		},
	}
	bundle := &consolidatedListBundle{}
	view := &consolidatedListTeams{}
	tagSpy := &consolidatedListTeamTags{}
	svc := messagingapp.NewService(nil, messagingapp.Stores{
		ThreadQueries:    queries,
		TeamMembership:   &threadListUnreadTeams{},
		ParticipantReads: &threadListUnreadParticipants{},
		AgentIdentity:    &threadListUnreadIdentities{},
		ThreadListBundle: bundle,
		ThreadView:       view,
	}, nil, nil, clk)
	h := NewHandler(Deps{
		Clock:     clk,
		Messaging: svc,
		Reads: &httpx.ReadModel{
			Clock: clk,
			Teams: tagSpy,
			LoadContexts: func(_ context.Context, _ int64, threadIDs []int64) map[int64]httpx.ThreadContext {
				return map[int64]httpx.ThreadContext{
					10: {Spaces: domain.SpaceSet{Keys: []string{"work"}}},
					20: {Spaces: domain.SpaceSet{Keys: []string{"personal"}}},
				}
			},
		},
	})

	req := httptest.NewRequest(http.MethodGet, "/api/v3/threads?context=work", nil)
	req = req.WithContext(context.WithValue(req.Context(), httpx.ActorContextKey{},
		domain.Actor{Kind: domain.ActorOperator, UserID: 7}))
	rec := httptest.NewRecorder()
	h.handleListThreads(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var payload struct {
		Items []threadListItemResponse `json:"items"`
		Total *int                     `json:"total"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(payload.Items) != 1 || payload.Items[0].ID != 10 || payload.Total == nil || *payload.Total != 1 {
		t.Fatalf("unexpected payload: %+v", payload)
	}
	if payload.Items[0].MessagesCount != 4 {
		t.Fatalf("messages_count = %d, want 4 from bundle", payload.Items[0].MessagesCount)
	}
	if len(payload.Items[0].Team.ContextTags) != 1 || payload.Items[0].Team.ContextTags[0] != "work" {
		t.Fatalf("team context_tags = %v, want [work]", payload.Items[0].Team.ContextTags)
	}
	if queries.listThreadsCalls != 0 || queries.byIDsCalls != 1 {
		t.Fatalf("expected direct ListThreadsByIDs (calls: ListThreads=%d, ByIDs=%d)", queries.listThreadsCalls, queries.byIDsCalls)
	}
	if bundle.calls != 1 {
		t.Fatalf("bundle calls = %d, want 1", bundle.calls)
	}
	if view.teamCalls != 1 || tagSpy.calls != 0 {
		t.Fatalf("teamCalls=%d tagSpy=%d, want 1 and 0", view.teamCalls, tagSpy.calls)
	}
}
