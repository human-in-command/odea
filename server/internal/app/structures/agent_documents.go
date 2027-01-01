package structures

import (
	"context"
	"maps"
	"slices"

	"odea/server/internal/domain"
)

func (s *Service) hasClosedDocument(ctx context.Context, actor domain.Actor, editor domain.StructureEditor, version domain.StructureVersion) (bool, error) {
	if editor.SessionID == nil || version.State() != domain.StructureVersionDraft {
		return false, nil
	}
	readable, err := s.agentDocumentTitles(ctx, actor, editor.OwnerUserID, version.Documents)
	return domain.HasClosedDocument(version.Documents, readable), err
}

func (s *Service) agentDocumentTitles(ctx context.Context, actor domain.Actor, ownerUserID int64, documents map[domain.PlanDocumentKey]int64) (map[int64]string, error) {
	documentIDs := slices.Compact(slices.Sorted(maps.Values(documents)))
	titles, err := s.documents.ReadableDocumentTitles(ctx, ownerUserID, documentIDs)
	if err != nil || len(titles) == 0 {
		return titles, err
	}
	threads, err := s.documents.ListDocumentThreads(ctx, documentIDs)
	if err != nil {
		return nil, err
	}
	reads := map[int64]bool{}
	for _, documentID := range documentIDs {
		isReadable := false
		for _, threadID := range threads[documentID] {
			if _, known := reads[threadID]; !known {
				access, err := s.threadAccess.ThreadReadAccess(ctx, actor, threadID)
				if err != nil {
					return nil, err
				}
				reads[threadID] = access.ReadsContent()
			}
			isReadable = isReadable || reads[threadID]
		}
		if !isReadable {
			delete(titles, documentID)
		}
	}
	return titles, nil
}
