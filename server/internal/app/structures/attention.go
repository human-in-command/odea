package structures

import (
	"context"
	"log/slog"

	"odea/server/internal/domain"
)

func (s *Service) attention(ctx context.Context, editor domain.StructureEditor, crews []domain.CrewAtWork) ([]domain.Attention, error) {
	var found []domain.Attention
	for _, crew := range crews {
		ofCrew, err := s.crewAttention(ctx, editor, crew.Crew)
		if err != nil {
			return nil, err
		}
		found = append(found, ofCrew...)
	}
	return found, nil
}

func (s *Service) ListedAttention(ctx context.Context, actor domain.Actor, records []domain.StructureRecord) (map[int64][]domain.Attention, error) {
	editor, refusal := domain.StructureEditorOf(actor)
	if refusal != nil {
		return nil, refusal
	}
	found := map[int64][]domain.Attention{}
	for _, record := range records {
		crews, _, err := s.seenCrews(ctx, editor, record.ID)
		if err != nil {
			return nil, err
		}
		if found[record.ID], err = s.attentionOf(ctx, editor, record.ID, crews); err != nil {
			return nil, err
		}
	}
	return found, nil
}

func (s *Service) attentionOf(ctx context.Context, editor domain.StructureEditor, structureID int64, crews []domain.CrewAtWork) ([]domain.Attention, error) {
	found, err := s.attention(ctx, editor, crews)
	if err == nil || ctx.Err() != nil {
		return found, ctx.Err()
	}
	slog.ErrorContext(ctx, "what needs attention could not be read", slog.Int64("structure_id", structureID), slog.Any("error", err))
	return nil, nil
}

func (s *Service) crewAttention(ctx context.Context, editor domain.StructureEditor, crew domain.Crew) ([]domain.Attention, error) {
	if crew.RemovedAt != nil {
		return nil, nil
	}
	var seat domain.SeatKey
	if editor.SessionID != nil {
		held, crewID, err := s.seats.GetSessionSeat(ctx, editor.OwnerUserID, *editor.SessionID)
		if err != nil || held == "" || crewID != crew.ID {
			return nil, err
		}
		seat = held
	}
	facts, err := s.attentionFacts(ctx, editor.OwnerUserID, crew)
	if err != nil {
		return nil, err
	}
	found := facts.Attention(s.clock.Now())
	if editor.SessionID != nil {
		found = facts.Plan.AttentionSeenFrom(seat, found)
	}
	return s.withReadableThreads(ctx, editor.Actor, found)
}

func (s *Service) attentionFacts(ctx context.Context, ownerUserID int64, crew domain.Crew) (domain.AttentionFacts, error) {
	facts, err := s.awaited.ReadAttentionFacts(ctx, ownerUserID, crew.ID, s.clock.Now())
	if err != nil {
		return facts, err
	}
	version, err := s.versions.GetStructureVersion(ctx, ownerUserID, crew.StructureID, crew.Version)
	if err != nil {
		return facts, err
	}
	facts.Crew, facts.Plan = crew, version.Snapshot().Structure.Plan
	if facts.Work, _, err = s.works.ReadCrewWork(ctx, crew.ID, domain.AskedGesture{}); err != nil {
		return facts, err
	}
	facts.Agreements, err = s.agreements.ListPendingAgreements(ctx, crew.ID)
	return facts, err
}

func (s *Service) withReadableThreads(ctx context.Context, actor domain.Actor, found []domain.Attention) ([]domain.Attention, error) {
	for index := range found {
		if found[index].ThreadID == 0 {
			found[index].MessageID = 0
			continue
		}
		isReadable, err := s.readable.CanReadThread(ctx, actor, found[index].ThreadID)
		if err != nil {
			return nil, err
		}
		if !isReadable {
			found[index].ThreadID, found[index].MessageID = 0, 0
			continue
		}
		thread, err := s.readable.LoadThread(ctx, found[index].ThreadID)
		if err != nil {
			return nil, err
		}
		found[index].ThreadSubject = thread.Subject
	}
	return found, nil
}
