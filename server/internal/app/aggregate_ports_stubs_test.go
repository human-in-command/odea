package app

import (
	"context"
	"time"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
	orchestrationports "odea/server/internal/ports/orchestration"
)

// Compile-time checks for newly embedded aggregate sub-ports on test stubs.
var (
	_ orchestrationports.ConnectorBatchRepository             = (*stubOrchRepo)(nil)
	_ orchestrationports.ConnectorDeliveryParityRepository    = (*stubOrchRepo)(nil)
	_ orchestrationports.CompactionLifecycleRepository        = (*stubOrchRepo)(nil)
	_ orchestrationports.LevelsPanelRepository                = (*stubOrchRepo)(nil)
	_ orchestrationports.PermissionWaitRepository             = (*stubOrchRepo)(nil)
	_ orchestrationports.PermissionRequestLifecycleRepository = (*stubOrchRepo)(nil)
	_ ports.ThreadZDRRepository                               = (*stubOrchRepo)(nil)
	_ orchestrationports.HandoffRepository                    = (*stubOrchRepo)(nil)
	_ orchestrationports.WarmHibernateHandoffRepository       = (*stubOrchRepo)(nil)
	_ orchestrationports.AuthzRepository                      = (*stubOrchRepo)(nil)
	_ orchestrationports.LaunchApprovalRepository             = (*stubOrchRepo)(nil)
	_ orchestrationports.OrchestrationLevelRepository         = (*stubOrchRepo)(nil)
	_ orchestrationports.InstallationAccountsRepository       = (*stubOrchRepo)(nil)
	_ ports.ProjectMarksRepository                            = (*stubOrchRepo)(nil)
	_ orchestrationports.SecretReceiptRepository              = (*stubOrchRepo)(nil)
	_ ports.ThreadZDRNoticeRepository                         = (*failoverStubWorkerRepo)(nil)
	_ ports.WarmHibernateWorkerRepository                     = (*stubWorkerRepo)(nil)
	_ ports.CreditAntiCascadeRepository                       = (*stubWorkerRepo)(nil)
	_ ports.ProjectMarksRepository                            = (*stubWorkerRepo)(nil)
	_ ports.WorkerCompactionSweeper                           = (*stubWorkerRepo)(nil)
	_ ports.WorkerPermissionSweeper                           = (*stubWorkerRepo)(nil)
	_ ports.WarmHibernateWorkerRepository                     = (*failoverStubWorkerRepo)(nil)
	_ ports.CreditAntiCascadeRepository                       = (*failoverStubWorkerRepo)(nil)
	_ ports.ProjectMarksRepository                            = (*failoverStubWorkerRepo)(nil)
	_ ports.WorkerCompactionSweeper                           = (*failoverStubWorkerRepo)(nil)
	_ ports.WorkerPermissionSweeper                           = (*failoverStubWorkerRepo)(nil)
)

// --- *stubOrchRepo ---

func (r *stubOrchRepo) GetConnectorSessionGuards(context.Context, []int64) (map[int64]orchestrationports.ConnectorSessionGuard, error) {
	return map[int64]orchestrationports.ConnectorSessionGuard{}, nil
}

func (r *stubOrchRepo) UpsertSessionMetricsBatch(context.Context, []domain.SessionMetricRecord) error {
	return nil
}

func (r *stubOrchRepo) UpsertActivityMinutesBatch(context.Context, []domain.ActivityMinuteRecord) error {
	return nil
}

func (r *stubOrchRepo) GetSessionContextUsed(context.Context, int64) (*int, error) {
	return nil, nil
}

