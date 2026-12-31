package domain

import (
	"strconv"
	"time"

	"odea/shared/apiv3"
)

const AccessLinkTTL = 24 * time.Hour

type AccessLink struct {
	ID              int64
	UserID          int64
	CreatedByUserID int64
	CreatedAt       time.Time
	ExpiresAt       time.Time
	UsedAt          *time.Time
	RevokedAt       *time.Time
	RevokedByUserID *int64
}

func (link AccessLink) State(now time.Time) AccessLinkState {
	switch {
	case link.UsedAt != nil:
		return AccessLinkUsed
	case link.RevokedAt != nil && link.RevokedAt.Before(link.ExpiresAt):
		return AccessLinkRevoked
	case !now.Before(link.ExpiresAt):
		return AccessLinkExpired
	default:
		return AccessLinkPending
	}
}

func (link AccessLink) Closed(actorUserID int64, now time.Time) AccessLink {
	link.RevokedAt = &now
	link.RevokedByUserID = &actorUserID
	return link
}

func PlanAccessLinkCreation(actorUserID int64, target AccountStanding, open *AccessLink, now time.Time) (retire bool, err error) {
	switch {
	case target.UserID == 0:
		return false, NotFound(
			apiv3.CodeUnknownAccount,
			"This account does not exist.",
			"Reload the list of accounts.",
		)
	case target.UserID == actorUserID:
		return false, Conflict(
			apiv3.CodeSelf,
			"An access link is for an account that cannot sign in; yours is signed in.",
			"Change your personal code under My sign-in methods.",
		)
	case target.State != OrgAccountStateActive:
		return false, Conflict(
			apiv3.CodeAccountDisabled,
			"A suspended account cannot get an access link.",
			"Reactivate the account first.",
		)
	case open != nil && open.State(now) == AccessLinkPending:
		return false, Conflict(
			apiv3.CodeAccessLinkPending,
			"This account already has a pending access link.",
			"Revoke it before creating another one.",
		)
	}
	return open != nil, nil
}

func PlanAccessLinkRevocation(link AccessLink, now time.Time) (changed bool, err error) {
	switch link.State(now) {
	case AccessLinkPending:
		return true, nil
	case AccessLinkRevoked:
		return false, nil
	default:
		return false, Conflict(
			apiv3.CodeAccessLinkClosed,
			"This access link was already used or has expired.",
			"Reload the list of accounts.",
		)
	}
}

func UnknownAccessLink() *Refusal {
	return NotFound(
		apiv3.CodeUnknownAccessLink,
		"This access link does not exist.",
		"Reload the list of accounts.",
	)
}

func UnusableAccessLink() *Refusal {
	return NewRefusal(
		statusGone,
		apiv3.CodeInvalidAccessLink,
		"This access link cannot be used.",
		"Ask a platform administrator for a new one.",
	)
}

func PlanAccessLinkUse(link AccessLink, account, creator AccountStanding, now time.Time) error {
	creatorMayGiveAccess := creator.UserID == link.CreatedByUserID && creator.PlatformAdmin && creator.State == OrgAccountStateActive
	if link.State(now) != AccessLinkPending || account.UserID != link.UserID || !creatorMayGiveAccess {
		return UnusableAccessLink()
	}
	if account.State != OrgAccountStateActive {
		return Forbidden(
			apiv3.CodeAccountDisabled,
			"This account is suspended.",
			"Contact a platform administrator.",
		)
	}
	return nil
}

func (link AccessLink) FromServer() bool { return link.CreatedByUserID == link.UserID }

func UnknownRecoveryLogin(login string) *Refusal {
	return NotFound(
		apiv3.CodeUnknownAccount,
		"No account has the login "+strconv.Quote(login)+".",
		"Check the login and run the command again.",
	)
}

func PlanAccessLinkRecovery(account AccountStanding, open *AccessLink, now time.Time) (AuditAction, error) {
	switch {
	case account.State != OrgAccountStateActive:
		return "", Conflict(
			apiv3.CodeAccountDisabled,
			"A suspended account cannot get an access link.",
			"Recover another platform administrator, who can then reactivate it.",
		)
	case !account.PlatformAdmin:
		return "", Conflict(
			apiv3.CodeNotPlatformAdmin,
			"This account is not a platform administrator.",
			"Recover a platform administrator, who can then create a link for this account on the administration screen.",
		)
	case open == nil:
		return "", nil
	case open.State(now) == AccessLinkPending:
		return AuditActionAccessLinkRevoke, nil
	}
	return AuditActionAccessLinkExpire, nil
}
