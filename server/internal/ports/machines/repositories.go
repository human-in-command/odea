package machines

import (
	"context"
	"time"

	"odea/server/internal/domain"
)

// Machines manages durable machine records.
type Machines interface {
	GetMachineByID(ctx context.Context, id int64) (domain.Machine, error)
	GetMachineByOwnerAndName(ctx context.Context, ownerUserID int64, name string) (domain.Machine, error)
	CreateMachine(ctx context.Context, m domain.Machine) (domain.Machine, error)
	ListMachines(ctx context.Context, ownerUserID int64, includeRetired bool) ([]domain.Machine, error)
}

// Tokens manages machine bearer tokens and rotation overlap checks.
type Tokens interface {
	GetMachineByTokenHash(ctx context.Context, tokenHash string) (domain.Machine, domain.MachineToken, domain.User, error)
	TouchMachineToken(ctx context.Context, tokenID int64, ip string, now time.Time) error
	RevokeActiveMachineTokens(ctx context.Context, machineID int64, revokedBy, reason string, now time.Time) error
	CreateMachineToken(ctx context.Context, t domain.MachineToken) (domain.MachineToken, error)
	IsMachineTokenActive(ctx context.Context, machineID, tokenID int64) (bool, error)
	HasActiveMachineToken(ctx context.Context, machineID int64) (bool, error)
}

// Lifecycle manages machine return locking and open-session termination.
type Lifecycle interface {
	EndMachineSessions(ctx context.Context, machineID int64, reason domain.SessionEndReason, now time.Time) (int64, error)
	LockMachineReturn(ctx context.Context, machineID int64) (domain.MachineReturn, error)
	BringMachineBack(ctx context.Context, machineID int64, now time.Time) error
}

// Enrollments manages device-flow enrollment requests, polling and delivery.
type Enrollments interface {
	CreateEnrollment(ctx context.Context, e domain.Enrollment) (domain.Enrollment, error)
	GetEnrollmentByUserCode(ctx context.Context, userCode string) (domain.Enrollment, error)
	GetEnrollmentByDeviceCodeHash(ctx context.Context, deviceCodeHash string) (domain.Enrollment, error)
	// MarkEnrollmentDelivered claims the delivery: domain.ErrNotFound when the
	// enrollment is no longer approved.
	MarkEnrollmentDelivered(ctx context.Context, id int64, now time.Time) error
	TouchEnrollmentPoll(ctx context.Context, id int64, now time.Time) error
}

// EnrollmentDecisions records the approval or denial of a device-flow enrollment.
type EnrollmentDecisions interface {
	ApproveEnrollment(ctx context.Context, id int64, ownerUserID int64, decidedBy string, now time.Time) (domain.Enrollment, error)
	ApproveEnrollmentWithOptions(ctx context.Context, id, ownerUserID int64, machineName string, replaceActive bool, decidedBy string, now time.Time) (domain.Enrollment, error)
	DenyEnrollment(ctx context.Context, id int64, decidedBy, note string, now time.Time) (domain.Enrollment, error)
}

// UserLookup resolves user records by ID or login for enrollment authorization.
type UserLookup interface {
	GetUserByID(ctx context.Context, id int64) (domain.User, error)
	GetUserByLogin(ctx context.Context, login string) (domain.User, error)
}
