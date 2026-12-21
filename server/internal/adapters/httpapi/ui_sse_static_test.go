package httpapi

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.uber.org/goleak"

	"odea/server/internal/adapters/httpapi/httpx"
	authapp "odea/server/internal/app/auth"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	uiports "odea/server/internal/ports/ui"
	"odea/shared/apiv3"
)

// -- Lightweight in-memory fakes for UI, Auth, and EventBus tests ------------

type noopTxManager struct{}

func (noopTxManager) WithinTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

func (noopTxManager) WithinTxOptions(ctx context.Context, _ ports.TxOptions, fn func(context.Context) error) error {
	return fn(ctx)
}

type fakeAuthRepo struct {
	sessions map[string]struct {
		sess domain.UISession
		user domain.User
	}
}

func (f *fakeAuthRepo) CountUsers(context.Context) (int64, error) { return 1, nil }
func (f *fakeAuthRepo) CreateUser(context.Context, domain.User) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}
func (f *fakeAuthRepo) GetUserByID(context.Context, int64) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}
func (f *fakeAuthRepo) GetUserByLogin(context.Context, string) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}
func (f *fakeAuthRepo) GetUserByEmail(context.Context, string) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}
func (f *fakeAuthRepo) GetSoleActiveUser(context.Context) (domain.User, error) {
	return domain.User{}, domain.ErrNotFound
}
func (f *fakeAuthRepo) CreateOrganization(context.Context, string) (domain.Organization, error) {
	return domain.Organization{}, domain.ErrNotFound
}
func (f *fakeAuthRepo) CreateMembership(context.Context, int64, int64, string) error { return nil }
func (f *fakeAuthRepo) CreateTeam(context.Context, int64, string, bool) (domain.Team, error) {
	return domain.Team{}, domain.ErrNotFound
}
func (f *fakeAuthRepo) AddTeamMember(context.Context, int64, int64) error         { return nil }
func (f *fakeAuthRepo) UpsertCodeAuthFactor(context.Context, int64, []byte) error { return nil }
func (f *fakeAuthRepo) GetCodeAuthFactor(context.Context, int64) ([]byte, error) {
	return nil, domain.ErrNotFound
}
func (f *fakeAuthRepo) CreateUISession(context.Context, domain.UISession) error { return nil }
func (f *fakeAuthRepo) DeleteUISessionByTokenHash(_ context.Context, tokenHash string) error {
	delete(f.sessions, tokenHash)
	return nil
}
func (f *fakeAuthRepo) RecordUILogin(context.Context, *int64, bool, string, string, string, string) error {
	return nil
}

func (f *fakeAuthRepo) GetUISessionByTokenHash(_ context.Context, tokenHash string) (domain.UISession, domain.User, error) {
	entry, ok := f.sessions[tokenHash]
	if !ok {
		return domain.UISession{}, domain.User{}, domain.ErrNotFound
	}
	return entry.sess, entry.user, nil
}

type fakeMachineRepo struct {
	tokens map[string]struct {
		machine domain.Machine
		tok     domain.MachineToken
		user    domain.User
	}
}

