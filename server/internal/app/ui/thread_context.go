package ui

import (
	"context"
	"errors"
	"log/slog"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// ThreadContext holds the derived work/personal space set, resolved project
// names, and human attention flags for a thread.
type ThreadContext struct {
	Spaces   domain.SpaceSet
	Projects []string
	AwaitsMe bool
	MyWakeup bool
	// Unread names the parts above that could not be read.
	Unread []apiv3.UnreadPart
}

// resolveSessionProjectForUser resolves a session's project against idx. On
// another user's machine only the linked repository counts so nothing is
// inferred from a foreign working copy.
func resolveSessionProjectForUser(in domain.SessionProjectInput, machineOwner, userID int64, idx *domain.ProjectIndex) (domain.ProjectIndexRepo, bool) {
	if machineOwner != userID {
		in = domain.SessionProjectInput{RepositoryID: in.RepositoryID}
	}
	return idx.Resolve(in)
}

// LoadThreadContexts derives each thread's project context, awaiting-human
// flag, and active human wakeup flag. A failed read
// keeps the rest and is named in Unread.
func (s *Service) LoadThreadContexts(ctx context.Context, userID int64, threadIDs []int64) map[int64]ThreadContext {
	if s == nil || s.stores.ThreadContext == nil || userID <= 0 || len(threadIDs) == 0 {
		return make(map[int64]ThreadContext)
	}
	idx, err := s.LoadProjectIndex(ctx, userID)
	return s.LoadThreadContextsWith(ctx, userID, threadIDs, idx, err)
}

// LoadThreadContextsWith is LoadThreadContexts with a preloaded project index and the error of
// its read. An unreadable index names project_index and marks every thread's spaces unreadable.
func (s *Service) LoadThreadContextsWith(ctx context.Context, userID int64, threadIDs []int64, idx *domain.ProjectIndex, idxErr error) map[int64]ThreadContext {
	out := make(map[int64]ThreadContext, len(threadIDs))
	if s == nil || s.stores.ThreadContext == nil || userID <= 0 || len(threadIDs) == 0 {
		return out
	}

	unread := shared.NewUnreadParts(nil)
	indexRead := unread.Read(ctx, apiv3.UnreadPartProjectIndex, idxErr)
	rows, err := s.stores.ThreadContext.ListThreadSessionProjectRows(ctx, threadIDs)
	rowsRead := indexRead && unread.Read(ctx, apiv3.UnreadPartThreadProjects, err)
	var currentProjects, historyProjects map[int64][]domain.ProjectIndexRepo
	var hasCurrent map[int64]bool
	if rowsRead {
		currentProjects, historyProjects, hasCurrent = threadProjectsOf(rows, userID, idx)
	}

	awaits := make(map[int64]bool)
	tids, err := s.stores.ThreadContext.ListThreadsAwaitingUser(ctx, threadIDs, userID)
	if unread.Read(ctx, apiv3.UnreadPartAwaitingHuman, err) {
		for _, tid := range tids {
			awaits[tid] = true
		}
	}

	wakeups := make(map[int64]bool)
	tids, err = s.stores.ThreadContext.ListThreadsWithUserWakeup(ctx, threadIDs, userID)
	if unread.Read(ctx, apiv3.UnreadPartHumanWakeup, err) {
		for _, tid := range tids {
			wakeups[tid] = true
		}
	}

	for _, tid := range threadIDs {
		spaces, names := domain.DeriveThreadContext(currentProjects[tid], historyProjects[tid], hasCurrent[tid])
		if !indexRead || !rowsRead {
			// no rows read: unclassified would show the thread under any filter
			spaces, names = domain.SpaceSet{Unreadable: true}, nil
		}
		out[tid] = ThreadContext{
			Spaces:   spaces,
			Projects: names,
			AwaitsMe: awaits[tid],
			MyWakeup: wakeups[tid],
			Unread:   unread.List(),
		}
	}
	return out
}

// threadProjectsOf resolves the projects of each thread's session rows for userID: the
// current ones, the whole history, and the threads that have a current agent session.
func threadProjectsOf(rows []uiports.ThreadSessionProjectRow, userID int64, idx *domain.ProjectIndex) (current, history map[int64][]domain.ProjectIndexRepo, hasCurrent map[int64]bool) {
	current = make(map[int64][]domain.ProjectIndexRepo)
	history = make(map[int64][]domain.ProjectIndexRepo)
	hasCurrent = make(map[int64]bool)
	for _, row := range rows {
		if row.IsCurrent && !row.IsHuman {
			hasCurrent[row.ThreadID] = true
		}
		p, ok := resolveSessionProjectForUser(row.Input, row.MachineOwner, userID, idx)
		if !ok {
			continue
		}
		if row.IsCurrent {
			current[row.ThreadID] = append(current[row.ThreadID], p)
		}
		history[row.ThreadID] = append(history[row.ThreadID], p)
	}
	return current, history, hasCurrent
}

// UserSpaceExists reports whether key is an existing space owned by userID.
func (s *Service) UserSpaceExists(ctx context.Context, userID int64, key string) (bool, error) {
	if s == nil || s.stores.ThreadContext == nil || userID <= 0 {
		return false, nil
	}
	return s.stores.ThreadContext.UserSpaceExists(ctx, userID, key)
}

// LoadOverviewRequestedLevels parses the launch level requested for each session, from the
// same read as LoadOverviewSessionSpaces. Best effort: a failed read leaves the map empty.
func (s *Service) LoadOverviewRequestedLevels(ctx context.Context, sessionIDs []int64) map[int64]string {
	out := make(map[int64]string)
	if s == nil || s.stores.ThreadContext == nil || len(sessionIDs) == 0 {
		return out
	}
	rows, err := s.stores.ThreadContext.ListOverviewSessionExtras(ctx, sessionIDs)
	if err != nil {
		slog.WarnContext(ctx, "requested launch levels could not be read", "error", err)
		return out
	}
	for _, row := range rows {
		if level := domain.ParseActionLaunchLevel(row.Parameters); level != "" {
			out[row.SessionID] = level
		}
	}
	return out
}

// LoadOverviewSessionSpaces resolves each session's own project space set. A failed read
// marks every requested session unreadable, so a space filter never shows it by default,
// and is named in the returned parts.
func (s *Service) LoadOverviewSessionSpaces(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.SpaceSet, []apiv3.UnreadPart) {
	projects, idxErr, rowsErr := s.loadOverviewSessionProjects(ctx, userID, sessionIDs)
	spacesBySession := make(map[int64]domain.SpaceSet, len(projects))
	if idxErr != nil || rowsErr != nil {
		unread := shared.NewUnreadParts(nil)
		unread.Read(ctx, apiv3.UnreadPartProjectIndex, idxErr)
		unread.Read(ctx, apiv3.UnreadPartSessionProjects, rowsErr)
		for _, id := range sessionIDs {
			spacesBySession[id] = domain.SpaceSet{Unreadable: true}
		}
		return spacesBySession, unread.List()
	}
	for id, p := range projects {
		spacesBySession[id] = domain.SpaceSet{
			Keys:      domain.UnionSpaceKeys([][]string{p.Spaces}),
			AllSpaces: p.AllSpaces,
		}
	}
	return spacesBySession, nil
}

// LoadOverviewSessionProjects resolves each session's own project (spaces and display name)
// in one pass. A failed read is logged and leaves the map empty.
func (s *Service) LoadOverviewSessionProjects(ctx context.Context, userID int64, sessionIDs []int64) map[int64]domain.ProjectIndexRepo {
	projectsBySession, idxErr, rowsErr := s.loadOverviewSessionProjects(ctx, userID, sessionIDs)
	if err := errors.Join(idxErr, rowsErr); err != nil {
		slog.WarnContext(ctx, "session projects could not be read", "error", err)
		return make(map[int64]domain.ProjectIndexRepo)
	}
	return projectsBySession
}

// loadOverviewSessionProjects resolves each session's own project in one pass. It returns
// the errors of the project index and of the session rows separately: a caller that names
// the failed read needs to know which one failed.
func (s *Service) loadOverviewSessionProjects(ctx context.Context, userID int64, sessionIDs []int64) (map[int64]domain.ProjectIndexRepo, error, error) {
	projectsBySession := make(map[int64]domain.ProjectIndexRepo, len(sessionIDs))
	if s == nil || s.stores.ThreadContext == nil || userID <= 0 || len(sessionIDs) == 0 {
		return projectsBySession, nil, nil
	}
	idx, idxErr := s.LoadProjectIndex(ctx, userID)
	if idxErr != nil {
		return projectsBySession, idxErr, nil
	}
	rows, rowsErr := s.stores.ThreadContext.ListOverviewSessionExtras(ctx, sessionIDs)
	if rowsErr != nil {
		return projectsBySession, nil, rowsErr
	}
	for _, row := range rows {
		if p, ok := resolveSessionProjectForUser(row.Input, row.MachineOwner, userID, idx); ok {
			projectsBySession[row.SessionID] = p
		}
	}
	return projectsBySession, nil, nil
}
