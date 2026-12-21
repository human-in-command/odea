package httpapi

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	sessionports "odea/server/internal/ports/session"
)

// Compile-time checks for newly embedded aggregate sub-ports on httpapi test stubs.
var (
	_ ports.ThreadZDRRepository   = (*f1StubSessionRepo)(nil)
	_ ports.TeamContextRepository = (*stubUIRepo)(nil)
)

// --- *f1StubSessionRepo ---

func (r *f1StubSessionRepo) ClaimAgentNews(context.Context, int64, int) (int, bool, error) {
	return 0, false, nil
}

func (r *f1StubSessionRepo) GetWelcomeSessionExtras(context.Context, int64) (sessionports.WelcomeSessionExtras, error) {
	return sessionports.WelcomeSessionExtras{}, nil
}

func (r *f1StubSessionRepo) GetInstallationCapabilities(context.Context, int64, string) ([]byte, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) GetAttachedLaunchAction(context.Context, int64, int64) (*sessionports.WelcomeLaunchAction, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListAcceptedInvitations(context.Context, int64) ([]domain.WelcomeInvitation, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListWelcomeOpenThreads(context.Context, int64, int64, int, map[int64]int64) ([]sessionports.WelcomeOpenThreadRow, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListAndMarkWelcomeRequests(context.Context, int64, int64, int, domain.WakeMode, time.Time) ([]domain.WelcomeRequestItem, int, error) {
	return nil, 0, nil
}

func (r *f1StubSessionRepo) ListAndMarkWelcomeBreadcrumbs(context.Context, int64, int64, int, domain.WakeMode, time.Time) ([]domain.WelcomeBreadcrumbItem, int, error) {
	return nil, 0, nil
}

func (r *f1StubSessionRepo) CountInboxPending(context.Context, int64, int64, time.Time) (int, error) {
	return 0, nil
}

func (r *f1StubSessionRepo) GetOwnerHuman(context.Context, int64) (domain.WelcomeAskHuman, error) {
	return domain.WelcomeAskHuman{}, nil
}

func (r *f1StubSessionRepo) GetWelcomeRepositoryInput(context.Context, int64, int64, *int64, string, string) (*domain.WelcomeRepoInput, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) ListSharedExternalThreads(context.Context, int64, int64, int64, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *f1StubSessionRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

// --- *stubUIRepo ---

func (s *stubUIRepo) TeamContextTagsByIDs(context.Context, []int64) (map[int64][]string, error) {
	return nil, nil
}
