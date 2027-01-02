package httpapi

import (
	"context"
	"net/http"
	"time"

	authhttp "odea/server/internal/adapters/httpapi/auth"
	contenthttp "odea/server/internal/adapters/httpapi/content"
	handoffhttp "odea/server/internal/adapters/httpapi/handoff"
	"odea/server/internal/adapters/httpapi/httpx"
	launchhttp "odea/server/internal/adapters/httpapi/launch"
	messaginghttp "odea/server/internal/adapters/httpapi/messaging"
	projectshttp "odea/server/internal/adapters/httpapi/projects"
	runtimehttp "odea/server/internal/adapters/httpapi/runtime"
	toolaccountshttp "odea/server/internal/adapters/httpapi/toolaccounts"
	uihttp "odea/server/internal/adapters/httpapi/ui"
	contentapp "odea/server/internal/app/content"
	handoffapp "odea/server/internal/app/handoff"
	launchapp "odea/server/internal/app/launch"
	messagingapp "odea/server/internal/app/messaging"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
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

func (rt *Router) registerHandoffRoutes() {
	handoffhttp.Register(rt.mux, handoffhttp.Deps{
		Logger:            rt.deps.Logger,
		Handoffs:          rt.deps.Handoffs,
		FindSessionPathID: rt.resolveSessionPathID,
	})
}

func (rt *Router) resolveSessionPathID(ctx context.Context, actor domain.Actor, raw string) (int64, error) {
	if rt.launchHandler != nil {
		return rt.launchHandler.ResolveSessionPathID(ctx, actor, raw)
	}
	return launchhttp.NewHandler(launchhttp.Deps{
		DBReady:  rt.deps.DBReady,
		Launches: rt.deps.Launches,
	}).ResolveSessionPathID(ctx, actor, raw)
}

func (rt *Router) registerRuntimeRoutes() {
	runtimehttp.Register(rt.mux, runtimehttp.Deps{
		Logger:                         rt.deps.Logger,
		Runtime:                        rt.deps.Runtime,
		Handoffs:                       rt.deps.Handoffs,
		PublishSessionTeamUIEventAsync: rt.publishSessionTeamUIEventAsync,
		ServedVersionForMachine:        rt.servedVersionForMachine,
		BuildConnectorAction:           rt.launchHandler.ConnectorActionToJSON,
	})
}

type uiContentAdapter struct {
	svc   *contentapp.Service
	reads *httpx.ReadModel
}

func (a uiContentAdapter) ListHumanSelfAgentIDs(ctx context.Context, userID int64) (map[int64]struct{}, error) {
	return a.svc.ListHumanSelfAgentIDs(ctx, userID)
}

func (a uiContentAdapter) ListDeckInboxRows(ctx context.Context, userID int64, threadID *int64, onlyIDs []int64, scope domain.DeckInboxScope) ([]httpx.DeckInboxQueryRow, error) {
	rows, err := a.svc.ListDeckInboxRows(ctx, userID, threadID, onlyIDs, scope)
	if err != nil {
		return nil, err
	}
	out := make([]httpx.DeckInboxQueryRow, len(rows))
	for i, r := range rows {
		out[i] = httpx.DeckInboxQueryRow(r)
	}
	return out, nil
}

func (a uiContentAdapter) DeckReadings(ctx context.Context, inputs []domain.DeckReadingInput, read map[int64]domain.Deck, now time.Time) (map[int64]domain.DeckReading, error) {
	return a.svc.DeckReadings(ctx, inputs, read, now)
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
	httpx.MaskDeckIdentitiesForViewer(ctx, a.reads, actor.UserID, &deck)
	for _, b := range deck.Blocks {
		blocks = append(blocks, contenthttp.BlockToJSON(b))
	}
	contenthttp.EnrichBlocksWithPreviousVerdicts(ctx, a.svc, blocks)
	return blocks, true
}

func (a uiContentAdapter) DeleteObject(ctx context.Context, objectKey string) error {
	return a.svc.DeleteObject(ctx, objectKey)
}

func (a uiContentAdapter) CollectThreadWakeupChannels(ctx context.Context, threadID int64) []string {
	return a.svc.CollectThreadWakeupChannels(ctx, threadID)
}

func (a uiContentAdapter) IsDeckVisibleInThread(ctx context.Context, userID, documentID, threadID int64) (bool, error) {
	return a.svc.IsDeckVisibleInThread(ctx, userID, documentID, threadID)
}

func (a uiContentAdapter) RequireDocumentEditor(ctx context.Context, actor domain.Actor, threadID int64) error {
	return a.svc.RequireDocumentEditor(ctx, actor, threadID)
}

func (a uiContentAdapter) RecordUIDeckVisit(ctx context.Context, userID, documentID int64, hasNews bool, round *int, now time.Time) (bool, error) {
	return a.svc.RecordUIDeckVisit(ctx, userID, documentID, hasNews, round, now)
}

func (a uiContentAdapter) FileDocuments(ctx context.Context, request uihttp.FilingRequest) (uihttp.FileDocumentsResult, error) {
	decks := make([]contentapp.FilingDeck, len(request.Decks))
	for i, d := range request.Decks {
		decks[i] = contentapp.FilingDeck(d)
	}
	res, woken, err := a.svc.FileDocuments(ctx, contentapp.FileDocumentsInput{
		Actor:              request.Actor,
		Now:                request.Now,
		Decks:              decks,
		Named:              request.Named,
		LookupActor:        request.Hooks.LookupActor,
		LoadThread:         request.Hooks.LoadThread,
		BuildExitMessage:   contenthttp.BuildDeckReviewExitMessage,
		PublishMessage:     request.Hooks.PublishMessage,
		WakeHibernated:     request.Hooks.WakeHibernated,
		WakeHibernatedLine: request.Hooks.WakeHibernatedLine,
	})
	if err != nil {
		return uihttp.FileDocumentsResult{}, err
	}
	return uihttp.FileDocumentsResult{Filed: res.Filed, Already: res.Already, Newer: res.Newer, Woken: woken}, nil
}

func (a uiContentAdapter) TakeOutUIDocuments(ctx context.Context, userID int64, now time.Time, resetToNew bool, items []uihttp.TakeOutDocumentItem) (uihttp.TakeOutDocumentsResult, error) {
	inItems := make([]contentapp.UITakeOutDocumentItem, len(items))
	for i, it := range items {
		inItems[i] = contentapp.UITakeOutDocumentItem{
			DeckID: it.DeckID,
			State:  it.State,
		}
	}
	res, err := a.svc.TakeOutUIDocuments(ctx, contentapp.TakeOutUIDocumentsInput{
		UserID:     userID,
		Now:        now,
		ResetToNew: resetToNew,
		Items:      inItems,
	})
	if err != nil {
		return uihttp.TakeOutDocumentsResult{}, err
	}
	return uihttp.TakeOutDocumentsResult{
		Done:    res.Done,
		Already: res.Already,
	}, nil
}

func (rt *Router) wireUIAuthDeps(d *uihttp.Deps) {
	d.PasskeysAvailable = func(r *http.Request) bool {
		return authhttp.PasskeysAvailable(r, rt.deps.PasskeyRPID)
	}
	d.EffectivePasskeyRPID = func(r *http.Request) string {
		return authhttp.EffectivePasskeyRPID(r, rt.deps.PasskeyRPID)
	}
	d.ReadOnboardingManifest = func(binariesDir string) (*httpx.OnboardingManifest, error) {
		m, err := authhttp.ReadOnboardingManifestFromDir(binariesDir)
		if err != nil || m == nil {
			return nil, err
		}
		return &httpx.OnboardingManifest{
			PublicKey: m.PublicKey,
			Version:   m.Version,
			Machines:  m.Machines,
		}, nil
	}
	if rt.deps.Auth == nil {
		return
	}
	d.AuthLogout = rt.deps.Auth.Logout
	d.AuthSessionState = func(ctx context.Context, cookieVal string) (httpx.AuthSessionState, error) {
		st, err := rt.deps.Auth.SessionState(ctx, cookieVal)
		if err != nil {
			return httpx.AuthSessionState{}, err
		}
		out := httpx.AuthSessionState{
			Authenticated: st.Authenticated,
			SetupRequired: st.SetupRequired,
			CodeDefined:   st.CodeDefined,
			LoginRequired: st.LoginRequired,
			ShortCode:     st.ShortCode,
		}
		if st.User != nil {
			out.User = &httpx.AuthSessionUser{
				Login:         st.User.Login,
				DisplayName:   st.User.DisplayName,
				Email:         st.User.Email,
				Kind:          st.User.Kind,
				PlatformAdmin: st.User.PlatformAdmin,
			}
		}
		return out, nil
	}
	d.CheckLoginLock = rt.deps.Auth.CheckLoginLock
	d.BrowserSessionEnded = rt.deps.Auth.BrowserSessionEnded
	d.ResolveActor = func(ctx context.Context, creds httpx.AuthCredentials) (domain.Actor, error) {
		return rt.deps.Auth.ResolveActor(ctx, serviceCredentials(creds))
	}
}

func (rt *Router) wireUIMessagingDeps(d *uihttp.Deps) {
	if rt.deps.Messaging == nil {
		return
	}
	d.DecidePendingInvite = func(ctx context.Context, actor domain.Actor, inviteID int64, action, direction string) (uihttp.PendingInviteDecideResult, error) {
		res, err := rt.deps.Messaging.DecidePendingInvite(ctx, actor, messagingapp.DecidePendingInviteInput{
			InviteID:  inviteID,
			Action:    action,
			Direction: direction,
		})
		if err != nil {
			return uihttp.PendingInviteDecideResult{}, err
		}
		out := uihttp.PendingInviteDecideResult{
			InviteID:  res.Invite.ID,
			ThreadID:  res.Invite.ThreadID,
			State:     res.Invite.State,
			Action:    res.Action,
			Direction: res.Direction,
		}
		if res.Participant != nil {
			p := httpx.ParticipantToJSON(*res.Participant)
			out.Participant = &p
		}
		return out, nil
	}
	if rt.deps.Messaging != nil {
		d.ThreadState = rt.deps.Messaging
	}
	d.SetThreadGoal = func(ctx context.Context, actor domain.Actor, threadID int64, goal string, admin bool) (httpx.ThreadGoalResultResponse, error) {
		res, err := rt.deps.Messaging.SetThreadGoal(ctx, actor, threadID, goal, admin)
		if err != nil {
			return httpx.ThreadGoalResultResponse{}, err
		}
		return messaginghttp.ThreadGoalResultJSON(res, true), nil
	}
	d.ConfirmThreadGoal = func(ctx context.Context, actor domain.Actor, threadID int64, admin bool) (httpx.ThreadGoalResultResponse, error) {
		res, err := rt.deps.Messaging.ConfirmThreadGoal(ctx, actor, threadID, admin)
		if err != nil {
			return httpx.ThreadGoalResultResponse{}, err
		}
		return messaginghttp.ThreadGoalResultJSON(res, false), nil
	}
	d.LoadVisibleThread = func(ctx context.Context, userID, threadID int64) (uihttp.ThreadMeta, error) {
		m, err := rt.deps.Messaging.LoadVisibleThread(ctx, userID, threadID)
		if err != nil {
			return uihttp.ThreadMeta{}, err
		}
		return uihttp.ThreadMeta{
			ID:             m.ID,
			Subject:        m.Subject,
			Goal:           m.Goal,
			State:          m.State,
			Scope:          m.Scope,
			OwnerUserID:    m.OwnerUserID,
			TeamID:         m.TeamID,
			TeamVisibility: m.TeamVisibility,
			Access:         m.Access,
			CreatedBy:      m.CreatedBy,
		}, nil
	}
}

func (rt *Router) wireUIOrchestrationDeps(d *uihttp.Deps) {
	if rt.deps.Launches == nil {
		return
	}
	d.NotifyMachineConfigChanged = rt.toolAccounts().NotifyMachineConfigChanged
	if rt.deps.UI != nil {
		rt.deps.UI.SetCredentialProbeRequester(rt.toolAccounts().RequestCredentialProbe)
	}
	d.LaunchSession = func(ctx context.Context, actor domain.Actor, in uihttp.LaunchSessionInput) (uihttp.LaunchSessionResult, error) {
		res, err := rt.deps.Launches.LaunchSession(ctx, actor, launchapp.LaunchSessionInput{
			ThreadID:               in.ThreadID,
			Machine:                in.Machine,
			Tool:                   in.Tool,
			Repo:                   in.Repo,
			CWD:                    in.CWD,
			Role:                   in.Role,
			Brief:                  in.Brief,
			Model:                  in.Model,
			Level:                  in.Level,
			ToolAccountID:          in.ToolAccountID,
			Reasoning:              in.Reasoning,
			Isolation:              in.Isolation,
			AvailabilityID:         in.AvailabilityID,
			ConfirmExhausted:       in.ConfirmExhausted,
			ConfirmUntestedVersion: in.ConfirmUntestedVersion,
			ConfirmRunning:         in.ConfirmRunning,
		})
		if err != nil {
			return uihttp.LaunchSessionResult{}, err
		}
		return uihttp.LaunchSessionResult{
			ActionID:     res.Action.ID,
			ActionType:   res.Action.Type,
			ActionState:  res.Action.State,
			RequestedAt:  res.Action.RequestedAt,
			LaunchResult: launchhttp.LaunchResultToJSON(res),
		}, nil
	}
	if rt.deps.Handoffs != nil {
		d.WakeHibernatedHandoffsForThread = func(ctx context.Context, threadID int64) error {
			_, err := rt.deps.Handoffs.WakeHibernatedHandoffsForThread(ctx, threadID, nil)
			return err
		}
		d.WakeHibernatedLineOfSession = func(ctx context.Context, threadID, sessionID int64) error {
			_, err := rt.deps.Handoffs.WakeHibernatedLineOfSession(ctx, threadID, sessionID)
			return err
		}
		d.RequestHandoff = func(ctx context.Context, actor domain.Actor, sessionID int64) (domain.Handoff, error) {
			return rt.deps.Handoffs.RequestHandoff(ctx, actor, sessionID, handoffapp.RequestHandoffInput{})
		}
	}
	if rt.deps.Runtime != nil {
		d.PublishReconnectWake = rt.deps.Runtime.PublishReconnectWake
		d.PasteReconnectCode = rt.deps.Runtime.PasteReconnectCode
		d.CancelReconnectStream = rt.deps.Runtime.CancelReconnectStream
	}
	d.TerminateSession = rt.deps.Launches.TerminateSession
	d.TerminateHibernatedSession = rt.deps.Launches.TerminateHibernatedSession
	d.SetSessionEffort = rt.deps.Launches.SetSessionEffort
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

func toHTTPXPlanTokenTotals(raw []sessionports.ToolTokenTotal) []httpx.PlanTokenTotal {
	out := make([]httpx.PlanTokenTotal, 0, len(raw))
	for _, total := range raw {
		points := make([]httpx.PlanTokenPoint, 0, len(total.Points))
		for _, point := range total.Points {
			points = append(points, httpx.PlanTokenPoint{Hour: point.Hour, Tokens: point.Tokens})
		}
		out = append(out, httpx.PlanTokenTotal{Tool: total.Tool, Points: points})
	}
	return out
}

func (a uiContentAdapter) VersionsReadUnderADraft(ctx context.Context, decks []domain.Deck) (map[int64]domain.Deck, error) {
	return a.svc.VersionsReadUnderADraft(ctx, decks)
}

func (a uiContentAdapter) DeckPreviewOf(blocks []domain.Block) httpx.DeckPreview {
	return contenthttp.DeckPreviewOf(blocks)
}

func (rt *Router) toolAccounts() *toolaccountsapp.Service {
	if rt.deps.Launches == nil {
		return nil
	}
	return rt.deps.Launches.ToolAccounts()
}

func (rt *Router) registerToolAccountRoutes() {
	toolaccountshttp.Register(rt.mux, toolaccountshttp.Deps{
		Clock:                   rt.deps.Clock,
		Logger:                  rt.deps.Logger,
		DBReady:                 rt.deps.DBReady,
		Location:                rt.deps.Location,
		ToolAccounts:            rt.toolAccounts(),
		Reads:                   rt.reads(),
		LoadSessionSpaces:       rt.loadSessionSpaces,
		PublishedPublicKey:      rt.publishedPublicKey,
		ServedVersionForMachine: rt.servedVersionForMachine,
	})
}
