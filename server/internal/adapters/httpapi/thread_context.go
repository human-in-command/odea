package httpapi

import (
	"context"
	"fmt"
	"net/http"

	"odea/server/internal/app"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func (rt *Router) teamContexts() ports.TeamContextRepository {
	if rt.deps.TeamContexts != nil {
		return rt.deps.TeamContexts
	}
	if rt.deps.UI != nil {
		return rt.deps.UI.TeamContexts()
	}
	return nil
}

func (rt *Router) loadTeamContextTagsByIDs(ctx context.Context, teamIDs []int64) (map[int64][]string, error) {
	if len(teamIDs) == 0 {
		return map[int64][]string{}, nil
	}
	tc := rt.teamContexts()
	if tc == nil {
		return map[int64][]string{}, nil
	}
	return tc.TeamContextTagsByIDs(ctx, teamIDs)
}

// threadContext is what the space filter needs to know about a thread,
// derived at read time (nothing is stored): the projects its sessions worked in, the
// spaces derived from them, and whether the human is awaited there.
type threadContext struct {
	spaces   domain.SpaceSet
	projects []string
	awaitsMe bool
	myWakeup bool
}

// loadThreadContexts derives, for each thread, the projects (repositories owned by the
// user) of its sessions: active agent participants (`thread_participants` whose session has
// not ended) decide alone whenever the thread has any, even when none of them resolves to
// one of the user's projects (the thread then stays untagged); historical sessions (message
// authors, opening session, ended participants) decide only when the thread has no active
// agent participant (e.g. closed threads). See `domain.DeriveThreadContext`. A team's own
// context tags (`teams.context_tags`) play no part: only projects tag a thread.
// A session's project is resolved like a thread participant's (`loadProjectIndex`: link,
// remote through host and key aliases, presences, agent repository name); a merged
// project counts as the project it was merged into. Foreign repositories (team threads)
// are ignored, so nothing leaks from another user's projects.
//
// It also reports whether the user's human is awaited in the thread (an open request or
// question addressed to them, the same rule as "For you") and whether the human set an
// active wake-up there: the interface never hides such a thread.
func (rt *Router) loadThreadContexts(ctx context.Context, userID int64, threadIDs []int64) map[int64]threadContext {
	if rt.deps.UI == nil || userID <= 0 || len(threadIDs) == 0 {
		return make(map[int64]threadContext)
	}
	return threadContextsFromApp(rt.deps.UI.LoadThreadContexts(ctx, userID, threadIDs))
}

// loadThreadContextsWith is loadThreadContexts with a project index the caller already built
// for this request.
func (rt *Router) loadThreadContextsWith(ctx context.Context, userID int64, threadIDs []int64, idx *domain.ProjectIndex) map[int64]threadContext {
	if rt.deps.UI == nil || userID <= 0 || len(threadIDs) == 0 {
		return make(map[int64]threadContext, len(threadIDs))
	}
	return threadContextsFromApp(rt.deps.UI.LoadThreadContextsWith(ctx, userID, threadIDs, idx))
}

func threadContextsFromApp(in map[int64]app.ThreadContext) map[int64]threadContext {
	out := make(map[int64]threadContext, len(in))
	for tid, tc := range in {
		out[tid] = threadContext{
			spaces:   tc.Spaces,
			projects: tc.Projects,
			awaitsMe: tc.AwaitsMe,
			myWakeup: tc.MyWakeup,
		}
	}
	return out
}

// contextModeParam reads the `context` query parameter of a list request: empty
// or `all` means no filter; otherwise it must be a well-formed space key owned
// by the authenticated user. Malformed or unknown keys return 422 invalid_field.
func (rt *Router) contextModeParam(r *http.Request) (string, error) {
	raw := r.URL.Query().Get("context")
	mode, ok := domain.ParseSpaceMode(raw)
	if !ok {
		return "", domain.InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Unknown context filter %q.", raw),
			"Use context=all or a valid space key from GET /api/v3/ui/spaces.",
			apiv3.FieldProblem{Name: "context", Problem: "must be 'all' or a valid space key"},
		)
	}
	if mode == domain.SpaceKeyAll {
		return domain.SpaceKeyAll, nil
	}
	actor, _ := ActorFromContext(r.Context())
	if rt.deps.UI != nil && actor.UserID > 0 {
		exists, err := rt.deps.UI.UserSpaceExists(r.Context(), actor.UserID, mode)
		if err != nil {
			return "", fmt.Errorf("check space %q: %w", mode, err)
		}
		if !exists {
			return "", domain.InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("Unknown space %q.", mode),
				"Use context=all or a space key returned by GET /api/v3/ui/spaces.",
				apiv3.FieldProblem{Name: "context", Problem: "unknown space key"},
			)
		}
	}
	return mode, nil
}

// nonNilContextTags returns a non-nil slice so JSON always serializes `[]` rather than `null`.
func nonNilContextTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

