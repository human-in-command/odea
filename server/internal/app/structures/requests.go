package structures

import (
	"context"
	"maps"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) PendingRequests(ctx context.Context, ownerUserID int64) ([]RequestCard, error) {
	pending, err := s.changes.ListPendingStructureChanges(ctx, ownerUserID, nil, nil)
	if err != nil {
		return nil, err
	}
	cards := make([]RequestCard, 0, len(pending))
	for _, request := range pending {
		card, err := s.requestCard(ctx, ownerUserID, request)
		if err != nil {
			return nil, err
		}
		cards = append(cards, card)
	}
	return cards, nil
}

func (s *Service) requestCard(ctx context.Context, ownerUserID int64, request domain.StructureChangeRecord) (RequestCard, error) {
	target, err := s.versions.GetStructureVersion(ctx, ownerUserID, request.StructureID, request.Version)
	if err != nil {
		return RequestCard{}, err
	}
	moves, err := s.movesShown(ctx, ownerUserID, request, target)
	if err != nil {
		return RequestCard{}, err
	}
	card := RequestCard{Request: request, StructureName: target.Name, After: &VersionRef{StructureID: request.StructureID, Number: request.Version}}
	before, after := domain.StructureSnapshot{}, target.Snapshot()
	switch request.Gesture {
	case domain.CrewChangeArchive:
		card.Before, card.After = card.After, nil
		after = domain.StructureSnapshot{}
	case domain.CrewChangeRemove:
		card.Before, card.After = card.After, nil
		before, after = after, before
	case domain.CrewChangeReplace:
		for _, move := range moves {
			before, card.Before = move.Before, &VersionRef{StructureID: move.Crew.StructureID, Number: move.Crew.Version}
		}
	case domain.CrewChangeSwitchMode:
		for _, move := range moves {
			before, after = move.Before, move.After
			card.Before = &VersionRef{StructureID: move.Crew.StructureID, Number: move.Crew.Version}
			card.After = card.Before
			card.ModeBefore, card.ModeAfter = move.Crew.Mode, move.NextMode()
		}
	case domain.CrewChangeEditDraft, domain.CrewChangeValidate:
		if request.BaseVersion > 0 {
			base, err := s.versions.GetStructureVersion(ctx, ownerUserID, request.StructureID, request.BaseVersion)
			if err != nil {
				return RequestCard{}, err
			}
			before, card.Before = base.Snapshot(), &VersionRef{StructureID: request.StructureID, Number: request.BaseVersion}
		}
	}
	card.Comparison = domain.CompareStructures(before, after)
	card.SessionsBefore, card.SessionsAfter = before.Structure.Plan.SessionsWhenFull(), after.Structure.Plan.SessionsWhenFull()
	for index := range moves {
		if moves[index], err = s.withLinked(ctx, moves[index]); err != nil {
			return RequestCard{}, err
		}
	}
	card.HeldSeats = domain.HeldSeatsOf(moves)
	if request.Gesture != domain.CrewChangeRemove {
		card.StayingThreads = domain.ThreadsStayingOpen(moves)
	}
	card.Crews = make([]domain.CrewAtWork, 0, len(moves))
	for _, move := range moves {
		crew := move.Crew
		crew.EmptySeats = crew.CountEmptySeats(move.Before.Structure.Plan)
		card.Crews = append(card.Crews, crew)
	}
	shownDocuments, err := s.loadCrewDocuments(ctx, card.Crews)
	if err != nil {
		return RequestCard{}, err
	}
	if request.Gesture != domain.CrewChangeSwitchMode {
		card.OpenThreads = after.Structure.Plan.ThreadsOpenToOutside()
	}
	if len(card.OpenThreads) > 0 {
		card.Documents = after.Documents
		shownDocuments = slices.AppendSeq(shownDocuments, maps.Values(after.Documents))
	}
	card.DocumentTitles, err = s.documents.ReadableDocumentTitles(ctx, ownerUserID, shownDocuments)
	if err != nil {
		return card, err
	}
	if request.Gesture == domain.CrewChangeRemove && len(moves) == 1 && s.removalPreview != nil {
		preview, err := s.buildRemovalPreview(ctx, ownerUserID, moves[0].Crew, target)
		if err != nil {
			return card, err
		}
		card.RemovalPreview = &preview
	}
	return card, nil
}

func (s *Service) movesShown(ctx context.Context, ownerUserID int64, request domain.StructureChangeRecord, target domain.StructureVersion) ([]domain.CrewMove, error) {
	switch request.Gesture {
	case domain.CrewChangeInstall:
		return nil, nil
	case domain.CrewChangeEditDraft, domain.CrewChangeValidate:
		crews, err := s.crews.ListCrewsHeadingTo(ctx, ownerUserID, request.StructureID)
		if err != nil {
			return nil, err
		}
		return s.movesTo(ctx, ownerUserID, crews, target)
	}
	return s.movesOfOneCrew(ctx, ownerUserID, request, target, s.crews.GetCrewAtWork)
}
