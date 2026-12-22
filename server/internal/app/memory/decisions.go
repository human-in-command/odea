package memory

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

// decisionBatch is how many candidate records one read asks for.
const decisionBatch = 200

// Decisions reads the decisions of answered cards and of thread registers. It
// is the one source of decisions: it alone applies who sees each of them.
type Decisions struct {
	access  memoryports.ThreadAccess
	records memoryports.DecisionRecords
}

var _ memoryports.DecisionSource = (*Decisions)(nil)

// NewDecisions creates the decision source.
func NewDecisions(access memoryports.ThreadAccess, records memoryports.DecisionRecords) *Decisions {
	return &Decisions{access: access, records: records}
}

// ThreadDecisions returns the latest decisions of one thread.
func (d *Decisions) ThreadDecisions(ctx context.Context, actor domain.Actor, threadID int64, limit int) ([]domain.MemoryDecision, error) {
	if threadID <= 0 {
		return []domain.MemoryDecision{}, nil
	}
	return d.collect(ctx, actor, decisionRequest{filter: memoryports.DecisionFilter{ThreadID: threadID}, limit: limit})
}

// ProjectDecisions returns the latest decisions of the calling session's
// project taken outside threadID. A caller without a project has none.
func (d *Decisions) ProjectDecisions(ctx context.Context, actor domain.Actor, threadID int64, limit int) ([]domain.MemoryDecision, error) {
	return d.collect(ctx, actor, decisionRequest{
		filter:     memoryports.DecisionFilter{ExcludeThreadID: threadID},
		limit:      limit,
		ownProject: true,
	})
}

// SearchDecisions returns at most query.Limit decisions matching the query,
// strictly before its cursor.
func (d *Decisions) SearchDecisions(ctx context.Context, actor domain.Actor, query domain.MemorySearchQuery) ([]domain.MemoryDecision, error) {
	return d.collect(ctx, actor, decisionRequest{
		filter:  memoryports.DecisionFilter{ThreadID: query.ThreadID, Terms: query.Terms, Before: query.Before},
		limit:   query.Limit,
		project: query.Project,
	})
}

// decisionRequest is one read of the source: the candidates to look at and
// what to keep of them.
type decisionRequest struct {
	filter     memoryports.DecisionFilter
	limit      int
	project    string // keep only the project of this name
	ownProject bool   // keep only the caller's project
}

// decisionViewer holds what one read learns about its caller.
type decisionViewer struct {
	actor    domain.Actor
	projects *domain.ProjectIndex
	own      int64 // the caller's project, 0 if none
	access   map[int64]domain.ThreadReadAccess
}

func (d *Decisions) collect(ctx context.Context, actor domain.Actor, req decisionRequest) ([]domain.MemoryDecision, error) {
	out := []domain.MemoryDecision{}
	if d == nil || d.access == nil || d.records == nil || req.limit <= 0 ||
		(actor.Kind != domain.ActorSession && actor.Kind != domain.ActorOperator) {
		return out, nil
	}
	viewer, err := d.viewer(ctx, actor)
	if err != nil {
		return nil, err
	}
	if req.ownProject && viewer.own == 0 {
		return out, nil
	}
	filter := req.filter
	filter.ViewerUserID, filter.ViewerAgentID, filter.Limit = actor.UserID, actor.AgentID, decisionBatch
	for {
		records, err := d.records.ListDecisionRecords(ctx, filter)
		if err != nil {
			return nil, fmt.Errorf("list decision records: %w", err)
		}
		for _, r := range records {
			decision, keep, err := d.read(ctx, viewer, req, r)
			if err != nil {
				return nil, err
			}
			if !keep {
				continue
			}
			out = append(out, decision)
			if len(out) == req.limit {
				domain.SortMemoryDecisionPage(out)
				return out, nil
			}
		}
		if len(records) < filter.Limit {
			domain.SortMemoryDecisionPage(out)
			return out, nil
		}
		filter.After = recordKey(records[len(records)-1])
	}
}

func (d *Decisions) viewer(ctx context.Context, actor domain.Actor) (*decisionViewer, error) {
	projects, err := d.records.Projects(ctx, actor.UserID)
	if err != nil {
		return nil, fmt.Errorf("load projects of user %d: %w", actor.UserID, err)
	}
	v := &decisionViewer{actor: actor, projects: projects, access: map[int64]domain.ThreadReadAccess{}}
	if actor.Kind != domain.ActorSession || actor.SessionID <= 0 {
		return v, nil
	}
	in, err := d.records.SessionProject(ctx, actor.SessionID)
	if errors.Is(err, domain.ErrNotFound) {
		return v, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read project of session %d: %w", actor.SessionID, err)
	}
	if repo, ok := projects.Resolve(in); ok {
		v.own = repo.ID
	}
	return v, nil
}

// read turns a record into the decision the viewer sees, if it sees one.
func (d *Decisions) read(ctx context.Context, v *decisionViewer, req decisionRequest, r memoryports.DecisionRecord) (domain.MemoryDecision, bool, error) {
	decision, facts, ok := decisionOf(r)
	if !ok || (req.filter.Before != nil && !domain.MemoryDecisionBefore(decision, *req.filter.Before)) {
		return domain.MemoryDecision{}, false, nil
	}
	var repo domain.ProjectIndexRepo
	found := false
	// Only the caller's own sessions resolve among the caller's projects.
	if r.PosterUserID == v.actor.UserID {
		repo, found = v.projects.Resolve(r.Project)
	}
	inOwn := found && v.own != 0 && repo.ID == v.own
	if (req.ownProject && !inOwn) || (req.project != "" && (!found || !domain.MemoryProjectMatches(repo, req.project))) {
		return domain.MemoryDecision{}, false, nil
	}
	access, known := v.access[decision.ThreadID]
	if !known {
		got, err := d.access.ThreadReadAccess(ctx, v.actor, decision.ThreadID)
		if err != nil {
			return domain.MemoryDecision{}, false, fmt.Errorf("read access to thread %d: %w", decision.ThreadID, err)
		}
		access = got
		v.access[decision.ThreadID] = got
	}
	facts.ThreadScope = r.ThreadScope
	facts.SameOwner = r.ThreadOwnerUserID != 0 && r.ThreadOwnerUserID == v.actor.UserID
	facts.InCallerProject = inOwn
	return decision, domain.MemoryDecisionVisible(access, facts), nil
}

func decisionOf(r memoryports.DecisionRecord) (domain.MemoryDecision, domain.MemoryDecisionFacts, bool) {
	switch {
	case r.Card != nil:
		decision, ok := domain.MemoryDecisionFromCard(*r.Card)
		return decision, domain.MemoryDecisionFacts{Source: domain.MemoryDecisionSourceCard, MessageID: r.Card.MessageID}, ok
	case r.Register != nil:
		decision, ok := domain.MemoryDecisionFromRegister(*r.Register)
		return decision, domain.MemoryDecisionFacts{Source: domain.MemoryDecisionSourceRegister, MessageID: r.RegisterMessageID}, ok
	default:
		return domain.MemoryDecision{}, domain.MemoryDecisionFacts{}, false
	}
}

func recordKey(r memoryports.DecisionRecord) *memoryports.DecisionKey {
	if r.Card != nil {
		key := &memoryports.DecisionKey{ID: r.Card.MessageID, Source: domain.MemoryDecisionSourceCard}
		if r.Card.AnsweredAt != nil {
			key.At = *r.Card.AnsweredAt
		}
		return key
	}
	return &memoryports.DecisionKey{At: r.Register.At, ID: r.Register.ID, Source: domain.MemoryDecisionSourceRegister}
}
