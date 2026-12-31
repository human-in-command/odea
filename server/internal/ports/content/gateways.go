package content

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// GatewayRuntimeRepository reads guest gateways and updates activation/activity state.
type GatewayRuntimeRepository interface {
	ListGateways(ctx context.Context, threadID int64) ([]domain.GatewayRecord, error)
	ListManagedGateways(ctx context.Context, userID int64) ([]domain.ManagedGateway, error)
	GetGatewayByCodeHash(ctx context.Context, codeHash string) (domain.GatewayRecord, error)
	GetGatewayByID(ctx context.Context, gwID int64) (domain.GatewayRecord, error)
	ActivateGateway(ctx context.Context, gwID int64, tokenHash string, now time.Time) (domain.GatewayRecord, error)
	TouchGateway(ctx context.Context, gwID int64, now time.Time) error
}

// GatewayManageRepository creates, revokes, extends, and rearms guest gateways.
type GatewayManageRepository interface {
	CreateGateway(ctx context.Context, gw domain.GatewayRecord, now time.Time) (domain.GatewayRecord, error)
	RevokeGateway(ctx context.Context, threadID, gwID int64, revokedBy string, now time.Time) (domain.GatewayRecord, error)
	ExtendGateway(ctx context.Context, threadID, gwID int64, newExpiresAt time.Time) (domain.GatewayRecord, error)
	RearmGateway(ctx context.Context, threadID, gwID int64, newSalt, newCodeHash string, newExpiresAt time.Time, includeHistory *bool, sinceMessageID *int64, issuerUserID int64) (domain.GatewayRecord, error)
}
