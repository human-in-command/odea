package domain

import (
	"slices"
)

type JournalKind string

const (
	JournalKindSignIn                 JournalKind = "sign_in"
	JournalKindAccountCreated         JournalKind = "account_created"
	JournalKindAccountSuspended       JournalKind = "account_suspended"
	JournalKindAccountReactivated     JournalKind = "account_reactivated"
	JournalKindAdministratorGiven     JournalKind = "administrator_given"
	JournalKindAdministratorWithdrawn JournalKind = "administrator_withdrawn"
	JournalKindAccessLinkCreated      JournalKind = "access_link_created"
	JournalKindAccessLinkUsed         JournalKind = "access_link_used"
	JournalKindAccessLinkExpired      JournalKind = "access_link_expired"
	JournalKindAccessLinkRevoked      JournalKind = "access_link_revoked"
	JournalKindOrganizationCreated    JournalKind = "organization_created"
	JournalKindOrganizationRenamed    JournalKind = "organization_renamed"
	JournalKindMemberAdded            JournalKind = "member_added"
	JournalKindMemberRemoved          JournalKind = "member_removed"
	JournalKindRoleChanged            JournalKind = "role_changed"
	JournalKindTeamCreated            JournalKind = "team_created"
	JournalKindTeamRemoved            JournalKind = "team_removed"
	JournalKindInvitationCreated      JournalKind = "invitation_created"
	JournalKindInvitationRevoked      JournalKind = "invitation_revoked"
	JournalKindMachineLinked          JournalKind = "machine_linked"
	JournalKindMachineRemoved         JournalKind = "machine_removed"
)

func AllJournalKinds() []JournalKind {
	return []JournalKind{
		JournalKindSignIn,
		JournalKindAccountCreated, JournalKindAccountSuspended, JournalKindAccountReactivated,
		JournalKindAdministratorGiven, JournalKindAdministratorWithdrawn,
		JournalKindAccessLinkCreated, JournalKindAccessLinkUsed, JournalKindAccessLinkExpired, JournalKindAccessLinkRevoked,
		JournalKindOrganizationCreated, JournalKindOrganizationRenamed, JournalKindMemberAdded, JournalKindMemberRemoved, JournalKindRoleChanged,
		JournalKindTeamCreated, JournalKindTeamRemoved, JournalKindInvitationCreated, JournalKindInvitationRevoked,
		JournalKindMachineLinked, JournalKindMachineRemoved,
	}
}

func AdministrationKinds() []JournalKind {
	return AllJournalKinds()[1:]
}

func (k JournalKind) Valid() bool { return inList(k, AllJournalKinds()) }

func (k JournalKind) AuditActions() []AuditAction {
	switch k {
	case JournalKindAccountCreated:
		return []AuditAction{AuditActionUserCreate}
	case JournalKindAccountSuspended:
		return []AuditAction{AuditActionUserDisable}
	case JournalKindAccountReactivated:
		return []AuditAction{AuditActionUserEnable}
	case JournalKindAdministratorGiven:
		return []AuditAction{AuditActionAdministratorGrant}
	case JournalKindAdministratorWithdrawn:
		return []AuditAction{AuditActionAdministratorWithdraw}
	case JournalKindAccessLinkCreated:
		return []AuditAction{AuditActionAccessLinkCreate}
	case JournalKindAccessLinkUsed:
		return []AuditAction{AuditActionAccessLinkUse}
	case JournalKindAccessLinkExpired:
		return []AuditAction{AuditActionAccessLinkExpire}
	case JournalKindAccessLinkRevoked:
		return []AuditAction{AuditActionAccessLinkRevoke}
	case JournalKindOrganizationCreated:
		return []AuditAction{AuditActionOrganizationCreate}
	case JournalKindOrganizationRenamed:
		return []AuditAction{AuditActionOrganizationRename}
	case JournalKindMemberAdded:
		return []AuditAction{AuditActionMembershipAdd, AuditActionTeamMemberAdd}
	case JournalKindMemberRemoved:
		return []AuditAction{AuditActionMembershipRemove, AuditActionMembershipLeave, AuditActionTeamMemberRemove}
	case JournalKindRoleChanged:
		return []AuditAction{AuditActionMembershipRoleChange}
	case JournalKindTeamCreated:
		return []AuditAction{AuditActionTeamCreate}
	case JournalKindTeamRemoved:
		return []AuditAction{AuditActionTeamDelete}
	case JournalKindInvitationCreated:
		return []AuditAction{AuditActionInvitationCreate}
	case JournalKindInvitationRevoked:
		return []AuditAction{AuditActionInvitationRevoke}
	case JournalKindMachineLinked:
		return []AuditAction{AuditActionMachineLink}
	case JournalKindMachineRemoved:
		return []AuditAction{AuditActionMachineRemove}
	default:
		return nil
	}
}

func JournalKindOfAuditAction(action AuditAction) (JournalKind, bool) {
	for _, kind := range AdministrationKinds() {
		if slices.Contains(kind.AuditActions(), action) {
			return kind, true
		}
	}
	return "", false
}
