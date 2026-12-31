package machines

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

type InstallationCodeRecord struct {
	ID          int64
	OwnerUserID *int64
	MachineID   *int64
	CreatedAt   time.Time
	ExpiresAt   time.Time
	UsedAt      *time.Time
}

type InstallationBoundMachine struct {
	ID          int64
	Name        string
	IsInterface bool
	IsOperator  bool
	Return      domain.MachineReturn
}

type InstallationUnboundMachine struct {
	ID         int64
	RetiredAt  *time.Time
	IsOperator bool
}

type ConnectorSelfRevokeMachine struct {
	Kind        string
	IsInterface bool
}

type InstallationCodes interface {
	GetInstallationCodeByHash(ctx context.Context, codeHash string) (InstallationCodeRecord, error)
	LockInstallationCodeByHash(ctx context.Context, codeHash string) (InstallationCodeRecord, error)
	MarkInstallationCodeUsed(ctx context.Context, codeID int64, usedAt time.Time, machineName, usedIP string, tokenID int64) error
}

type InstallationNameChecks interface {
	IsOwnerOperatorMachineName(ctx context.Context, ownerUserID int64, name string) (bool, error)
	FindRetiredMachineMergedTarget(ctx context.Context, ownerUserID int64, name string) (mergedInto string, found bool, err error)
	CountActiveTokensForOwnerMachineName(ctx context.Context, ownerUserID int64, name string) (int, error)
	HasInterfaceMachineNameCollision(ctx context.Context, name string) (bool, error)
}

type InstallationMachines interface {
	GetBoundMachineReturnInfo(ctx context.Context, machineID int64) (InstallationBoundMachine, error)
	GetBoundMachineForEnroll(ctx context.Context, machineID int64) (InstallationBoundMachine, error)
	FindUnboundMachineForEnroll(ctx context.Context, ownerUserID *int64, name string) (InstallationUnboundMachine, error)
	CreateEnrolledMachine(ctx context.Context, ownerUserID *int64, name string, now time.Time) (int64, error)
	GetMachineKindAndInterface(ctx context.Context, machineID int64) (ConnectorSelfRevokeMachine, error)
}

type InstallationTokens interface {
	RevokeActiveMachineTokensCount(ctx context.Context, machineID int64, revokedBy, reason string, now time.Time) (int64, error)
	InsertEnrollmentMachineToken(ctx context.Context, machineID int64, tokenHash string, issuedAt time.Time) (int64, error)
}
