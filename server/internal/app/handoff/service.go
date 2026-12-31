// Package handoff replaces a session by its successor: request, note, launch, sleep, wake-up and rescue.
package handoff

import (
	"log/slog"
	"sync"
	"time"

	launchapp "odea/server/internal/app/launch"
	messagingapp "odea/server/internal/app/messaging"
	toolaccountsapp "odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	handoffports "odea/server/internal/ports/handoff"
)

type livenessStore interface {
	ports.PresenceStore
	ports.KVStore
}

type Service struct {
	tx          ports.TxManager
	stores      Stores
	sessions    handoffports.SessionStore
	messaging   *messagingapp.Service
	launches    *launchapp.Service
	accounts    *toolaccountsapp.Service
	bus         ports.EventBus
	ephemeral   livenessStore
	autoLocks   ports.LockStore
	clock       ports.Clock
	secretKeys  *domain.SecretKeyRing
	conductRepo ports.ConductRepository
	logger      *slog.Logger

	autoMu           sync.Mutex
	autoRefusalUntil map[int64]time.Time
	// autoOwnerLast is the request time of each owner's latest automatic handoff,
	// the in-process fallback of the per-owner pace (see auto_handoff_pace in the domain).
	autoOwnerLast  map[int64]time.Time
	autoQueueMu    sync.Mutex
	autoOwnerLocks map[int64]*sync.Mutex
}

func NewService(
	tx ports.TxManager,
	stores Stores,
	sessions handoffports.SessionStore,
	messaging *messagingapp.Service,
	bus ports.EventBus,
	clk ports.Clock,
	launches *launchapp.Service,
) *Service {
	if clk == nil {
		clk = ports.RealClock{}
	}
	var accounts *toolaccountsapp.Service
	if launches != nil {
		accounts = launches.ToolAccounts()
	}
	return &Service{
		accounts:  accounts,
		tx:        tx,
		stores:    stores,
		sessions:  sessions,
		messaging: messaging,
		launches:  launches,
		bus:       bus,
		clock:     clk,
	}
}

func (s *Service) SetEphemeralStore(ephemeral livenessStore) {
	s.ephemeral = ephemeral
}

func (s *Service) SetLockStore(locks ports.LockStore) {
	s.autoLocks = locks
}

func (s *Service) SetSecretKeys(ring domain.SecretKeyRing) {
	s.secretKeys = &ring
}

// SetConductRepository attaches the optional persistence adapter used to
// record handoff conduct reminders, follow-ups, and guardrail refusals.
func (s *Service) SetConductRepository(repo ports.ConductRepository) {
	s.conductRepo = repo
}

func (s *Service) SetLogger(logger *slog.Logger) {
	s.logger = logger
}

func (s *Service) deferredLogger() *slog.Logger {
	if s.logger != nil {
		return s.logger
	}
	return slog.Default()
}
