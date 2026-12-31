// Package runtime serves running sessions: what their connector reports and is delivered.
package runtime

import (
	"log/slog"
	"sync"
	"time"

	messagingapp "odea/server/internal/app/messaging"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	runtimeports "odea/server/internal/ports/runtime"
)

type Stores struct {
	ConnectorTelemetry  runtimeports.ConnectorTelemetryRepository
	ConnectorBatch      runtimeports.ConnectorBatchRepository
	Installations       runtimeports.InstallationRepository
	SpawnActions        runtimeports.SpawnActionRepository
	Permissions         runtimeports.PermissionRepository
	PermissionWaits     runtimeports.PermissionWaitRepository
	PermissionLifecycle runtimeports.PermissionRequestLifecycleRepository
	Reconnect           runtimeports.ReconnectRepository
	Delivery            runtimeports.DeliveryRepository
	DeliveryState       runtimeports.DeliveryStateRepository
	DeliveryParity      runtimeports.ConnectorDeliveryParityRepository
	TurnWaits           runtimeports.TurnWaitRepository
	Secrets             runtimeports.SecretReceiptRepository
	Compactions         runtimeports.CompactionLifecycleRepository
}

type livenessStore interface {
	ports.PresenceStore
	ports.KVStore
}

type Service struct {
	tx         ports.TxManager
	stores     Stores
	sessions   runtimeports.SessionStore
	messaging  *messagingapp.Service
	bus        ports.EventBus
	ephemeral  livenessStore
	clock      ports.Clock
	secretKeys *domain.SecretKeyRing
	logger     *slog.Logger
	handoffs   handoffSide
	launches   launchSide

	permissionWaitThreshold *time.Duration

	reconnectCodeMu sync.Mutex
	reconnectCodes  map[string]string
}

func NewService(
	tx ports.TxManager,
	stores Stores,
	sessions runtimeports.SessionStore,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
	handoffs handoffSide,
	launches launchSide,
) *Service {
	if clk == nil {
		clk = ports.RealClock{}
	}
	return &Service{
		tx:        tx,
		stores:    stores,
		sessions:  sessions,
		messaging: messaging,
		bus:       bus,
		clock:     clk,
		handoffs:  handoffs,
		launches:  launches,
	}
}

func (s *Service) SetEphemeralStore(ephemeral livenessStore) {
	s.ephemeral = ephemeral
}

// SetSecretKeys attaches the key ring that opens secrets at delivery; without it they stay masked.
func (s *Service) SetSecretKeys(ring domain.SecretKeyRing) {
	s.secretKeys = &ring
}

func (s *Service) SetLogger(logger *slog.Logger) {
	s.logger = logger
}