func (r *stubOrchRepo) CompleteOpenCompactionsForSession(context.Context, int64, int, int, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListQuotaHistorySince(context.Context, int64, time.Time) ([]domain.QuotaWindow, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListRecentLaunches(context.Context, int64, int) ([]domain.LevelsPanelLaunch, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListRecentHandoffs(context.Context, int64, int) ([]domain.LevelsPanelHandoff, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListOpenSessionModels(context.Context, int64) ([]domain.LevelsPanelSession, error) {
	return nil, nil
}

func (r *stubOrchRepo) LockSessionRow(context.Context, int64) error { return nil }

func (r *stubOrchRepo) ListOpenPermissionWaits(context.Context, int64) ([]domain.OpenPermissionWait, error) {
	return nil, nil
}

func (r *stubOrchRepo) PermissionWaitExistsForKey(context.Context, int64, string) (bool, error) {
	return false, nil
}

func (r *stubOrchRepo) CreatePermissionWait(context.Context, int64, string, *domain.PermissionBlock, time.Time) (int64, error) {
	return 0, nil
}

func (r *stubOrchRepo) SetPermissionWaitDescription(context.Context, int64, *domain.PermissionBlock) error {
	return nil
}

func (r *stubOrchRepo) ClosePermissionWait(context.Context, int64, string, map[string]any, time.Time) (bool, error) {
	return false, nil
}

func (r *stubOrchRepo) ListOpenPermissionRequestsForSession(context.Context, int64) ([]domain.PermissionRequest, error) {
	return nil, nil
}

func (r *stubOrchRepo) MarkPermissionRequestDelivered(context.Context, string, time.Time) (bool, error) {
	return false, nil
}

func (r *stubOrchRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListInstallationsByMachine(context.Context, int64) ([]domain.Installation, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListInventoryChoicesByMachine(context.Context, int64) ([]domain.InventoryChoice, error) {
	return nil, nil
}

func (r *stubOrchRepo) BuildSessionThreadInventory(context.Context, int64, int64, time.Time) ([]domain.HandoffThreadInventory, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListAliveSpawnedSessions(context.Context, int64) ([]domain.HandoffLaunchedSession, error) {
	return nil, nil
}

func (r *stubOrchRepo) GetSessionLastSpawnAction(context.Context, int64) (*domain.Action, error) {
	return nil, nil
}

func (r *stubOrchRepo) GetSessionHandoffMetadata(context.Context, int64) (string, string, *int64, error) {
	return "", "", nil, nil
}

func (r *stubOrchRepo) AbandonHandoff(context.Context, int64, string, time.Time) (bool, error) {
	return false, nil
}

func (r *stubOrchRepo) SilentlyCancelPendingHandoffNotes(context.Context, int64, string, time.Time) (int64, error) {
	return 0, nil
}

func (r *stubOrchRepo) UpdateHandoffParameters(context.Context, int64, []byte) error {
	return nil
}

func (r *stubOrchRepo) SetHandoffEnd(context.Context, int64, string, *int64) error {
	return nil
}

func (r *stubOrchRepo) SetHandoffPendingEnd(context.Context, int64, time.Time) error {
	return nil
}

func (r *stubOrchRepo) TakePendingHandoffEnd(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *stubOrchRepo) GetPendingEndHandoffBySession(context.Context, int64) (domain.Handoff, error) {
	return domain.Handoff{}, domain.ErrNotFound
}

func (r *stubOrchRepo) GetHandoffReturnTimestamp(context.Context, int64) (*time.Time, error) {
	return nil, nil
}

func (r *stubOrchRepo) GetSuccessorRecentReturn(context.Context, int64) (*time.Time, *time.Time, error) {
	return nil, nil, nil
}

func (r *stubOrchRepo) ListSilentDoneHandoffsByOwner(context.Context, int64, time.Time) ([]domain.Handoff, error) {
	return nil, nil
}

func (r *stubOrchRepo) UpdateHandoffNoteAndHibernate(context.Context, int64, string, time.Time) (domain.Handoff, error) {
	return domain.Handoff{}, nil
}

func (r *stubOrchRepo) ListHibernatedHandoffIDsForThread(context.Context, int64, *int64) ([]int64, error) {
	return nil, nil
}

func (r *stubOrchRepo) ClaimHibernatedHandoffForLaunch(context.Context, int64, time.Time) (domain.Handoff, error) {
	return domain.Handoff{}, nil
}

// Ending a session asks whether it only sleeps (#1000): the stub answers for the
// handoffs it was given, alone and for the gesture.
func (r *stubOrchRepo) HibernatedHandoffExists(_ context.Context, sessionID int64) (bool, error) {
	h, ok := r.handoffs[sessionID]
	return ok && h.State == domain.HandoffStateHibernated, nil
}

func (r *stubOrchRepo) AbandonHibernatedHandoff(_ context.Context, sessionID int64, reason string, now time.Time) (bool, error) {
	h, ok := r.handoffs[sessionID]
	if !ok || h.State != domain.HandoffStateHibernated {
		return false, nil
	}
	h.State, h.Reason, h.AbandonedAt = domain.HandoffStateAbandoned, reason, &now
	r.handoffs[sessionID] = h
	return true, nil
}

func (r *stubOrchRepo) SetHandoffLaunchAction(context.Context, int64, int64) (domain.Handoff, error) {
	return domain.Handoff{}, nil
}

func (r *stubOrchRepo) PostHandoffStageLines(context.Context, int64, string, []byte, time.Time) ([]domain.HandoffTransferredThread, error) {
	return nil, nil
}

func (r *stubOrchRepo) IsLiaisonSession(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *stubOrchRepo) TakesPartInTeamThread(context.Context, int64) (bool, error) {
	return false, nil
}

func (r *stubOrchRepo) GetSessionLineage(context.Context, int64) ([]int64, error) {
	return nil, nil
}

func (r *stubOrchRepo) GetSessionTerminationState(context.Context, int64) (domain.SessionTerminationState, error) {
	return domain.SessionTerminationState{}, nil
}

func (r *stubOrchRepo) RemoveSessionFromOpenThreads(context.Context, int64) error {
	return nil
}

func (r *stubOrchRepo) GetLaunchApproval(context.Context, int64, int64, *int64) (domain.LaunchApproval, error) {
	return domain.LaunchApproval{}, nil
}

func (r *stubOrchRepo) ConsumeLaunchApproval(context.Context, int64, string, *int64, *int64, *int64, *int64, time.Time) (bool, error) {
	return true, nil
}

func (r *stubOrchRepo) ListUserLevelOverrides(context.Context, int64) ([]domain.UserLevelOverride, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListUserLevelOverridesByOwners(context.Context, []int64) (map[int64][]domain.UserLevelOverride, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListUserLevelModelChoices(context.Context, int64) ([]domain.LevelModelChoice, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListUserLevelModelChoicesByOwners(context.Context, []int64) (map[int64][]domain.LevelModelChoice, error) {
	return nil, nil
}

func (r *stubOrchRepo) UpsertUserLevelOverrides(context.Context, int64, []domain.UserLevelOverride, [][3]string, time.Time) error {
	return nil
}

func (r *stubOrchRepo) RecordArbitrationDecision(context.Context, domain.ArbitrationAuditEntry) error {
	return nil
}

func (r *stubOrchRepo) UpsertInstallationAccount(context.Context, domain.InstallationAccount) error {
	return nil
}

func (r *stubOrchRepo) SyncInstallationAccounts(context.Context, int64, []domain.InstallationAccount) error {
	return nil
}

func (r *stubOrchRepo) ListInstallationAccountsByInstallationIDs(context.Context, []int64) (map[int64][]domain.InstallationAccount, error) {
	return nil, nil
}

func (r *stubOrchRepo) ListOpenSessionsForArbitration(context.Context, int64) ([]domain.ArbitrationSession, error) {
	return nil, nil
}

func (r *stubOrchRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (r *stubOrchRepo) LoadSessionProjectInput(context.Context, int64) (domain.SessionProjectInput, error) {
	return domain.SessionProjectInput{}, nil
}

func (r *stubOrchRepo) UpdateDeliveryBlockageOnly(context.Context, int64, string, time.Time) error {
	return nil
}

func (r *stubOrchRepo) GetMaxDeliveryIDs(context.Context) (int64, int64, error) {
	return 0, 0, nil
}

func (r *stubOrchRepo) GetSessionSuccessorID(context.Context, int64) (*int64, error) {
	return nil, nil
}

func (r *stubOrchRepo) HasOtherDeliveryClaimSince(context.Context, int64, time.Time, []int64) (bool, error) {
	return false, nil
}

func (r *stubOrchRepo) MarkSecretsReceivedUpTo(context.Context, int64, int64, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *stubOrchRepo) ResolveHandoffOriginalContext(context.Context, int64) (string, string, error) {
	return "", "", nil
}

// --- Worker stubs (*stubWorkerRepo, *failoverStubWorkerRepo, *lockStubWorkerRepo, *fakeStuckWorkerRepo) ---

func (r *stubWorkerRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListClientZDROwners(context.Context) ([]int64, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListThreadZDRNotices(context.Context, []int64) ([]domain.ThreadZDRNotice, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListWarmHibernateCandidates(context.Context) ([]ports.WarmHibernateCandidateRow, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ListRecentCreditSwitches(context.Context, int64, time.Time) ([]domain.RecentCreditSwitch, error) {
	return nil, nil
}

func (r *stubWorkerRepo) CreditPauseNoticeAlreadyPosted(context.Context, int64, string, string) (bool, error) {
	return false, nil
}

func (r *stubWorkerRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (r *stubWorkerRepo) LoadSessionProjectInput(context.Context, int64) (domain.SessionProjectInput, error) {
	return domain.SessionProjectInput{}, nil
}

func (r *stubWorkerRepo) CancelCompactionsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *stubWorkerRepo) ClosePermissionWaitsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *stubWorkerRepo) SweepPermissionRequests(context.Context, time.Time) ([]ports.SweptPermissionRequest, error) {
	return nil, nil
}

func (r *failoverStubWorkerRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *failoverStubWorkerRepo) ListClientZDROwners(context.Context) ([]int64, error) {
	return nil, nil
}

func (r *failoverStubWorkerRepo) ListThreadZDRNotices(context.Context, []int64) ([]domain.ThreadZDRNotice, error) {
	return nil, nil
}

func (r *failoverStubWorkerRepo) ListWarmHibernateCandidates(context.Context) ([]ports.WarmHibernateCandidateRow, error) {
	return nil, nil
}

func (r *failoverStubWorkerRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (r *failoverStubWorkerRepo) LoadSessionProjectInput(context.Context, int64) (domain.SessionProjectInput, error) {
	return domain.SessionProjectInput{}, nil
}

func (r *failoverStubWorkerRepo) CancelCompactionsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *failoverStubWorkerRepo) ClosePermissionWaitsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *failoverStubWorkerRepo) SweepPermissionRequests(context.Context, time.Time) ([]ports.SweptPermissionRequest, error) {
	return nil, nil
}

func (r *lockStubWorkerRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (r *lockStubWorkerRepo) ListClientZDROwners(context.Context) ([]int64, error) {
	return nil, nil
}

func (r *lockStubWorkerRepo) ListThreadZDRNotices(context.Context, []int64) ([]domain.ThreadZDRNotice, error) {
	return nil, nil
}

func (r *lockStubWorkerRepo) ListWarmHibernateCandidates(context.Context) ([]ports.WarmHibernateCandidateRow, error) {
	return nil, nil
}

func (r *lockStubWorkerRepo) ListRecentCreditSwitches(context.Context, int64, time.Time) ([]domain.RecentCreditSwitch, error) {
	return nil, nil
}

func (r *lockStubWorkerRepo) CreditPauseNoticeAlreadyPosted(context.Context, int64, string, string) (bool, error) {
	return false, nil
}

func (r *lockStubWorkerRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (r *lockStubWorkerRepo) LoadSessionProjectInput(context.Context, int64) (domain.SessionProjectInput, error) {
	return domain.SessionProjectInput{}, nil
}

func (r *lockStubWorkerRepo) CancelCompactionsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *lockStubWorkerRepo) ClosePermissionWaitsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (r *lockStubWorkerRepo) SweepPermissionRequests(context.Context, time.Time) ([]ports.SweptPermissionRequest, error) {
	return nil, nil
}

func (f *fakeStuckWorkerRepo) LoadThreadZDR(context.Context, int64, ports.ThreadZDRScope) (*domain.ThreadZDR, error) {
	return nil, nil
}

func (f *fakeStuckWorkerRepo) ListClientZDROwners(context.Context) ([]int64, error) {
	return nil, nil
}

func (f *fakeStuckWorkerRepo) ListThreadZDRNotices(context.Context, []int64) ([]domain.ThreadZDRNotice, error) {
	return nil, nil
}

func (f *fakeStuckWorkerRepo) ListWarmHibernateCandidates(context.Context) ([]ports.WarmHibernateCandidateRow, error) {
	return nil, nil
}

func (f *fakeStuckWorkerRepo) ListRecentCreditSwitches(context.Context, int64, time.Time) ([]domain.RecentCreditSwitch, error) {
	return nil, nil
}

func (f *fakeStuckWorkerRepo) CreditPauseNoticeAlreadyPosted(context.Context, int64, string, string) (bool, error) {
	return false, nil
}

func (f *fakeStuckWorkerRepo) LoadMarkedProjects(context.Context, int64) (*domain.ProjectIndex, error) {
	return nil, nil
}

func (f *fakeStuckWorkerRepo) LoadSessionProjectInput(context.Context, int64) (domain.SessionProjectInput, error) {
	return domain.SessionProjectInput{}, nil
}

func (f *fakeStuckWorkerRepo) CancelCompactionsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (f *fakeStuckWorkerRepo) ClosePermissionWaitsOfEndedSessions(context.Context, time.Time) ([]int64, error) {
	return nil, nil
}

func (f *fakeStuckWorkerRepo) SweepPermissionRequests(context.Context, time.Time) ([]ports.SweptPermissionRequest, error) {
	return nil, nil
}
