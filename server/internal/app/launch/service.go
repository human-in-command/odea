package launch

import (
	"context"
	"log/slog"

	contentapp "odea/server/internal/app/content"
	incidentsapp "odea/server/internal/app/incidents"
	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/app/shared"
	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	launchports "odea/server/internal/ports/launch"
)

type Stores struct {
	ToolAccounts        launchports.ToolAccountRepository
	Quotas              launchports.QuotaArbitrationRepository
	Installations       launchports.InstallationRepository
	MajorConfirmations  launchports.MajorConfirmationRepository
	Launches            launchports.LaunchRepository
	SpawnAttach         launchports.SpawnAttachRepository
	LaunchApprovals     launchports.LaunchApprovalRepository
	Actions             launchports.ActionRepository
	SpawnActions        launchports.SpawnActionRepository
	Handoffs            launchports.HandoffNoteCancellationRepository
	AutoHandoffNotices  launchports.AutoHandoffNoticeClearer
	WarmHibernateCancel launchports.WarmHibernateCancellationRepository
	ConnectorConfig     launchports.ConnectorConfigRepository
	TerminationRequests launchports.SessionTerminationRequestRepository
	ToolConnections     launchports.ToolConnectionRepository
	DeliveryState       launchports.DeliveryStateRepository
	Authz               launchports.AuthzRepository
	Routing             launchports.RoutingRepository
	SessionMetadata     launchports.SessionMetadataStore
	ThreadZDR           ports.ThreadZDRRepository
	Relief              launchports.ReliefRepository
}

// livenessStore is the volatile state this service needs: session
// presence and short-lived key-value entries.
type livenessStore interface {
	ports.PresenceStore
	ports.KVStore
}

// Service implements use cases for session launches, connector event-driven
// action delivery, termination, turn failures and credit failover reporting.
type Service struct {
	tx        ports.TxManager
	stores    Stores
	accounts  *toolaccounts.Service
	machines  launchports.MachineLookup
	sessions  launchports.SessionStore
	messaging *messagingapp.Service
	content   *contentapp.Service
	bus       ports.EventBus
	ephemeral livenessStore
	clock     ports.Clock
	incidents *incidentsapp.Service
	logger    *slog.Logger
	handoffs  handoffSide

	deferred deferredList
}

// SetContentService attaches an optional contentapp.Service so LaunchSession can
// attach existing documents (--doc) to the target or newly created thread.
func (s *Service) SetContentService(c *contentapp.Service) {
	s.content = c
}

// ToolAccounts returns the tool accounts service launches rely on.
func (s *Service) ToolAccounts() *toolaccounts.Service {
	return s.accounts
}

func (s *Service) SetHandoffs(handoffs handoffSide) {
	s.handoffs = handoffs
}

func (s *Service) SetEphemeralStore(ephemeral livenessStore) {
	s.ephemeral = ephemeral
}

// SetIncidentService attaches an optional incidents.Service so session metrics
// can record launch config drift incidents.
func (s *Service) SetIncidentService(incidents *incidentsapp.Service) {
	s.incidents = incidents
}

func (s *Service) SetLogger(logger *slog.Logger) {
	s.logger = logger
}

func NewService(
	tx ports.TxManager,
	stores Stores,
	accounts *toolaccounts.Service,
	machines launchports.MachineLookup,
	sessions launchports.SessionStore,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
) *Service {
	if clk == nil {
		clk = ports.RealClock{}
	}
	return &Service{
		tx:        tx,
		stores:    stores,
		accounts:  accounts,
		machines:  machines,
		sessions:  sessions,
		messaging: messaging,
		bus:       bus,
		clock:     clk,
	}
}

func (s *Service) publishMachineWake(ctx context.Context, machineID int64, live domain.LiveEvent) {
	shared.PublishMachineWake(ctx, s.bus, s.clock, machineID, live)
}
