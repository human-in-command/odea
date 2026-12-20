package app

import (
	"context"

	"odea/server/internal/ports"
)

// ListAnnouncementsForMessages returns announcements and their active takers for
// the given message IDs.
func (s *MessagingService) ListAnnouncementsForMessages(ctx context.Context, msgIDs []int64) ([]ports.AnnouncementRow, error) {
	return s.repo.ListAnnouncementsForMessages(ctx, msgIDs)
}

// LookupThreadTeams returns team and organization metadata for the given team IDs.
func (s *MessagingService) LookupThreadTeams(ctx context.Context, teamIDs []int64) (map[int64]ports.ThreadTeamMeta, error) {
	return s.repo.LookupThreadTeams(ctx, teamIDs)
}

// ListThreadSessionNames resolves current session role names for handle#code
// references found in threadID, keeping only refs present in refs.
func (s *MessagingService) ListThreadSessionNames(ctx context.Context, threadID int64, refs map[string]string) (map[string]string, error) {
	if len(refs) == 0 {
		return nil, nil
	}
	codes := make([]string, 0, len(refs))
	for _, code := range refs {
		codes = append(codes, code)
	}
	raw, err := s.repo.ListThreadSessionNames(ctx, threadID, codes)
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
func (s *MessagingService) ListThreadWakeupsRaw(ctx context.Context, threadID int64) ([]ports.RawThreadWakeup, error) {
	return s.repo.ListThreadWakeupsRaw(ctx, threadID)
}
