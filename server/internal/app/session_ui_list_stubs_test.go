package app

import (
	"context"
	"time"

	"odea/server/internal/ports"
)

var (
	_ ports.SessionUIListRepository = (*welcomeMockSessionRepo)(nil)
	_ ports.SessionUIListRepository = (*lot1aSessionRepo)(nil)
	_ ports.SessionUIListRepository = (*sessionRefStubRepo)(nil)
	_ ports.SessionUIListRepository = (*stubSessionRepo)(nil)
	_ ports.SessionUIListRepository = (*turnFailureSessions)(nil)
	_ ports.SessionUIListRepository = (*sessionCapsStubRepo)(nil)
	_ ports.SessionUIListRepository = (*sessionActivityStubRepo)(nil)
	_ ports.SessionUIListRepository = (*sessionUsageStubRepo)(nil)
	_ ports.SessionUIListRepository = (*sessionPulseStubRepo)(nil)
)

// --- *welcomeMockSessionRepo ---

func (m *welcomeMockSessionRepo) ListUISessions(context.Context, int64) ([]ports.UISessionListRow, error) {
	return nil, nil
}
func (m *welcomeMockSessionRepo) ListAgentThreadParticipations(context.Context, []int64) ([]ports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (m *welcomeMockSessionRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (m *welcomeMockSessionRepo) ListUISessionActions(context.Context, []int64, []int64) ([]ports.SessionOpenActionRow, error) {
	return nil, nil
}
func (m *welcomeMockSessionRepo) ListSessionTakeoverSources(context.Context, []int64) ([]ports.SessionTakeoverRow, error) {
	return nil, nil
}
func (m *welcomeMockSessionRepo) ListUIInstallations(context.Context, []int64) ([]ports.UIInstallationRow, error) {
	return nil, nil
}

// --- *lot1aSessionRepo ---

func (r *lot1aSessionRepo) ListUISessions(context.Context, int64) ([]ports.UISessionListRow, error) {
	return nil, nil
}
func (r *lot1aSessionRepo) ListAgentThreadParticipations(context.Context, []int64) ([]ports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (r *lot1aSessionRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *lot1aSessionRepo) ListUISessionActions(context.Context, []int64, []int64) ([]ports.SessionOpenActionRow, error) {
	return nil, nil
}
func (r *lot1aSessionRepo) ListSessionTakeoverSources(context.Context, []int64) ([]ports.SessionTakeoverRow, error) {
	return nil, nil
}
func (r *lot1aSessionRepo) ListUIInstallations(context.Context, []int64) ([]ports.UIInstallationRow, error) {
	return nil, nil
}

// --- *sessionRefStubRepo ---

func (r *sessionRefStubRepo) ListUISessions(context.Context, int64) ([]ports.UISessionListRow, error) {
	return nil, nil
}
func (r *sessionRefStubRepo) ListAgentThreadParticipations(context.Context, []int64) ([]ports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (r *sessionRefStubRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *sessionRefStubRepo) ListUISessionActions(context.Context, []int64, []int64) ([]ports.SessionOpenActionRow, error) {
	return nil, nil
}
func (r *sessionRefStubRepo) ListSessionTakeoverSources(context.Context, []int64) ([]ports.SessionTakeoverRow, error) {
	return nil, nil
}
func (r *sessionRefStubRepo) ListUIInstallations(context.Context, []int64) ([]ports.UIInstallationRow, error) {
	return nil, nil
}

// --- *stubSessionRepo ---

func (r *stubSessionRepo) ListUISessions(context.Context, int64) ([]ports.UISessionListRow, error) {
	return nil, nil
}
func (r *stubSessionRepo) ListAgentThreadParticipations(context.Context, []int64) ([]ports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (r *stubSessionRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *stubSessionRepo) ListUISessionActions(context.Context, []int64, []int64) ([]ports.SessionOpenActionRow, error) {
	return nil, nil
}
func (r *stubSessionRepo) ListSessionTakeoverSources(context.Context, []int64) ([]ports.SessionTakeoverRow, error) {
	return nil, nil
}
func (r *stubSessionRepo) ListUIInstallations(context.Context, []int64) ([]ports.UIInstallationRow, error) {
	return nil, nil
}

// --- *turnFailureSessions ---

func (r *turnFailureSessions) ListUISessions(context.Context, int64) ([]ports.UISessionListRow, error) {
	return nil, nil
}
func (r *turnFailureSessions) ListAgentThreadParticipations(context.Context, []int64) ([]ports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (r *turnFailureSessions) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *turnFailureSessions) ListUISessionActions(context.Context, []int64, []int64) ([]ports.SessionOpenActionRow, error) {
	return nil, nil
}
func (r *turnFailureSessions) ListSessionTakeoverSources(context.Context, []int64) ([]ports.SessionTakeoverRow, error) {
	return nil, nil
}
func (r *turnFailureSessions) ListUIInstallations(context.Context, []int64) ([]ports.UIInstallationRow, error) {
	return nil, nil
}

// --- *sessionCapsStubRepo ---

func (r *sessionCapsStubRepo) ListUISessions(context.Context, int64) ([]ports.UISessionListRow, error) {
	return nil, nil
}
func (r *sessionCapsStubRepo) ListAgentThreadParticipations(context.Context, []int64) ([]ports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (r *sessionCapsStubRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *sessionCapsStubRepo) ListUISessionActions(context.Context, []int64, []int64) ([]ports.SessionOpenActionRow, error) {
	return nil, nil
}
func (r *sessionCapsStubRepo) ListSessionTakeoverSources(context.Context, []int64) ([]ports.SessionTakeoverRow, error) {
	return nil, nil
}
func (r *sessionCapsStubRepo) ListUIInstallations(context.Context, []int64) ([]ports.UIInstallationRow, error) {
	return nil, nil
}

// --- *sessionActivityStubRepo ---

func (r *sessionActivityStubRepo) ListUISessions(context.Context, int64) ([]ports.UISessionListRow, error) {
	return nil, nil
}
func (r *sessionActivityStubRepo) ListAgentThreadParticipations(context.Context, []int64) ([]ports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (r *sessionActivityStubRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *sessionActivityStubRepo) ListUISessionActions(context.Context, []int64, []int64) ([]ports.SessionOpenActionRow, error) {
	return nil, nil
}
func (r *sessionActivityStubRepo) ListSessionTakeoverSources(context.Context, []int64) ([]ports.SessionTakeoverRow, error) {
	return nil, nil
}
func (r *sessionActivityStubRepo) ListUIInstallations(context.Context, []int64) ([]ports.UIInstallationRow, error) {
	return nil, nil
}

// --- *sessionUsageStubRepo ---

func (r *sessionUsageStubRepo) ListUISessions(context.Context, int64) ([]ports.UISessionListRow, error) {
	return nil, nil
}
func (r *sessionUsageStubRepo) ListAgentThreadParticipations(context.Context, []int64) ([]ports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (r *sessionUsageStubRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *sessionUsageStubRepo) ListUISessionActions(context.Context, []int64, []int64) ([]ports.SessionOpenActionRow, error) {
	return nil, nil
}
func (r *sessionUsageStubRepo) ListSessionTakeoverSources(context.Context, []int64) ([]ports.SessionTakeoverRow, error) {
	return nil, nil
}
func (r *sessionUsageStubRepo) ListUIInstallations(context.Context, []int64) ([]ports.UIInstallationRow, error) {
	return nil, nil
}

// --- *sessionPulseStubRepo ---

func (r *sessionPulseStubRepo) ListUISessions(context.Context, int64) ([]ports.UISessionListRow, error) {
	return nil, nil
}
func (r *sessionPulseStubRepo) ListAgentThreadParticipations(context.Context, []int64) ([]ports.AgentThreadParticipationRow, error) {
	return nil, nil
}
func (r *sessionPulseStubRepo) ListUISessionLastMessages(context.Context, []int64) (map[int64]time.Time, error) {
	return nil, nil
}
func (r *sessionPulseStubRepo) ListUISessionActions(context.Context, []int64, []int64) ([]ports.SessionOpenActionRow, error) {
	return nil, nil
}
func (r *sessionPulseStubRepo) ListSessionTakeoverSources(context.Context, []int64) ([]ports.SessionTakeoverRow, error) {
	return nil, nil
}
func (r *sessionPulseStubRepo) ListUIInstallations(context.Context, []int64) ([]ports.UIInstallationRow, error) {
	return nil, nil
}
