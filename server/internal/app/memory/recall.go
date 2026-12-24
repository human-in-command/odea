package memory

import (
	"context"
	"errors"
	"fmt"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
	"odea/shared/apiv3"
)

// errRecallNotWired stops a recall that lacks a source: an incomplete recall
// would read as a thread with nothing to show.
var errRecallNotWired = errors.New("memory recall: a source is missing")

// WithRecall gives the service what a recall reads, and returns it.
func (s *Service) WithRecall(content memoryports.ThreadContent, records memoryports.RecallSource) *Service {
	s.content, s.records = content, records
	return s
}

// Recall returns the bounded recall of one thread the actor may read.
func (s *Service) Recall(ctx context.Context, actor domain.Actor, threadID int64) (apiv3.MemoryRecallResponse, error) {
	var out apiv3.MemoryRecallResponse
	if s == nil || s.content == nil {
		return out, errRecallNotWired
	}
	thread, access, err := s.content.AuthorizeThreadContent(ctx, actor, threadID)
	if err != nil {
		return out, err
	}
	if !access.ReadsContent() || s.records == nil || s.decisions == nil {
		return out, errRecallNotWired
	}
	in, err := s.recallInput(ctx, actor, thread, access.ReadsFrom)
	if err != nil {
		return out, fmt.Errorf("recall of thread %d: %w", threadID, err)
	}
	recall := domain.RenderMemoryRecall(in)
	return apiv3.MemoryRecallResponse{ThreadID: thread.ID, Text: recall.Text, Cut: recall.Cut}, nil
}

// recallInput gathers a recall. Each list asks for one item more than it shows,
// so the rendering knows when it leaves some out.
func (s *Service) recallInput(ctx context.Context, actor domain.Actor, thread domain.Thread, readsFrom int64) (domain.MemoryRecallInput, error) {
	in := domain.MemoryRecallInput{Thread: domain.MemoryRecallThread{
		ID: thread.ID, Subject: thread.Subject, Goal: thread.Goal, State: thread.State,
	}}
	var err error
	if in.Thread.OpenCards, err = s.records.OpenCards(ctx, thread.ID, readsFrom); err != nil {
		return in, err
	}
	if in.Thread.WaitingRequests, err = s.records.WaitingRequests(ctx, actor, thread.ID, readsFrom); err != nil {
		return in, err
	}
	if in.ThreadDecisions, err = s.decisions.ThreadDecisions(ctx, actor, thread.ID, domain.MemoryRecallThreadDecisions+1); err != nil {
		return in, err
	}
	// Only a session that took over another reads what its note predates; the
	// line counts decisions already fetched, so it counts only those the
	// session may read.
	if actor.Kind == domain.ActorSession && actor.SessionID > 0 {
		if in.NoteSince, err = s.records.SuccessorNoteDeposit(ctx, actor.SessionID); err != nil {
			return in, err
		}
	}
	if in.ProjectDecisions, err = s.decisions.ProjectDecisions(ctx, actor, thread.ID, domain.MemoryRecallProjectDecisions+1); err != nil {
		return in, err
	}
	if in.Pinned, err = s.records.PinnedDocuments(ctx, actor, thread.ID); err != nil {
		return in, err
	}
	in.Messages, err = s.records.LatestMessages(ctx, actor.UserID, thread.ID, readsFrom, domain.MemoryRecallMessages+1)
	return in, err
}
