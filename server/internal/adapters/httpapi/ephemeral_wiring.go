package httpapi

import (
	"context"

	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	projectshttp "odea/server/internal/adapters/httpapi/projects"
	contentapp "odea/server/internal/app/content"
	uiapp "odea/server/internal/app/ui"
	"odea/server/internal/domain"
	sessionports "odea/server/internal/ports/session"
	uiports "odea/server/internal/ports/ui"
)

func wireRouterEphemeral(deps Dependencies) {
	if deps.Ephemeral == nil {
		return
	}
	if deps.Auth != nil {
		deps.Auth.SetEphemeralStore(deps.Ephemeral)
	}
	if deps.Messaging != nil {
		deps.Messaging.SetEphemeralStore(deps.Ephemeral)
	}
}

type uiContentAdapter struct {
	svc *contentapp.Service
}

func (a uiContentAdapter) ListHumanSelfAgentIDs(ctx context.Context, userID int64) (map[int64]struct{}, error) {
	return a.svc.ListHumanSelfAgentIDs(ctx, userID)
}

func (a uiContentAdapter) ListDeckInboxRows(ctx context.Context, userID int64, threadID *int64, onlyIDs []int64) ([]httpx.DeckInboxQueryRow, error) {
	rows, err := a.svc.ListDeckInboxRows(ctx, userID, threadID, onlyIDs)
	if err != nil {
		return nil, err
	}
	out := make([]httpx.DeckInboxQueryRow, len(rows))
	for i, r := range rows {
		out[i] = httpx.DeckInboxQueryRow(r)
	}
	return out, nil
}

func (a uiContentAdapter) LoadDeckToReviewCounts(ctx context.Context, deckIDs []int64) (map[int64]int, error) {
	return contenthttp.LoadDeckToReviewCounts(ctx, a.svc, deckIDs)
}

func (a uiContentAdapter) LoadDeckNewsBulk(ctx context.Context, userID int64, deckIDs []int64, selfIDs map[int64]struct{}) (map[int64]httpx.DeckNewsCounts, error) {
	raw, err := a.svc.LoadDeckNewsBulk(ctx, userID, deckIDs, selfIDs)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]httpx.DeckNewsCounts, len(raw))
	for id, n := range raw {
		out[id] = httpx.DeckNewsCounts(n)
	}
	return out, nil
}

func (a uiContentAdapter) ListVisibleDeckThreadsBulk(ctx context.Context, userID int64, deckIDs []int64) (map[int64][]domain.DeckThreadLink, error) {
	return a.svc.ListVisibleDeckThreadsBulk(ctx, userID, deckIDs)
}

func (a uiContentAdapter) LoadDeckPreviewsBulk(ctx context.Context, deckIDs []int64) (map[int64]httpx.DeckPreview, error) {
	return contenthttp.LoadDeckPreviewsBulk(ctx, a.svc, deckIDs)
}

func (a uiContentAdapter) GetDeckBlocks(ctx context.Context, actor domain.Actor, threadID, deckID int64, archived bool) ([]httpx.BlockResponse, bool) {
	deck, err := a.svc.GetDeck(ctx, actor, threadID, deckID, archived)
	if err != nil {
		return nil, false
	}
	blocks := make([]httpx.BlockResponse, 0, len(deck.Blocks))
	for _, b := range deck.Blocks {
		blocks = append(blocks, contenthttp.BlockToJSON(b))
	}
	contenthttp.EnrichBlocksWithPreviousVerdicts(ctx, a.svc, blocks)
	return blocks, true
}

type uiProjectAlertsAdapter struct {
	svc *uiapp.Service
}

func toProjectsUIAlerts(alerts []uiports.UIProjectAlert) []projectshttp.UIProjectAlert {
	out := make([]projectshttp.UIProjectAlert, len(alerts))
	for i, a := range alerts {
		out[i] = projectshttp.UIProjectAlert{
			ID:             a.ID,
			RepositoryID:   a.RepositoryID,
			RepositoryKey:  a.RepositoryKey,
			RepositoryName: a.RepositoryName,
			Spaces:         a.Spaces,
			AllSpaces:      a.AllSpaces,
			Kind:           a.Kind,
			BaseVersion:    a.BaseVersion,
			NewVersion:     a.NewVersion,
			ActorLabel:     a.ActorLabel,
			Reason:         a.Reason,
			CreatedAt:      a.CreatedAt,
		}
	}
	return out
}

func (a uiProjectAlertsAdapter) ForYouProjectAlerts(ctx context.Context, actor domain.Actor) ([]projectshttp.UIProjectAlert, error) {
	alerts, err := a.svc.ForYouProjectAlerts(ctx, actor)
	if err != nil {
		return nil, err
	}
	return toProjectsUIAlerts(alerts), nil
}

func toHTTPXUsageBucket(b sessionports.AccountUsageBucket) httpx.AccountUsageBucket {
	return httpx.AccountUsageBucket{
		Tokens: b.Tokens, Input: b.Input, Output: b.Output,
		CacheRead: b.CacheRead, CacheWrite: b.CacheWrite, CacheWriteReported: b.CacheWriteReported,
		Requests: b.Requests, RequestsReported: b.RequestsReported, Sessions: b.Sessions,
	}
}

func toHTTPXUsageSummary(raw sessionports.OwnerAccountUsageSummary) httpx.OwnerAccountUsageSummary {
	out := httpx.OwnerAccountUsageSummary{
		ByAccount:  make(map[int64]httpx.AccountUsageSummary, len(raw.ByAccount)),
		ByProvider: make(map[string]httpx.AccountUsageSummary, len(raw.ByProvider)),
	}
	for id, s := range raw.ByAccount {
		out.ByAccount[id] = httpx.AccountUsageSummary{Last24h: toHTTPXUsageBucket(s.Last24h), Last7d: toHTTPXUsageBucket(s.Last7d), Daily7d: s.Daily7d}
	}
	for k, s := range raw.ByProvider {
		out.ByProvider[k] = httpx.AccountUsageSummary{Last24h: toHTTPXUsageBucket(s.Last24h), Last7d: toHTTPXUsageBucket(s.Last7d), Daily7d: s.Daily7d}
	}
	return out
}
