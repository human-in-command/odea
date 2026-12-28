package ui

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

type badgeViewsRepo struct{ uiports.ViewsRepository }

func (r *badgeViewsRepo) GetUserProfile(context.Context, int64) (uiports.UIUserProfile, error) {
	return uiports.UIUserProfile{}, nil
}

type badgeForYouViewsRepo struct {
	badgeViewsRepo
	data uiports.UIForYouData
}

func (r *badgeForYouViewsRepo) GetForYou(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return r.data, nil
}

type badgeAutoAnswersRepo struct {
	uiports.AutoAnswerRepository
	facts map[int64]domain.AutoAnswerFacts
}

func (r *badgeAutoAnswersRepo) LoadAutoAnswerFacts(context.Context, []int64) (map[int64]domain.AutoAnswerFacts, error) {
	return r.facts, nil
}

func TestHandleUIForYouBadge(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	clock := ports.NewFakeClock(now)
	rec0 := 0
	authorSession := int64(5)
	autoFacts := func() domain.AutoAnswerFacts {
		return domain.AutoAnswerFacts{
			Pending:         true,
			ThreadState:     domain.ThreadStateOpen,
			AskedUserID:     7,
			AuthorUserID:    7,
			AuthorAgentType: "claude-code",
			AuthorSessionID: &authorSession,
			CreatedAt:       now.Add(-time.Minute),
			Options:         []string{"A", "B"},
			Recommended:     &rec0,
			Confidences:     []int{98, 2},
			Stakes:          apiv3.CardStakesNone,
			Global:          domain.AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdFrom95, SetAt: now.Add(-time.Hour)},
		}
	}
	reqCard := func(id, threadID int64) uiports.UIPendingRequest {
		return uiports.UIPendingRequest{
			MessageID: id,
			ThreadID:  threadID,
			CreatedAt: now.Add(-2 * time.Minute),
		}
	}

	threadSpaces := map[int64]httpx.ThreadContext{
		101: {Spaces: domain.SpaceSet{Keys: []string{"work"}}},
		102: {Spaces: domain.SpaceSet{Keys: []string{"personal"}}},
	}

	type autoMode int
	const (
		autoVisible autoMode = iota
		autoHidden
		autoNone
	)

	cases := []struct {
		name            string
		spaceFilter     string
		auto            autoMode
		unapprovedRepos bool
		wantBadge       int
	}{
		{"all / auto visible (in work) / no repos", domain.SpaceKeyAll, autoVisible, false, 1},
		{"all / auto visible (in work) / with repos", domain.SpaceKeyAll, autoVisible, true, 3},
		{"work / auto visible / no repos", "work", autoVisible, false, 0},
		{"work / auto visible / with repos", "work", autoVisible, true, 1},
		{"personal / auto hidden / no repos", "personal", autoVisible, false, 1},
		{"personal / auto hidden / with repos", "personal", autoVisible, true, 2},

		{"all / auto in personal / no repos", domain.SpaceKeyAll, autoHidden, false, 1},
		{"all / auto in personal / with repos", domain.SpaceKeyAll, autoHidden, true, 3},
		{"work / auto hidden / no repos", "work", autoHidden, false, 1},
		{"work / auto hidden / with repos", "work", autoHidden, true, 2},
		{"personal / auto visible / no repos", "personal", autoHidden, false, 0},
		{"personal / auto visible / with repos", "personal", autoHidden, true, 1},

		{"all / no auto / no repos", domain.SpaceKeyAll, autoNone, false, 2},
		{"all / no auto / with repos", domain.SpaceKeyAll, autoNone, true, 4},
		{"work / no auto / no repos", "work", autoNone, false, 1},
		{"work / no auto / with repos", "work", autoNone, true, 2},
		{"personal / no auto / no repos", "personal", autoNone, false, 1},
		{"personal / no auto / with repos", "personal", autoNone, true, 2},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			facts := map[int64]domain.AutoAnswerFacts{}
			switch testCase.auto {
			case autoVisible:
				facts[1] = autoFacts()
			case autoHidden:
				facts[2] = autoFacts()
			}
			svc := uiapp.NewService(uiapp.Stores{
				Views: &badgeForYouViewsRepo{
					data: uiports.UIForYouData{
						PendingRequests: []uiports.UIPendingRequest{
							reqCard(1, 101),
							reqCard(2, 102),
						},
					},
				},
				AutoAnswers: &badgeAutoAnswersRepo{facts: facts},
			}, clock, "test")
			reads := &httpx.ReadModel{
				Clock: clock,
				UI:    viewsStub{},
				LoadContexts: func(_ context.Context, _ int64, threadIDs []int64) map[int64]httpx.ThreadContext {
					out := make(map[int64]httpx.ThreadContext, len(threadIDs))
					for _, id := range threadIDs {
						out[id] = threadSpaces[id]
					}
					return out
				},
			}
			var loadRepos func(context.Context, int64) ([]httpx.ForYouUnapprovedRepoJSON, []apiv3.UnreadPart)
			if testCase.unapprovedRepos {
				loadRepos = func(context.Context, int64) ([]httpx.ForYouUnapprovedRepoJSON, []apiv3.UnreadPart) {
					return []httpx.ForYouUnapprovedRepoJSON{
						{MachineID: 1, Key: "/work-repo", Spaces: []string{"work"}},
						{MachineID: 2, Key: "/personal-repo", Spaces: []string{"personal"}},
					}, nil
				}
			}
			handler := NewHandler(Deps{
				Clock:                            clock,
				UI:                               svc,
				Reads:                            reads,
				LoadForYouUnapprovedRepositories: loadRepos,
			})
			rec := httptest.NewRecorder()
			handler.handleUIForYou(rec, operatorRequest("/api/v3/ui/for-you?context="+testCase.spaceFilter))
			if rec.Code != 200 {
				t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
			}
			var payload ForYouPayloadJSON
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if payload.Badge != testCase.wantBadge {
				t.Errorf("badge = %d, want %d (questions=%d, repos=%d)",
					payload.Badge, testCase.wantBadge, len(payload.Questions), len(payload.UnapprovedRepositories))
			}
		})
	}
}