func (f *fakeMachineRepo) GetMachineByTokenHash(_ context.Context, tokenHash string) (domain.Machine, domain.MachineToken, domain.User, error) {
	entry, ok := f.tokens[tokenHash]
	if !ok {
		return domain.Machine{}, domain.MachineToken{}, domain.User{}, domain.ErrNotFound
	}
	return entry.machine, entry.tok, entry.user, nil
}
func (f *fakeMachineRepo) TouchMachineToken(context.Context, int64, string, time.Time) error {
	return nil
}
func (f *fakeMachineRepo) GetMachineByID(context.Context, int64) (domain.Machine, error) {
	return domain.Machine{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) GetMachineByOwnerAndName(context.Context, int64, string) (domain.Machine, error) {
	return domain.Machine{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) CreateMachine(context.Context, domain.Machine) (domain.Machine, error) {
	return domain.Machine{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) ListMachines(context.Context, int64, bool) ([]domain.Machine, error) {
	return nil, nil
}
func (f *fakeMachineRepo) CreateEnrollment(context.Context, domain.Enrollment) (domain.Enrollment, error) {
	return domain.Enrollment{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) GetEnrollmentByUserCode(context.Context, string) (domain.Enrollment, error) {
	return domain.Enrollment{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) GetEnrollmentByDeviceCodeHash(context.Context, string) (domain.Enrollment, error) {
	return domain.Enrollment{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) ApproveEnrollment(context.Context, int64, int64, string, time.Time) (domain.Enrollment, error) {
	return domain.Enrollment{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) DenyEnrollment(context.Context, int64, string, string, time.Time) (domain.Enrollment, error) {
	return domain.Enrollment{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) MarkEnrollmentDelivered(context.Context, int64, time.Time) error {
	return nil
}
func (f *fakeMachineRepo) TouchEnrollmentPoll(context.Context, int64, time.Time) error { return nil }
func (f *fakeMachineRepo) RevokeActiveMachineTokens(context.Context, int64, string, string, time.Time) error {
	return nil
}
func (f *fakeMachineRepo) CreateMachineToken(context.Context, domain.MachineToken) (domain.MachineToken, error) {
	return domain.MachineToken{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) IsMachineTokenActive(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeMachineRepo) HasActiveMachineToken(context.Context, int64) (bool, error) {
	return false, nil
}
func (f *fakeMachineRepo) ApproveEnrollmentWithOptions(context.Context, int64, int64, string, bool, string, time.Time) (domain.Enrollment, error) {
	return domain.Enrollment{}, domain.ErrNotFound
}
func (f *fakeMachineRepo) EndMachineSessions(context.Context, int64, apiv3.SessionEndReason, time.Time) (int64, error) {
	return 0, nil
}
func (f *fakeMachineRepo) LockMachineReturn(context.Context, int64) (domain.MachineReturn, error) {
	return domain.MachineReturn{}, nil
}
func (f *fakeMachineRepo) BringMachineBack(context.Context, int64, time.Time) error {
	return nil
}

type fakeUIRepo struct {
	profile  uiports.UIUserProfile
	forYou   uiports.UIForYouData
	counts   uiports.UIOverviewCounts
	graph    uiports.UINetworkGraph
	activity []uiports.UIActivityEntry
}

func (f *fakeUIRepo) GetUserProfile(context.Context, int64) (uiports.UIUserProfile, error) {
	return f.profile, nil
}
func (f *fakeUIRepo) GetForYou(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return f.forYou, nil
}
func (f *fakeUIRepo) GetForYouWithoutAlerts(context.Context, int64, bool, time.Time) (uiports.UIForYouData, error) {
	return f.forYou, nil
}
func (f *fakeUIRepo) ListForYouProjectAlerts(context.Context, int64) ([]uiports.UIProjectAlert, error) {
	return f.forYou.ProjectAlerts, nil
}
func (f *fakeUIRepo) GetOverviewCounts(context.Context, int64, time.Time) (uiports.UIOverviewCounts, error) {
	return f.counts, nil
}
func (f *fakeUIRepo) GetNetworkGraph(context.Context, int64, time.Time, time.Time) (uiports.UINetworkGraph, error) {
	return f.graph, nil
}
func (f *fakeUIRepo) ListActivity(context.Context, int64, bool, uiports.UIActivityFilter) ([]uiports.UIActivityEntry, error) {
	return f.activity, nil
}
func (f *fakeUIRepo) TeamContextTagsByIDs(context.Context, []int64) (map[int64][]string, error) {
	return nil, nil
}
func (f *fakeUIRepo) GetToolAccountKeyAndProvider(context.Context, int64, int64) (string, string, error) {
	return "", "", nil
}
func (f *fakeUIRepo) GetToolAccountProvider(context.Context, int64, int64) (string, error) {
	return "", nil
}
func (f *fakeUIRepo) AttachToolAccountAlias(context.Context, uiports.AttachToolAccountParams) (string, error) {
	return "ui", nil
}
func (f *fakeUIRepo) DetachToolAccountAlias(context.Context, int64, int64, string) error {
	return nil
}
func (f *fakeUIRepo) ToolAccountExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) SetToolAccountChoice(context.Context, int64, string, string, time.Time, string) error {
	return nil
}
func (f *fakeUIRepo) GetToolAccountCandidate(context.Context, int64, int64) (domain.ToolAccount, error) {
	return domain.ToolAccount{}, nil
}
func (f *fakeUIRepo) ListParallelToolAccounts(context.Context, int64, int64, string) ([]domain.ToolAccount, error) {
	return nil, nil
}
func (f *fakeUIRepo) UpdateToolAccountPreferredTool(context.Context, int64, int64, string) error {
	return nil
}
func (f *fakeUIRepo) SetToolAccountBillingTier(context.Context, uiports.SetToolAccountBillingTierParams) (uiports.SetToolAccountBillingTierResult, error) {
	return uiports.SetToolAccountBillingTierResult{}, nil
}
func (f *fakeUIRepo) SetProviderSuspendedChoice(context.Context, uiports.SetProviderSuspendedParams) error {
	return nil
}
func (f *fakeUIRepo) GetOwnedMachine(context.Context, int64, int64) (domain.Machine, error) {
	return domain.Machine{}, domain.ErrNotFound
}
func (f *fakeUIRepo) RevokeMachine(context.Context, int64, time.Time, string, string) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) WithdrawMachine(context.Context, int64, time.Time, string, string) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) MergeMachine(context.Context, int64, int64, time.Time, string, string) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) GetOwnedToolAccountKey(context.Context, int64, int64) (string, error) {
	return "", domain.ErrNotFound
}
func (f *fakeUIRepo) UpsertInventoryChoice(context.Context, int64, string, string, string, time.Time, string) error {
	return nil
}
func (f *fakeUIRepo) SetIgnoredRepository(context.Context, int64, string, bool, time.Time, string) error {
	return nil
}
func (f *fakeUIRepo) ListOpenThreadPermissions(context.Context, int64, int64, time.Time) ([]uiports.ThreadPermissionRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOpenThreadSessionIDs(context.Context, int64) (map[int64]struct{}, error) {
	return nil, nil
}
func (f *fakeUIRepo) EnsureReconnectTable(context.Context) error {
	return nil
}
func (f *fakeUIRepo) OwnedActiveMachineExists(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) CreateReconnectStream(context.Context, uiports.CreateReconnectStreamParams) error {
	return nil
}
func (f *fakeUIRepo) GetReconnectStream(context.Context, string, int64) (uiports.ReconnectStreamView, error) {
	return uiports.ReconnectStreamView{}, domain.ErrNotFound
}
func (f *fakeUIRepo) GetSessionForCompact(context.Context, int64) (uiports.CompactSessionRow, error) {
	return uiports.CompactSessionRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) FindOpenCompactAction(context.Context, int64) (*uiports.CompactActionRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) CreateCompactAction(context.Context, uiports.CreateCompactActionParams) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) PinThread(context.Context, int64, int64, time.Time) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) SetThreadPinMark(context.Context, int64, int64, string, *string, time.Time) (time.Time, error) {
	return time.Time{}, nil
}
func (f *fakeUIRepo) UnpinThread(context.Context, int64, int64) error {
	return nil
}
func (f *fakeUIRepo) UpdateThreadAccess(context.Context, int64, string) error {
	return nil
}
func (f *fakeUIRepo) IsAgentThreadParticipant(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) OpenThreadToTeam(context.Context, int64) error {
	return nil
}
func (f *fakeUIRepo) SetRepoColorSlot(context.Context, int64, string, int, string, time.Time) error {
	return nil
}
func (f *fakeUIRepo) SetRepoCustomColor(context.Context, int64, string, string, string, time.Time, int) error {
	return nil
}
func (f *fakeUIRepo) DismissJoinRequest(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) RejectJoinRequest(context.Context, int64, int64, string) (uiports.RejectedJoinRequest, error) {
	return uiports.RejectedJoinRequest{}, domain.ErrNotFound
}
func (f *fakeUIRepo) ListLaunchInventoryChoices(context.Context, int64) ([]uiports.LaunchInventoryChoice, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListSuspendedProviders(context.Context, int64) (map[string]bool, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListLaunchInstallations(context.Context, int64) ([]uiports.LaunchInstallationRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListLaunchMachines(context.Context, int64) ([]uiports.LaunchMachineRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) UserHasAnyThread(context.Context, int64) (bool, error) {
	return false, nil
}

func (f *fakeUIRepo) FindParticipatingHumanForErase(context.Context, int64, int64) (int64, string, error) {
	return 0, "", nil
}
func (f *fakeUIRepo) EraseDocumentTx(context.Context, uiports.EraseDocumentParams) (uiports.EraseDocumentResult, error) {
	return uiports.EraseDocumentResult{}, nil
}
func (f *fakeUIRepo) LoadAttachmentForErase(context.Context, int64, int64) (uiports.EraseAttachmentRow, error) {
	return uiports.EraseAttachmentRow{}, nil
}
func (f *fakeUIRepo) MarkAttachmentErasedTx(context.Context, uiports.MarkAttachmentErasedParams) error {
	return nil
}
func (f *fakeUIRepo) EraseMessageTx(context.Context, uiports.EraseMessageParams) (uiports.EraseMessageResult, error) {
	return uiports.EraseMessageResult{}, nil
}
func (f *fakeUIRepo) GetInvitationPreviewByHash(context.Context, string) (uiports.InvitationPreviewRow, error) {
	return uiports.InvitationPreviewRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) ListUserDisplayNames(context.Context) ([]string, error) {
	return nil, nil
}
func (f *fakeUIRepo) GetInvitationStatusByHash(context.Context, string) (uiports.InvitationStatusRow, error) {
	return uiports.InvitationStatusRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) AcceptInvitationTx(
	context.Context,
	uiports.AcceptInvitationTxParams,
	func(uiports.LockedInvitationRow) error,
	func(uiports.LockedInvitationRow, func(string) (bool, error), func() ([]uiports.ExistingUserIdentity, error)) (uiports.ResolvedInvitationNewUser, error),
) (uiports.AcceptInvitationTxResult, error) {
	return uiports.AcceptInvitationTxResult{}, nil
}
func (f *fakeUIRepo) GetOrgRights(context.Context, int64, int64) (uiports.UIOrgRights, error) {
	return uiports.UIOrgRights{}, nil
}
func (f *fakeUIRepo) IsUserPlatformAdmin(context.Context, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) CreateOrganizationTx(context.Context, uiports.CreateOrganizationTxParams) (uiports.CreateOrganizationTxResult, error) {
	return uiports.CreateOrganizationTxResult{}, nil
}
func (f *fakeUIRepo) RenameOrganizationTx(context.Context, uiports.RenameOrganizationTxParams) error {
	return nil
}
func (f *fakeUIRepo) TeamBelongsToOrg(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) CreateInvitationTx(context.Context, uiports.CreateInvitationTxParams) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) RevokeInvitationTx(context.Context, int64, int64, int64, time.Time, func(uiports.RevokeInvitationRow) error) error {
	return nil
}
func (f *fakeUIRepo) CreateTeamTx(context.Context, uiports.CreateTeamTxParams) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) GetTeamSummary(context.Context, int64) (uiports.UITeamSummary, error) {
	return uiports.UITeamSummary{}, domain.ErrNotFound
}
func (f *fakeUIRepo) DeleteTeamTx(context.Context, int64, int64, int64, string, time.Time) (uiports.DeleteTeamTxResult, error) {
	return uiports.DeleteTeamTxResult{}, nil
}
func (f *fakeUIRepo) GetOrgMemberByLogin(context.Context, int64, string) (uiports.UIOrgMemberRow, error) {
	return uiports.UIOrgMemberRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) GetUserLoginByID(context.Context, int64) (string, error) {
	return "", nil
}
func (f *fakeUIRepo) AddTeamMemberTx(context.Context, int64, int64, int64, string, time.Time) error {
	return nil
}
func (f *fakeUIRepo) RemoveTeamMemberTx(context.Context, uiports.RemoveTeamMemberTxParams) ([]int64, error) {
	return []int64{}, nil
}
func (f *fakeUIRepo) OrgDepartureTx(context.Context, uiports.OrgDepartureTxParams) ([]int64, error) {
	return []int64{}, nil
}
func (f *fakeUIRepo) GetOrgAccountStateTarget(context.Context, int64, string) (uiports.UIOrgAccountStateRow, error) {
	return uiports.UIOrgAccountStateRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) SetOrgAccountStateTx(context.Context, uiports.SetOrgAccountStateTxParams) error {
	return nil
}
func (f *fakeUIRepo) GetAvailabilityByID(context.Context, int64, int64) (uiports.UIAvailabilityRow, error) {
	return uiports.UIAvailabilityRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) ListAvailabilitiesByUser(context.Context, int64) ([]uiports.UIAvailabilityRow, error) {
	return []uiports.UIAvailabilityRow{}, nil
}
func (f *fakeUIRepo) GetAvailabilityActivityScope(context.Context, int64, int64) (uiports.UIAvailabilityScopeRow, error) {
	return uiports.UIAvailabilityScopeRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) ListTeamAnnouncementTakes(context.Context, int64) ([]uiports.UIAnnouncementTakeRow, error) {
	return []uiports.UIAnnouncementTakeRow{}, nil
}
func (f *fakeUIRepo) ListTeamAnnouncements(context.Context, int64) ([]uiports.UIAnnouncementRow, error) {
	return []uiports.UIAnnouncementRow{}, nil
}
func (f *fakeUIRepo) GetTeamMembershipForAgents(context.Context, int64, int64) (uiports.UITeamMembershipView, error) {
	return uiports.UITeamMembershipView{}, domain.ErrNotFound
}
func (f *fakeUIRepo) ListActiveTeamAgents(context.Context, int64, time.Time) ([]uiports.UITeamAgentRow, error) {
	return []uiports.UITeamAgentRow{}, nil
}
func (f *fakeUIRepo) ResolveOwnedAgentByID(context.Context, int64, int64) (uiports.UIOwnedAgentRow, error) {
	return uiports.UIOwnedAgentRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) ResolveOwnedAgentByHandle(context.Context, int64, string, string) (uiports.UIOwnedAgentRow, error) {
	return uiports.UIOwnedAgentRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) ListOpenSessionsForAgent(context.Context, int64) ([]uiports.UIOpenAgentSessionRow, error) {
	return []uiports.UIOpenAgentSessionRow{}, nil
}
func (f *fakeUIRepo) IsLiaisonSessionConflicting(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) HasActiveAvailability(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) GetAvailabilityForMutation(context.Context, int64, int64) (uiports.UIAvailabilityMutationRow, error) {
	return uiports.UIAvailabilityMutationRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) GetLiaisonLaunchContext(context.Context, int64, int64, int64) (uiports.UILiaisonLaunchContextRow, error) {
	return uiports.UILiaisonLaunchContextRow{}, domain.ErrNotFound
}
func (f *fakeUIRepo) CreateAvailabilityTx(context.Context, uiports.CreateAvailabilityTxParams) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) UpdateAvailabilityTx(context.Context, uiports.UpdateAvailabilityTxParams) error {
	return nil
}
func (f *fakeUIRepo) RevokeAvailabilityTx(context.Context, uiports.RevokeAvailabilityTxParams) ([]int64, error) {
	return []int64{}, nil
}
func (f *fakeUIRepo) GetOpenSessionCode(context.Context, int64) (string, bool, error) {
	return "", false, nil
}
func (f *fakeUIRepo) SetMachineLaunchesElsewhereTx(context.Context, int64, int64, bool, time.Time) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) ListUIForgeAliases(context.Context, int64) ([]domain.ForgeAliasRow, error) {
	return []domain.ForgeAliasRow{}, nil
}
func (f *fakeUIRepo) UpsertUIForgeAlias(context.Context, int64, string, string, string) (int64, time.Time, error) {
	return 0, time.Time{}, nil
}
func (f *fakeUIRepo) DeleteUIForgeAlias(context.Context, int64, int64) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) HasPasskeyFactors(context.Context) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) GetAgentDisplay(context.Context, int64) (*string, error) {
	return nil, nil
}
func (f *fakeUIRepo) GetUserDisplay(context.Context, int64) (*string, error) {
	return nil, nil
}
func (f *fakeUIRepo) SetAgentDisplay(context.Context, int64, domain.MessageDisplay) error {
	return nil
}
func (f *fakeUIRepo) SetUserDisplay(context.Context, int64, domain.MessageDisplay) error {
	return nil
}
func (f *fakeUIRepo) GetUIActionForClose(context.Context, int64, int64) (uiports.UIActionCloseTarget, error) {
	return uiports.UIActionCloseTarget{}, nil
}
func (f *fakeUIRepo) MarkPermissionWaitActionSeen(context.Context, int64, string, time.Time) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) CloseUIAction(context.Context, int64, domain.ActionState, time.Time, string) (bool, error) {
	return false, nil
}
func (f *fakeUIRepo) ListOpenPermissionWaitCards(context.Context, int64) ([]uiports.PermissionWaitCard, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOwnedThreadOpenSessionsForPermissionWaits(context.Context, int64, int64) ([]uiports.PermissionWaitCard, error) {
	return nil, nil
}
func (f *fakeUIRepo) GetThreadEventTargets(context.Context, int64) (*int64, *int64, error) {
	return nil, nil, nil
}
func (f *fakeUIRepo) ListThreadParticipantEventTargets(context.Context, int64) ([]uiports.UIThreadParticipantEventTarget, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListSessionAncestorTeamIDs(context.Context, []int64) ([]int64, error) {
	return nil, nil
}
func (f *fakeUIRepo) GetAutoHandoffSettingsRow(context.Context, int64) (uiports.UIAutoHandoffSettingsRow, error) {
	return uiports.UIAutoHandoffSettingsRow{}, nil
}
func (f *fakeUIRepo) CountTodayAutoHandoffs(context.Context, int64, time.Time) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) UpdateAutoHandoffSettings(context.Context, int64, uiports.UIAutoHandoffSettingsUpdate) error {
	return nil
}
func (f *fakeUIRepo) UpdateAutoHandoffSettingsWithWakeupResumeTx(context.Context, int64, bool, uiports.UIAutoHandoffSettingsUpdate, time.Time, func([]domain.PausedWakeup) []domain.WakeupResumeAction) error {
	return nil
}
func (f *fakeUIRepo) ListUIQuotaAccounts(context.Context, int64) ([]uiports.UIQuotaAccountRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListUIQuotaWindows(context.Context, int64) ([]uiports.UIQuotaWindowRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListUIQuotaHistory(context.Context, int64, time.Time) ([]uiports.UIQuotaHistoryRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListUIQuotaForecastSeries(context.Context, int64, time.Time, time.Duration) ([]uiports.UIQuotaSeriesRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListSilentSessionCandidates(context.Context, int64) ([]uiports.UISilentCandidateRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) GetLastVisibleMessageID(context.Context, int64) (int64, error) {
	return 0, nil
}
func (f *fakeUIRepo) ListRecentMessages(context.Context, int64, *time.Time, *int64) ([]uiports.UIRecentMessageRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListRecentDeliveries(context.Context, int64, time.Time) ([]uiports.UIRecentDeliveryRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOpenNonHumanSessionIDs(context.Context, int64) ([]int64, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListPersistedUserActivity(context.Context, []int64) (map[int64]time.Time, error) {
	return map[int64]time.Time{}, nil
}
func (f *fakeUIRepo) ListLastHumanMessages(context.Context, int64, []int64, int64) (map[int64]time.Time, error) {
	return map[int64]time.Time{}, nil
}
func (f *fakeUIRepo) ListForYouSimpleSections(context.Context, int64) (uiports.UIForYouSimpleSections, error) {
	return uiports.UIForYouSimpleSections{}, nil
}
func (f *fakeUIRepo) ListForYouHandoffMeta(context.Context, []int64) (map[int64]uiports.UIForYouHandoffMetaRow, error) {
	return map[int64]uiports.UIForYouHandoffMetaRow{}, nil
}
func (f *fakeUIRepo) ListForYouJoinRequests(context.Context, int64, time.Time) ([]uiports.UIForYouJoinRequestRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListForYouOpenPermissions(context.Context, int64, time.Time) ([]uiports.UIForYouPermissionRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListForYouCompactions(context.Context, int64) ([]uiports.UIForYouCompactionRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListForYouContextSessions(context.Context, int64) ([]uiports.UIForYouContextSessionRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListForYouNextWakeups(context.Context, []int64) (map[int64]uiports.UIForYouNextWakeupRow, error) {
	return map[int64]uiports.UIForYouNextWakeupRow{}, nil
}
func (f *fakeUIRepo) ListForYouLastVisibleMessages(context.Context, []int64) ([]uiports.UIForYouLastVisibleRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListForYouThreadExcerpts(context.Context, []int64) ([]uiports.UIForYouExcerptRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListForYouOpenThreads(context.Context, int64) ([]uiports.UIForYouOpenThreadRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) GetOverviewFirstMessageAt(context.Context, int64) (*time.Time, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewWindowSeriesBuckets(context.Context, int64, time.Time, int, int) ([]uiports.UIOverviewSeriesBucket, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListRepoColorSlots(context.Context, int64) ([]uiports.UIRepoColorSlot, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewSessions(context.Context, int64, time.Time, time.Time, time.Time, bool) ([]uiports.UIOverviewSessionRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewSessionAncestors(context.Context, []int64) ([]uiports.UIOverviewSessionAncestor, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewSessionThreadCounts(context.Context, int64, []int64, time.Time, time.Time, bool) ([]uiports.UIOverviewSessionThreadCountRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewHumans(context.Context, int64) ([]uiports.UIOverviewHumanRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewHumanThreadCounts(context.Context, []int64, time.Time, time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewActiveGuests(context.Context, int64) ([]uiports.UIOverviewGuestRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListHumanThreadParticipations(context.Context, []int64) ([]uiports.UIHumanThreadParticipation, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewGuestVolumes(context.Context, []int64, []int64, time.Time, time.Time) ([]uiports.UIOverviewAgentThreadCountRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewThreads(context.Context, int64, time.Time, bool) ([]uiports.UIOverviewThreadRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewThreadTotals(context.Context, []int64) (map[int64]int, error) {
	return map[int64]int{}, nil
}
func (f *fakeUIRepo) ListOverviewThreadMessages(context.Context, []int64, time.Time) ([]uiports.UIOverviewThreadMessageRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewThreadParticipants(context.Context, []int64) ([]uiports.UIOverviewThreadParticipantRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewThreadHumanMembers(context.Context, []int64) ([]uiports.UIOverviewHumanMemberRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewThreadWakeups(context.Context, []int64) (map[int64]uiports.UIOverviewThreadWakeupRow, error) {
	return map[int64]uiports.UIOverviewThreadWakeupRow{}, nil
}
func (f *fakeUIRepo) ListOverviewThreadGuestCounts(context.Context, []int64) (map[int64]int, error) {
	return map[int64]int{}, nil
}
func (f *fakeUIRepo) ListOverviewThreadLast3(context.Context, []int64) ([]uiports.UIOverviewLast3Row, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewAvailabilities(context.Context, int64, time.Time) ([]uiports.UIOverviewAvailabilityRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewUserTeams(context.Context, int64) ([]uiports.UIOverviewUserTeamRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewTeamMembers(context.Context, []int64) ([]uiports.UIOverviewTeamMemberRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListOverviewOrgCounts(context.Context, []int64) ([]uiports.UIOverviewOrgCountRow, error) {
	return nil, nil
}
func (f *fakeUIRepo) ListSessionThreadLinks(context.Context, []int64) ([]uiports.UISessionThreadLink, error) {
	return nil, nil
}

type memEventBus struct {
	mu   sync.Mutex
	subs map[string]map[*memSub]struct{}
}

type memSub struct {
	bus      *memEventBus
	channels []string
	ch       chan ports.Event
	once     sync.Once
}

func newMemEventBus() *memEventBus {
	return &memEventBus{subs: make(map[string]map[*memSub]struct{})}
}

func (b *memEventBus) Publish(_ context.Context, channel string, ev ports.Event) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if ev.Channel == "" {
		ev.Channel = channel
	}
	for sub := range b.subs[channel] {
		select {
		case sub.ch <- ev:
		default:
		}
	}
	return nil
}

func (b *memEventBus) Subscribe(_ context.Context, channels ...string) (ports.Subscription, error) {
	sub := &memSub{
		bus:      b,
		channels: append([]string(nil), channels...),
		ch:       make(chan ports.Event, 16),
	}
	b.mu.Lock()
	for _, ch := range channels {
		if b.subs[ch] == nil {
			b.subs[ch] = make(map[*memSub]struct{})
		}
		b.subs[ch][sub] = struct{}{}
	}
	b.mu.Unlock()
	return sub, nil
}

func (s *memSub) Events() <-chan ports.Event { return s.ch }

func (s *memSub) Close() error {
	s.once.Do(func() {
		s.bus.mu.Lock()
		for _, ch := range s.channels {
			delete(s.bus.subs[ch], s)
			if len(s.bus.subs[ch]) == 0 {
				delete(s.bus.subs, ch)
			}
		}
		s.bus.mu.Unlock()
		close(s.ch)
	})
	return nil
}

func sha256Hex(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func newUITestSetup(t *testing.T, staticDir string, heartbeat time.Duration) (http.Handler, *memEventBus, string, string) {
	t.Helper()
	now := time.Date(2026, 12, 1, 16, 0, 0, 0, time.UTC)
	clk := ports.NewFakeClock(now)

	const (
		cookieToken  = "test-ui-cookie-token"
		machineToken = "test-machine-token"
	)
	operatorUser := domain.User{
		ID:            42,
		Login:         "operator",
		DisplayName:   "Operator One",
		Email:         "operator@example.test",
		PlatformAdmin: true,
		State:         "active",
		CreatedAt:     now.Add(-24 * time.Hour),
	}

	authRepo := &fakeAuthRepo{
		sessions: map[string]struct {
			sess domain.UISession
			user domain.User
		}{
			sha256Hex(cookieToken): {
				sess: domain.UISession{
					TokenHash: sha256Hex(cookieToken),
					UserID:    operatorUser.ID,
					CreatedAt: now.Add(-1 * time.Hour),
					ExpiresAt: now.Add(24 * time.Hour),
				},
				user: operatorUser,
			},
		},
	}

	machineRepo := &fakeMachineRepo{
		tokens: map[string]struct {
			machine domain.Machine
			tok     domain.MachineToken
			user    domain.User
		}{
			sha256Hex(machineToken): {
				machine: domain.Machine{
					ID:          7,
					OwnerUserID: operatorUser.ID,
					Name:        "worker-host",
					Kind:        "machine",
					IsOperator:  false,
				},
				tok: domain.MachineToken{
					ID:        1,
					MachineID: 7,
					TokenHash: sha256Hex(machineToken),
				},
				user: operatorUser,
			},
		},
	}

	threshold := 400000
	recOpt := 1
	baseVer := 1
	newVer := 2
	objID := int64(99)
	uiRepo := &fakeUIRepo{
		profile: uiports.UIUserProfile{
			User:                    operatorUser,
			Display:                 "large",
			AutoSuccessor:           true,
			AutoSuccessorThreshold:  &threshold,
			AutoSwitchOnUnavailable: false,
			WakeupsPaused:           false,
			Organizations: []uiports.UIOrganizationMembership{
				{ID: 1, Name: "Acme", Role: "owner", State: "active"},
			},
		},
		forYou: uiports.UIForYouData{
			PendingRequests: []uiports.UIPendingRequest{
				{
					MessageID:     101,
					ThreadID:      10,
					ThreadSubject: "Release checklist",
					AuthorHandle:  "builder@worker-host",
					Content:       "Approve release?",
					Summary:       "Release approval",
					Options:       []byte(`["Approve","Hold"]`),
					Recommended:   &recOpt,
					CreatedAt:     now.Add(-5 * time.Minute),
				},
			},
			PendingEnrollments: []domain.Enrollment{
				{
					ID:              5,
					UserCode:        "ABC123",
					MachineName:     "new-box",
					Kind:            "machine",
					State:           "pending",
					RequestedAt:     now.Add(-2 * time.Minute),
					ExpiresAt:       now.Add(10 * time.Minute),
					IntervalSeconds: 5,
				},
			},
			ProjectAlerts: []uiports.UIProjectAlert{
				{
					ID:             3,
					RepositoryID:   8,
					RepositoryKey:  "acme/app",
					RepositoryName: "app",
					Kind:           "human_version_modified",
					BaseVersion:    &baseVer,
					NewVersion:     &newVer,
					ActorLabel:     "builder@worker-host",
					Reason:         "Updated deploy port",
					CreatedAt:      now.Add(-10 * time.Minute),
				},
			},
			UnseenHandoffs: []uiports.UIUnseenHandoff{
				{
					ID:          12,
					SessionID:   55,
					SessionCode: "abcde",
					State:       "abandoned",
					TriggerKind: "auto",
					Reason:      "timeout",
					RequestedAt: now.Add(-15 * time.Minute),
				},
			},
			Drifts: []uiports.UIProjectDrift{
				{
					ID:             14,
					RepositoryID:   8,
					RepositoryKey:  "acme/app",
					RepositoryName: "app",
					MachineID:      7,
					MachineName:    "worker-host",
					Kind:           "port",
					Subject:        "8080",
					Summary:        "Port 8080 drifted",
					DetectedAt:     now.Add(-3 * time.Minute),
				},
			},
		},
		counts: uiports.UIOverviewCounts{
			OpenThreads:    4,
			ActiveSessions: 6,
			OnlineMachines: 2,
			OpenRequests:   1,
			Projects:       3,
		},
		graph: uiports.UINetworkGraph{
			Machines: []uiports.UINetworkMachine{
				{ID: 7, Name: "worker-host", Kind: "machine", Online: true, ActiveSessions: 1},
			},
			Sessions: []uiports.UINetworkSession{
				{ID: 55, Code: "abcde", Handle: "builder@worker-host", AgentName: "builder", AgentType: "codex", MachineID: 7, MachineName: "worker-host", Repo: "app", Role: "Builder", LastSeenAt: now},
			},
			Threads: []uiports.UINetworkThread{
				{ID: 10, Subject: "Release checklist", State: "open", MessageCount: 12, LastActivityAt: now},
			},
			Links: []uiports.UINetworkLink{
				{SourceType: "machine", SourceID: 7, TargetType: "session", TargetID: 55, Kind: "runs", Weight: 1},
				{SourceType: "session", SourceID: 55, TargetType: "thread", TargetID: 10, Kind: "participates", Weight: 5},
			},
		},
		activity: []uiports.UIActivityEntry{
			{
				ID:          1,
				At:          now.Add(-1 * time.Minute),
				ActorKind:   "user",
				ActorUserID: &operatorUser.ID,
				Action:      "thread.open",
				ObjectType:  "thread",
				ObjectID:    &objID,
				Details:     []byte(`{"subject":"Release checklist"}`),
			},
		},
	}

	bus := newMemEventBus()
	authSvc := authapp.NewService(noopTxManager{}, authapp.Stores{
		Users:          authRepo,
		Sessions:       authRepo,
		EmailAuth:      authRepo,
		Passkeys:       authRepo,
		AdminTelemetry: authRepo,
		AdminRefusals:  authRepo,
		Machines:       machineRepo,
	}, clk)
	uiSvc := newTestUIService(uiRepo, clk, "test-v3")
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))

	handler := NewRouter(Dependencies{
		Version:              "test-v3",
		Clock:                clk,
		Logger:               logger,
		Auth:                 authSvc,
		UI:                   uiSvc,
		EventBus:             bus,
		SSEHeartbeatInterval: heartbeat,
		StaticDir:            staticDir,
	})
	return handler, bus, cookieToken, machineToken
}

func TestUIViewsAndSelfDoc(t *testing.T) {
	t.Parallel()

	handler, _, cookieToken, machineToken := newUITestSetup(t, "", 0)

	doReq := func(method, path string, withCookie bool, withMachine bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, nil)
		req.RemoteAddr = "127.0.0.1:1234"
		if withCookie {
			req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: cookieToken})
			req.Header.Set("X-Odea-Interface", "1")
		}
		if withMachine {
			req.Header.Set("X-Odea-Token", machineToken)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	t.Run("unauthenticated requests to UI views return 401", func(t *testing.T) {
		for _, p := range []string{
			"/api/v3/ui/me",
			"/api/v3/ui/for-you",
			"/api/v3/ui/overview",
			"/api/v3/ui/network",
			"/api/v3/ui/activity",
			"/api/v3/ui/events",
		} {
			rec := doReq(http.MethodGet, p, false, false)
			if rec.Code != http.StatusUnauthorized {
				t.Fatalf("GET %s without auth = %d, want 401", p, rec.Code)
			}
		}
	})

	t.Run("non-operator machine token is forbidden on UI views", func(t *testing.T) {
		rec := doReq(http.MethodGet, "/api/v3/ui/me", false, true)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("GET /api/v3/ui/me as non-operator machine = %d, want 403", rec.Code)
		}
		recSSE := doReq(http.MethodGet, "/api/v3/ui/events", false, true)
		if recSSE.Code != http.StatusForbidden {
			t.Fatalf("GET /api/v3/ui/events as non-operator machine = %d, want 403", recSSE.Code)
		}
	})

	t.Run("GET /api/v3/ui/me returns user, organization, admin, preferences", func(t *testing.T) {
		rec := doReq(http.MethodGet, "/api/v3/ui/me", true, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if body["platform_admin"] != true {
			t.Fatalf("platform_admin = %v, want true", body["platform_admin"])
		}
		org, _ := body["organization"].(map[string]any)
		if org["name"] != "Acme" {
			t.Fatalf("organization = %v, want Acme", org)
		}
		prefs, _ := body["preferences"].(map[string]any)
		if prefs["display"] != "large" || prefs["auto_successor"] != true || prefs["wakeups_paused"] != false {
			t.Fatalf("preferences = %v", prefs)
		}
	})

	t.Run("GET /api/v3/ui/for-you aggregates all pending buckets and badge", func(t *testing.T) {
		rec := doReq(http.MethodGet, "/api/v3/ui/for-you", true, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if int(body["badge"].(float64)) != 3 {
			t.Fatalf("badge = %v, want 3", body["badge"])
		}
		for _, key := range []string{"questions", "enrollments", "project_alerts"} {
			items, ok := body[key].([]any)
			if !ok || len(items) != 1 {
				t.Fatalf("%s = %v, want 1 item", key, body[key])
			}
		}
	})

	t.Run("GET /api/v3/ui/overview returns counters and validates window_h", func(t *testing.T) {
		rec := doReq(http.MethodGet, "/api/v3/ui/overview?window_h=24", true, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		win, ok := body["window"].(map[string]any)
		if !ok {
			t.Fatalf("missing window object in overview: %v", body)
		}
		if int(win["h"].(float64)) != 24 {
			t.Fatalf("unexpected window.h: %v", win["h"])
		}

		bad := doReq(http.MethodGet, "/api/v3/ui/overview?window_h=-1", true, false)
		if bad.Code != http.StatusUnprocessableEntity {
			t.Fatalf("negative window_h status = %d, want 422", bad.Code)
		}
	})

	t.Run("GET /api/v3/ui/network returns machines, sessions, threads, links", func(t *testing.T) {
		rec := doReq(http.MethodGet, "/api/v3/ui/network", true, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if len(body["machines"].([]any)) != 1 || len(body["sessions"].([]any)) != 1 ||
			len(body["threads"].([]any)) != 1 || len(body["links"].([]any)) != 2 {
			t.Fatalf("unexpected network graph: %v", body)
		}
	})

	t.Run("GET /api/v3/ui/activity supports filters and validates since", func(t *testing.T) {
		rec := doReq(http.MethodGet, "/api/v3/ui/activity?action=thread.open&limit=10", true, false)
		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
		}
		var body map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode: %v", err)
		}
		if int(body["count"].(float64)) != 1 {
			t.Fatalf("count = %v, want 1", body["count"])
		}

		bad := doReq(http.MethodGet, "/api/v3/ui/activity?since=not-a-timestamp", true, false)
		if bad.Code != http.StatusUnprocessableEntity {
			t.Fatalf("bad since status = %d, want 422", bad.Code)
		}
	})

	t.Run("GET /api/v3/selfdoc and /api/v3/ui/selfdoc expose capabilities and routes", func(t *testing.T) {
		for _, p := range []string{"/api/v3/selfdoc", "/api/v3/ui/selfdoc"} {
			rec := doReq(http.MethodGet, p, true, false)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, body = %s", p, rec.Code, rec.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatalf("decode %s: %v", p, err)
			}
			if body["version"] != "test-v3" || body["api_version"] != "v3" {
				t.Fatalf("unexpected selfdoc metadata: %v", body)
			}
			caps := body["capabilities"].(map[string]any)
			if caps["sse_ui_events"] != true {
				t.Fatalf("expected sse_ui_events=true in %v", caps)
			}
		}
	})
}

func TestUIEventsSSEIntegration(t *testing.T) {
	defer goleak.VerifyNone(t,
		goleak.IgnoreTopFunction("net/http.(*persistConn).writeLoop"),
		goleak.IgnoreTopFunction("net/http.(*persistConn).readLoop"),
	)

	handler, bus, cookieToken, _ := newUITestSetup(t, "", 40*time.Millisecond)

	// Start a real HTTP server with a short WriteTimeout (80ms) to verify that
	// DisableWriteDeadline exempts the SSE stream from being severed.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	srv := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 2 * time.Second,
		WriteTimeout:      80 * time.Millisecond,
	}
	srvDone := make(chan struct{})
	go func() {
		defer close(srvDone)
		_ = srv.Serve(ln)
	}()
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
		<-srvDone
	}()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+ln.Addr().String()+"/api/v3/ui/events", nil)
	if err != nil {
		t.Fatalf("new request: %v", err)
	}
	req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: cookieToken})

	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("SSE connect failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("SSE status = %d, want 200", resp.StatusCode)
	}
	if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "text/event-stream") {
		t.Fatalf("Content-Type = %q, want text/event-stream", ct)
	}
	if cc := resp.Header.Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("Cache-Control = %q, want no-cache", cc)
	}
	if xab := resp.Header.Get("X-Accel-Buffering"); xab != "no" {
		t.Fatalf("X-Accel-Buffering = %q, want no", xab)
	}

	reader := bufio.NewReader(resp.Body)
	readLine := func() string {
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read SSE line: %v", err)
		}
		return strings.TrimRight(line, "\r\n")
	}

	// 1. Expect initial connected frame.
	if evLine := readLine(); evLine != "event: connected" {
		t.Fatalf("first line = %q, want 'event: connected'", evLine)
	}
	dataLine := readLine()
	if !strings.HasPrefix(dataLine, "data: ") {
		t.Fatalf("second line = %q, want 'data: ...'", dataLine)
	}
	if sep := readLine(); sep != "" {
		t.Fatalf("expected blank separator after connected, got %q", sep)
	}

	// 2. Wait for at least one heartbeat past WriteTimeout (80ms) to confirm
	//    the stream stays open beyond the server's default WriteTimeout.
	seenPing := false
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		line := readLine()
		if line == ": ping" {
			_ = readLine() // trailing blank line
			seenPing = true
			break
		}
	}
	if !seenPing {
		t.Fatal("did not receive SSE heartbeat ': ping'")
	}

	// 3. Publish a change event on the user's EventBus channel and verify delivery.
	pubPayload := []byte(`{"thread_id":10,"message_id":102}`)
	if err := bus.Publish(context.Background(), httpx.UIUserEventChannel(42), ports.Event{
		Type:       "message.created",
		Payload:    pubPayload,
		OccurredAt: time.Date(2026, 12, 1, 16, 1, 0, 0, time.UTC),
	}); err != nil {
		t.Fatalf("publish event: %v", err)
	}

	// Read until we see event: odea.change (ignoring any intervening : ping).
	for {
		line := readLine()
		if line == ": ping" || line == "" {
			continue
		}
		if line != "event: odea.change" {
			t.Fatalf("unexpected SSE line = %q, want 'event: odea.change'", line)
		}
		evData := readLine()
		if !strings.HasPrefix(evData, "data: ") {
			t.Fatalf("expected data line, got %q", evData)
		}
		var parsed map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(evData, "data: ")), &parsed); err != nil {
			t.Fatalf("unmarshal SSE event data: %v", err)
		}
		if parsed["type"] != "message.created" || parsed["channel"] != "user_42" {
			t.Fatalf("unexpected SSE change envelope: %v", parsed)
		}
		inner := parsed["payload"].(map[string]any)
		if int(inner["thread_id"].(float64)) != 10 || int(inner["message_id"].(float64)) != 102 {
			t.Fatalf("unexpected inner payload: %v", inner)
		}
		break
	}

	// 4. Cancel client context and close body; goleak.VerifyNone checks clean exit.
	cancel()
	_ = resp.Body.Close()
}

func TestStaticFileServingAndAPI404Preservation(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<!doctype html><title>Odea</title>"), 0o600); err != nil {
		t.Fatalf("write index.html: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "js", "shell"), 0o700); err != nil {
		t.Fatalf("mkdir js/shell: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "js", "app.js"), []byte("console.log('agora');"), 0o600); err != nil {
		t.Fatalf("write app.js: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "js", "shell", "screens.js"), []byte("export const SCREENS = [];"), 0o600); err != nil {
		t.Fatalf("write shell/screens.js: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "pwa"), 0o700); err != nil {
		t.Fatalf("mkdir pwa: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pwa", "sw.js"), []byte("// sw"), 0o600); err != nil {
		t.Fatalf("write sw.js: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "pwa", "icons"), 0o700); err != nil {
		t.Fatalf("mkdir pwa/icons: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pwa", "icons", "favicon-32.png"), []byte("png"), 0o600); err != nil {
		t.Fatalf("write favicon-32.png: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "passerelle"), 0o700); err != nil {
		t.Fatalf("mkdir passerelle: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "passerelle", "index.html"), []byte("<!doctype html><title>Guest</title>"), 0o600); err != nil {
		t.Fatalf("write passerelle/index.html: %v", err)
	}

	handler, _, cookieToken, _ := newUITestSetup(t, dir, 0)

	for _, uiPath := range []string{
		"/", "/ui", "/threads", "/threads/42", "/projects", "/projects/12",
		"/documents", "/network", "/usage", "/sessions", "/subscriptions",
		"/machines", "/people", "/logins",
	} {
		req := httptest.NewRequest(http.MethodGet, uiPath, nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", uiPath, rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), "text/html") {
			t.Fatalf("GET %s Content-Type = %q, want text/html", uiPath, rec.Header().Get("Content-Type"))
		}
		if !strings.Contains(rec.Body.String(), "<title>Odea</title>") {
			t.Fatalf("GET %s unexpected body: %q", uiPath, rec.Body.String())
		}
	}

	t.Run("serves guest gateway page and favicon", func(t *testing.T) {
		for _, p := range []string{"/guest", "/guest/", "/passerelle", "/passerelle/"} {
			req := httptest.NewRequest(http.MethodGet, p, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<title>Guest</title>") {
				t.Fatalf("GET %s = %d %q", p, rec.Code, rec.Body.String())
			}
			if rec.Header().Get("X-Robots-Tag") != "noindex, nofollow" {
				t.Fatalf("GET %s X-Robots-Tag = %q", p, rec.Header().Get("X-Robots-Tag"))
			}
		}
		favReq := httptest.NewRequest(http.MethodGet, "/favicon.ico", nil)
		favRec := httptest.NewRecorder()
		handler.ServeHTTP(favRec, favReq)
		if favRec.Code != http.StatusOK || favRec.Header().Get("Content-Type") != "image/png" {
			t.Fatalf("GET /favicon.ico = %d ct=%q", favRec.Code, favRec.Header().Get("Content-Type"))
		}
	})

	t.Run("redirects legacy screen paths with 307", func(t *testing.T) {
		cases := map[string]string{
			"/fils/42":          "/threads/42",
			"/fils/42/fichiers": "/threads/42/files",
			"/reseau":           "/network",
			"/consommation":     "/usage",
			"/pour-toi":         "/",
			"/teams":            "/people",
			"/equipes":          "/people",
			"/teams/42":         "/people/42",
		}
		for from, want := range cases {
			req := httptest.NewRequest(http.MethodGet, from, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusTemporaryRedirect || rec.Header().Get("Location") != want {
				t.Fatalf("GET %s = %d loc=%q, want 307 %q", from, rec.Code, rec.Header().Get("Location"), want)
			}
		}
	})

	t.Run("serves /static/js/app.js, nested modules, and /sw.js", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/static/js/app.js", nil)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "agora") {
			t.Fatalf("GET /static/js/app.js = %d %q", rec.Code, rec.Body.String())
		}

		nestedReq := httptest.NewRequest(http.MethodGet, "/static/js/shell/screens.js", nil)
		nestedRec := httptest.NewRecorder()
		handler.ServeHTTP(nestedRec, nestedReq)
		if nestedRec.Code != http.StatusOK || !strings.Contains(nestedRec.Body.String(), "SCREENS") {
			t.Fatalf("GET /static/js/shell/screens.js = %d %q", nestedRec.Code, nestedRec.Body.String())
		}

		swReq := httptest.NewRequest(http.MethodGet, "/sw.js", nil)
		swRec := httptest.NewRecorder()
		handler.ServeHTTP(swRec, swReq)
		if swRec.Code != http.StatusOK || !strings.Contains(swRec.Body.String(), "// sw") {
			t.Fatalf("GET /sw.js = %d %q", swRec.Code, swRec.Body.String())
		}
	})

	t.Run("serves /api/v3/ui/version with sorted nested modules and updates version on nested change", func(t *testing.T) {
		readVersion := func() (string, []string) {
			req := httptest.NewRequest(http.MethodGet, "/api/v3/ui/version", nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("GET /api/v3/ui/version = %d %q", rec.Code, rec.Body.String())
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
			}
			var payload struct {
				Version     string   `json:"version"`
				Stylesheets []string `json:"stylesheets"`
				Modules     []string `json:"modules"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
				t.Fatalf("decode ui/version: %v", err)
			}
			return payload.Version, payload.Modules
		}

		v1, mods1 := readVersion()
		if v1 == "" {
			t.Fatal("expected non-empty ui version")
		}
		wantMods := []string{"/static/js/app.js", "/static/js/shell/screens.js"}
		if len(mods1) != len(wantMods) || mods1[0] != wantMods[0] || mods1[1] != wantMods[1] {
			t.Fatalf("modules = %v, want %v", mods1, wantMods)
		}

		if err := os.WriteFile(filepath.Join(dir, "js", "shell", "screens.js"), []byte("export const SCREENS = ['updated'];"), 0o600); err != nil {
			t.Fatalf("rewrite nested module: %v", err)
		}
		v2, _ := readVersion()
		if v2 == "" || v2 == v1 {
			t.Fatalf("version did not change after nested module edit: v1=%q v2=%q", v1, v2)
		}
	})

	t.Run("preserves 404 JSON envelope on unknown /api/v3/* routes", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodGet, "/api/v3/unknown-endpoint", nil)
		req.RemoteAddr = "127.0.0.1:1234"
		req.AddCookie(&http.Cookie{Name: "__Host-odea_interface", Value: cookieToken})
		req.Header.Set("X-Odea-Interface", "1")
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("status = %d, want 404", rec.Code)
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), "application/json") {
			t.Fatalf("Content-Type = %q, want application/json", rec.Header().Get("Content-Type"))
		}
		if strings.Contains(rec.Body.String(), "<title>Odea</title>") {
			t.Fatal("API route must never fall back to index.html")
		}
	})
}
