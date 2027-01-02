package toolaccounts

import (
	"context"
	"log/slog"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	toolaccountsports "odea/server/internal/ports/toolaccounts"
)

type Stores struct {
	ToolAccounts       toolaccountsports.ToolAccountRepository
	Quotas             toolaccountsports.QuotaArbitrationRepository
	Installations      toolaccountsports.InstallationRepository
	InstallAccounts    toolaccountsports.InstallationAccountsRepository
	MachineAccess      toolaccountsports.MachineAccountAccessRepository
	ManagedCredentials toolaccountsports.ManagedCredentialRepository
	Requests           toolaccountsports.SubscriptionRequestRepository
	Requesters         toolaccountsports.SubscriptionRequesters
	Settings           toolaccountsports.SubscriptionSettings
	CredentialVault    toolaccountsports.CredentialVault
	ThreadLines        toolaccountsports.ThreadLines
	Launches           toolaccountsports.LaunchRepository
	Actions            toolaccountsports.ActionRepository
	ConnectorConfig    toolaccountsports.ConnectorConfigRepository
	InventoryChoices   toolaccountsports.InventoryChoiceBatchReader
	AuditLog           toolaccountsports.AuditLogRepository
	ToolConnections    toolaccountsports.ToolConnectionRepository
	MachineTokens      toolaccountsports.MachineTokenRepository
	DeliveryState      toolaccountsports.DeliveryStateRepository
	LevelOverrides     toolaccountsports.LevelOverrideRepository
	Levels             toolaccountsports.OrchestrationLevelRepository
	LevelsPanel        toolaccountsports.LevelsPanelRepository
	Routing            toolaccountsports.RoutingRepository
	AccountMerge       toolaccountsports.AccountMergeRepository
	ProjectMarks       ports.ProjectMarksRepository
	KeyCredit          *shared.KeyCredit
}

type livenessStore interface {
	ports.PresenceStore
	ports.KVStore
}

type HibernatedWakeRetrier interface {
	RetryWaitingHibernatedHandoffsForOwner(ctx context.Context, ownerUserID int64) (int, error)
}

type Service struct {
	tx         ports.TxManager
	stores     Stores
	machines   toolaccountsports.MachineLookup
	sessions   toolaccountsports.SessionStore
	bus        ports.EventBus
	ephemeral  livenessStore
	clock      ports.Clock
	quotaSlots *quotaReadSlots
	secretKeys *domain.SecretKeyRing

	contentKeyState domain.ContentKeyState
	logger          *slog.Logger
	hibernatedWakes HibernatedWakeRetrier
}

func (s *Service) SetHibernatedWakeRetrier(r HibernatedWakeRetrier) {
	s.hibernatedWakes = r
}

func (s *Service) SetEphemeralStore(ephemeral livenessStore) {
	s.ephemeral = ephemeral
}

func (s *Service) SetCredentialVault(vault toolaccountsports.CredentialVault) {
	s.stores.CredentialVault = vault
}

func (s *Service) SetSecretKeys(ring domain.SecretKeyRing) {
	s.secretKeys = &ring
}

func (s *Service) SetContentKeyState(state domain.ContentKeyState) {
	s.contentKeyState = state
}

func (s *Service) SetLogger(logger *slog.Logger) {
	s.logger = logger
}

func NewService(
	tx ports.TxManager,
	stores Stores,
	machines toolaccountsports.MachineLookup,
	sessions toolaccountsports.SessionStore,
	bus ports.EventBus,
	clk ports.Clock,
) *Service {
	if clk == nil {
		clk = ports.RealClock{}
	}
	return &Service{
		tx:         tx,
		stores:     stores,
		machines:   machines,
		sessions:   sessions,
		bus:        bus,
		clock:      clk,
		quotaSlots: newQuotaReadSlots(),
	}
}

func (s *Service) publishMachineWake(ctx context.Context, machineID int64, live domain.LiveEvent) {
	shared.PublishMachineWake(ctx, s.bus, s.clock, machineID, live)
}
