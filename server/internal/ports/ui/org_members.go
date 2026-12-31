package ui

import (
	"context"
	"errors"
	"time"

	"odea/server/internal/domain"
)

var (
	ErrLastActiveOrgAdmin = errors.New("last active organization admin")
)

type UIOrgMemberRow struct {
	UserID int64
	Login  string
	Role   string
}

type UIOrgAccountStateRow struct {
	UserID         int64
	Login          string
	PlatformAdmin  bool
	Role           *string
	InvitedHere    bool
	OtherOrgsCount int
}

type RemoveTeamMemberTxParams struct {
	ActorUserID  int64
	TeamID       int64
	TargetUserID int64
	TargetLogin  string
	Now          time.Time
}

type OrgDepartureTxParams struct {
	ActorUserID  int64
	OrgID        int64
	TargetUserID int64
	TargetLogin  string
	TargetRole   string
	Now          time.Time
}

type ChangeOrgMemberRoleTxParams struct {
	ActorUserID        int64
	ActorPlatformAdmin bool
	OrgID              int64
	TargetUserID       int64
	TargetLogin        string
	Role               domain.OrgRole
	Now                time.Time
}

type SetOrgAccountStateTxParams struct {
	ActorUserID  int64
	OrgID        int64
	TargetUserID int64
	TargetLogin  string
	TargetRole   *string
	TargetState  string
	Now          time.Time
}

type UIOrgMembersRepository interface {
	GetOrgMemberByLogin(ctx context.Context, orgID int64, normLogin string) (UIOrgMemberRow, error)
	GetUserLoginByID(ctx context.Context, userID int64) (string, error)
	AddTeamMemberTx(ctx context.Context, actorUserID, teamID, targetUserID int64, exactLogin string, now time.Time) error
	RemoveTeamMemberTx(ctx context.Context, p RemoveTeamMemberTxParams) ([]int64, error)
	OrgDepartureTx(ctx context.Context, p OrgDepartureTxParams) ([]int64, error)
	ChangeOrgMemberRoleTx(ctx context.Context, p ChangeOrgMemberRoleTxParams) error
}

type UIOrgAccountStateRepository interface {
	GetOrgAccountStateTarget(ctx context.Context, orgID int64, normLogin string) (UIOrgAccountStateRow, error)
	SetOrgAccountStateTx(ctx context.Context, p SetOrgAccountStateTxParams) error
}