// addOverviewContexts gives the Network view what the work/personal context filter needs:
// each own session its project's `context_tags` (resolved by `loadProjectIndex`, the user's own
// projects only, a merged project counting as the one it was merged into; none otherwise), each
// foreign session its context derived from the threads it takes part in (a team's own tags play
// no part), and each thread its context (`context_tags`, `context_projects`, `awaits_me`,
// `my_wakeup`).
func (rt *Router) addOverviewContexts(ctx context.Context, userID int64, sessions []uiOverviewSession, threads []uiOverviewThread) {
	contexts, threadIDsByCode := rt.addOverviewThreadContexts(ctx, userID, threads)
	rt.addOverviewSessionContexts(ctx, userID, sessions, contexts, threadIDsByCode)
}

// addOverviewThreadContexts derives each thread's context and indexes the threads by the
// codes of their session lines and members.
func (rt *Router) addOverviewThreadContexts(ctx context.Context, userID int64, threads []uiOverviewThread) (map[int64]threadContext, map[string][]int64) {
	threadIDs := make([]int64, 0, len(threads))
	for _, t := range threads {
		threadIDs = append(threadIDs, t.ID)
	}
	contexts := rt.loadThreadContexts(ctx, userID, threadIDs)
	threadIDsByCode := make(map[string][]int64)
	for i := range threads {
		t := &threads[i]
		setThreadContextFields(t, contexts[t.ID])
		if t.ID <= 0 {
			continue
		}
		for _, p := range t.Sessions {
			if p.Code != "" {
				threadIDsByCode[p.Code] = append(threadIDsByCode[p.Code], t.ID)
			}
		}
		for _, code := range t.Members {
			if code != "" {
				threadIDsByCode[code] = append(threadIDsByCode[code], t.ID)
			}
		}
	}
	return contexts, threadIDsByCode
}

// addOverviewSessionContexts attaches each session's derived `spaces`: the user's own project
// for their own sessions, the union of the threads' contexts for a foreign session.
func (rt *Router) addOverviewSessionContexts(ctx context.Context, userID int64, sessions []uiOverviewSession, contexts map[int64]threadContext, threadIDsByCode map[string][]int64) {
	sessionIDs := make([]int64, 0, len(sessions))
	for _, s := range sessions {
		sessionIDs = append(sessionIDs, s.SessionID)
	}
	spacesBySession := rt.loadOverviewSessionSpaces(ctx, userID, sessionIDs)
	for i := range sessions {
		s := &sessions[i]
		if !s.IsMine {
			setOverviewSessionSpaces(s, domain.ForeignSessionSpaceSet(overviewSessionAffiliations(s, contexts, threadIDsByCode)))
			continue
		}
		setOverviewSessionSpaces(s, spacesBySession[s.SessionID])
	}
}

// loadOverviewSessionSpaces resolves each session's own project space set.
func (rt *Router) loadOverviewSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) map[int64]domain.SpaceSet {
	if rt.deps.UI == nil || userID <= 0 || len(sessionIDs) == 0 {
		return make(map[int64]domain.SpaceSet, len(sessionIDs))
	}
	return rt.deps.UI.LoadOverviewSessionSpaces(ctx, userID, sessionIDs)
}

// overviewSessionAffiliations lists the contexts of the threads a foreign session takes
// part in (its own thread lines, its code, its handoff codes).
func overviewSessionAffiliations(s *uiOverviewSession, contexts map[int64]threadContext, threadIDsByCode map[string][]int64) []domain.SpaceSet {
	var affiliations []domain.SpaceSet
	seenTh := make(map[int64]struct{})
	addThread := func(tid int64) {
		if tid <= 0 {
			return
		}
		if _, dup := seenTh[tid]; dup {
			return
		}
		seenTh[tid] = struct{}{}
		affiliations = append(affiliations, contexts[tid].spaces)
	}
	for _, tr := range s.Threads {
		addThread(tr.ThreadID)
	}
	if s.Code != "" {
		for _, tid := range threadIDsByCode[s.Code] {
			addThread(tid)
		}
	}
	for _, hc := range s.HandoffCodes {
		for _, tid := range threadIDsByCode[hc] {
			addThread(tid)
		}
	}
	return affiliations
}

// setThreadContextFields is the typed twin of the threadContextJSON merge: the
// same five keys, with the same non-nil defaults.
func setThreadContextFields(t *uiOverviewThread, c threadContext) {
	projects := c.projects
	if projects == nil {
		projects = []string{}
	}
	t.Spaces = nonNilStrings(c.spaces.Keys)
	t.AllSpaces = c.spaces.AllSpaces
	t.ContextProjects = projects
	t.AwaitsMe = c.awaitsMe
	t.MyWakeup = c.myWakeup
}

// setOverviewSessionSpaces is the typed twin of setItemSpaces for overview sessions.
func setOverviewSessionSpaces(s *uiOverviewSession, set domain.SpaceSet) {
	s.Spaces = nonNilStrings(set.Keys)
	s.AllSpaces = set.AllSpaces
}
