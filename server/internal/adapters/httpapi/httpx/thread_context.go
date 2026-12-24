package httpx

import (
	"context"
	"fmt"
	"net/http"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

func (rd *ReadModel) teamContexts() ports.TeamContextRepository {
	if rd.Teams != nil {
		return rd.Teams
	}
	if rd.UI != nil {
		return rd.UI.TeamContexts()
	}
	return nil
}

func (rd *ReadModel) LoadTeamContextTagsByIDs(ctx context.Context, teamIDs []int64) (map[int64][]string, error) {
	if len(teamIDs) == 0 {
		return map[int64][]string{}, nil
	}
	tc := rd.teamContexts()
	if tc == nil {
		return map[int64][]string{}, nil
	}
	return tc.TeamContextTagsByIDs(ctx, teamIDs)
}

// ThreadContext is what the space filter needs to know about a thread,
// derived at read time (nothing is stored): the projects its sessions worked in, the
// spaces derived from them, and whether the human is awaited there.
type ThreadContext struct {
	Spaces   domain.SpaceSet
	Projects []string
	AwaitsMe bool
	MyWakeup bool
	Unread   []apiv3.UnreadPart
}

// LoadThreadContexts derives, for each thread, the projects (repositories owned by the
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
func (rd *ReadModel) LoadThreadContexts(ctx context.Context, userID int64, threadIDs []int64) map[int64]ThreadContext {
	if rd.LoadContexts == nil || userID <= 0 || len(threadIDs) == 0 {
		return make(map[int64]ThreadContext)
	}
	return rd.LoadContexts(ctx, userID, threadIDs)
}

// LoadThreadContextsWith is loadThreadContexts with a project index the caller already built
// for this request, and the error of its read.
func (rd *ReadModel) LoadThreadContextsWith(ctx context.Context, userID int64, threadIDs []int64, idx *domain.ProjectIndex, idxErr error) map[int64]ThreadContext {
	if rd.UI == nil || userID <= 0 || len(threadIDs) == 0 {
		return make(map[int64]ThreadContext, len(threadIDs))
	}
	return rd.LoadContextsWith(ctx, userID, threadIDs, idx, idxErr)
}

// ContextModeParam reads the `context` query parameter of a list request: empty
// or `all` means no filter; otherwise it must be a well-formed space key owned
// by the authenticated user. Malformed or unknown keys return 422 invalid_field.
func (rd *ReadModel) ContextModeParam(r *http.Request) (string, error) {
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
	if rd.UI != nil && actor.UserID > 0 {
		exists, err := rd.UI.UserSpaceExists(r.Context(), actor.UserID, mode)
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

// NonNilContextTags returns a non-nil slice so JSON always serializes `[]` rather than `null`.
func NonNilContextTags(tags []string) []string {
	if tags == nil {
		return []string{}
	}
	return tags
}

// LoadOverviewSessionSpaces resolves each session's own project space set, with the
// parts that could not be read.
func (rd *ReadModel) LoadOverviewSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	if rd.UI == nil || userID <= 0 || len(sessionIDs) == 0 {
		return make(map[int64]domain.SpaceSet, len(sessionIDs)), nil
	}
	return rd.UI.LoadOverviewSessionSpaces(ctx, userID, sessionIDs)
}

// LoadOverviewSessionProjects resolves each session's own project (spaces and display name).
func (rd *ReadModel) LoadOverviewSessionProjects(ctx context.Context, userID int64, sessionIDs []int64) map[int64]domain.ProjectIndexRepo {
	if rd.UI == nil || userID <= 0 || len(sessionIDs) == 0 {
		return make(map[int64]domain.ProjectIndexRepo, len(sessionIDs))
	}
	return rd.UI.LoadOverviewSessionProjects(ctx, userID, sessionIDs)
}

// LoadOverviewRequestedLevels parses the launch level requested for each session.
func (rd *ReadModel) LoadOverviewRequestedLevels(ctx context.Context, sessionIDs []int64) map[int64]string {
	if rd.UI == nil || len(sessionIDs) == 0 {
		return map[int64]string{}
	}
	return rd.UI.LoadOverviewRequestedLevels(ctx, sessionIDs)
}
