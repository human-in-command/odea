package orchestration

import (
	"context"

	orchestrationports "odea/server/internal/ports/orchestration"
)

func (s *Service) ListSessionPathCandidates(ctx context.Context, ownerUserID int64, code, handle string) ([]orchestrationports.SessionPathCandidateRow, error) {
	return s.stores.Routing.ListSessionPathCandidates(ctx, ownerUserID, code, handle)
}

// ThreadSubject returns the subject of a thread, empty when it cannot be read.
func (s *Service) ThreadSubject(ctx context.Context, threadID int64) string {
	subject, err := s.stores.Routing.GetThreadSubject(ctx, threadID)
	if err != nil {
		return ""
	}
	return subject
}
