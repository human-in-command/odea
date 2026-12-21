package messaging

import (
	"context"

	messagingports "odea/server/internal/ports/messaging"
)

// ListAnnouncementsForMessages returns announcements and their active takers for
// the given message IDs.
func (s *Service) ListAnnouncementsForMessages(ctx context.Context, msgIDs []int64) ([]messagingports.AnnouncementRow, error) {
	return s.stores.ThreadView.ListAnnouncementsForMessages(ctx, msgIDs)
}

// LookupThreadTeams returns team and organization metadata for the given team IDs.
func (s *Service) LookupThreadTeams(ctx context.Context, teamIDs []int64) (map[int64]messagingports.ThreadTeamMeta, error) {
	return s.stores.ThreadView.LookupThreadTeams(ctx, teamIDs)
}

// ListThreadSessionNames resolves current session role names for handle#code
// references found in threadID, keeping only refs present in refs.
func (s *Service) ListThreadSessionNames(ctx context.Context, threadID int64, refs map[string]string) (map[string]string, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	codes := make([]string, 0, len(refs))
	for _, code := range refs {
		codes = append(codes, code)
	}
	raw, err := s.stores.ThreadView.ListThreadSessionNames(ctx, threadID, codes)
	if err != nil {
		return nil, err
	}
	names := make(map[string]string, len(raw))
	for ref, name := range raw {
		if refs[ref] != "" {
			names[ref] = name
		}
	}
	return names, nil
}

// ListThreadWakeupsRaw returns the raw wakeup rows of threadID with setter metadata.
func (s *Service) ListThreadWakeupsRaw(ctx context.Context, threadID int64) ([]messagingports.RawThreadWakeup, error) {
	return s.stores.ThreadView.ListThreadWakeupsRaw(ctx, threadID)
}
