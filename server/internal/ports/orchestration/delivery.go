package orchestration

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// DeliverySessionCreditInput carries the session attributes needed to evaluate
// switching suspensions and quota-exhaustion pauses without re-reading sessions.
type DeliverySessionCreditInput struct {
	SessionID      int64
	MachineID      int64
	Adapter        string
	AgentType      string
	Model          string
	ToolAccountID  *int64
	InstallationID *int64
}

// DeliveryProbe is one session of a delivery pass and the cursors it reads from.
type DeliveryProbe struct {
	SessionID  int64
	AgentID    int64
	AfterMsgID int64
	AfterBCID  int64
}

// DeliveryRepository manages connector delivery stream claims, heartbeats,
// single-session delivery state, and undelivered item fetches.
type DeliveryRepository interface {
	ClaimSessionDelivery(ctx context.Context, sessionID, machineID int64, deliverer string, now time.Time) (domain.SessionDeliverer, error)
	ReleaseSessionDelivery(ctx context.Context, sessionID, machineID int64) error
	GetDeliverySessionState(ctx context.Context, sessionID int64) (domain.DeliverySessionState, error)
	UpdateDeliveryHeartbeat(ctx context.Context, sessionID int64, blocked *string, now time.Time) error
	FetchUndeliveredItems(ctx context.Context, st domain.DeliverySessionState, afterMsgID, afterBCID int64, limit int) ([]domain.DeliveryItem, error)
	// ListSessionsMaybePending keys the probed sessions that may have something
	// to receive. It may name more than FetchUndeliveredItems would serve,
	// never fewer: that method alone decides what is delivered.
	ListSessionsMaybePending(ctx context.Context, probes []DeliveryProbe) (map[int64]bool, error)
}

// DeliveryStateRepository reads batch session/credit states and updates
// turn-failure blockage state.
type DeliveryStateRepository interface {
	GetDeliverySessionStates(ctx context.Context, sessionIDs []int64) (map[int64]domain.DeliverySessionState, error)
	GetOwnerCreditAndSuspensionStates(ctx context.Context, ownerUserID int64, sessions []DeliverySessionCreditInput, installations []domain.Installation) (map[int64]domain.DeliverySessionState, error)
	// SetTurnFailureBlockage records a failed turn on the session: author
	// 'turn'. ClearTurnBlockage clears only a 'turn' state (no-op otherwise):
	// only a turn that really succeeds lifts a turn failure.
	SetTurnFailureBlockage(ctx context.Context, sessionID int64, cause, kind string, now time.Time) error
	ClearTurnBlockage(ctx context.Context, sessionID int64) error
}

type ReceiptTarget struct {
	SessionID          int64
	ThreadID           int64
	ReceivedUpto       int64
	OwnerUserID        *int64
	TeamID             *int64
	TeamVisibility     string
	ParticipantUserIDs []int64
}

// TurnWaitRepository advances delivery cursors and manages turn waits.
type TurnWaitRepository interface {
	AdvanceDeliveryCursor(ctx context.Context, sessionID int64, msgCursor, bcCursor int64, mode domain.WakeMode, now time.Time) (int64, int64, error)
	ListAckedReceiptTargets(ctx context.Context, sessionIDs []int64, receivedAt time.Time) ([]ReceiptTarget, error)
	CreateTurnWait(ctx context.Context, sessionID, threadID, lineID int64, messageIDs []int64, since, now time.Time) (domain.TurnWait, error)
	GetTurnWait(ctx context.Context, sessionID, lineID int64) (domain.TurnWait, error)
	MarkTurnWaitDelivered(ctx context.Context, sessionID, lineID int64, now time.Time) (bool, error)
}

// ConnectorDeliveryParityRepository provides connector delivery helpers:
// blockage-only updates for non-listening streams, future-cursor bounds, and
// ended-session successor lookup.
type ConnectorDeliveryParityRepository interface {
	UpdateDeliveryBlockageOnly(ctx context.Context, sessionID int64, blocked string, now time.Time) error
	GetMaxDeliveryIDs(ctx context.Context) (maxMsgID int64, maxBCID int64, err error)
	GetSessionSuccessorID(ctx context.Context, sessionID int64) (*int64, error)
	// HasOtherDeliveryClaimSince reports whether the connector of the machine
	// claimed, after since, an open session that is not in known.
	HasOtherDeliveryClaimSince(ctx context.Context, machineID int64, since time.Time, known []int64) (bool, error)
}

// SecretReceiptRepository records acknowledged deliveries of entrusted secrets.
type SecretReceiptRepository interface {
	// MarkSecretsReceivedUpTo marks pending secret messages up to msgCursor
	// as received by the session and erases the clear text of secrets whose
	// recipients have received them. It returns the erased message IDs.
	MarkSecretsReceivedUpTo(ctx context.Context, sessionID, msgCursor int64, now time.Time) ([]int64, error)
}

// CompactionLifecycleRepository supports auto-observing manual compaction
// completion when a session's measured context drops by more than half.
type CompactionLifecycleRepository interface {
	GetSessionContextUsed(ctx context.Context, sessionID int64) (*int, error)
	CompleteOpenCompactionsForSession(ctx context.Context, sessionID int64, contextBefore, contextAfter int, now time.Time) ([]int64, error)
}
