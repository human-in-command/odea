package memory

import (
	"context"
	"fmt"

	"odea/server/internal/domain"
	memoryports "odea/server/internal/ports/memory"
)

// Service serves the memory of threads: search, decisions and recall.
type Service struct {
	access    memoryports.ThreadAccess
	decisions memoryports.DecisionSource
	content   memoryports.ThreadContent
	records   memoryports.RecallSource
}

// NewService creates a Service reading thread access from access and
// decisions from decisions.
func NewService(access memoryports.ThreadAccess, decisions memoryports.DecisionSource) *Service {
	return &Service{access: access, decisions: decisions}
}

// Access returns how far actor may read threadID. It fails closed: without
// an access source, on an error or on an unknown level, the answer is none.
func (s *Service) Access(ctx context.Context, actor domain.Actor, threadID int64) (domain.ThreadReadAccess, error) {
	if s == nil || s.access == nil {
		return domain.NoThreadReadAccess(), nil
	}
	got, err := s.access.ThreadReadAccess(ctx, actor, threadID)
	if err != nil {
		return domain.NoThreadReadAccess(), fmt.Errorf("read access to thread %d: %w", threadID, err)
	}
	if !got.Level.Valid() {
		return domain.NoThreadReadAccess(), nil
	}
	if !got.ReadsContent() {
		got.ReadsFrom = 0
	}
	return got, nil
}
