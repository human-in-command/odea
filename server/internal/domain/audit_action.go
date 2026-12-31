package domain

type AuditAction string

const (
	AuditActionUserCreate            AuditAction = "user.create"
	AuditActionUserDisable           AuditAction = "user.disable"
	AuditActionUserEnable            AuditAction = "user.enable"
	AuditActionAdministratorGrant    AuditAction = "user.administrator.grant"
	AuditActionAdministratorWithdraw AuditAction = "user.administrator.withdraw"
	AuditActionAccessLinkCreate      AuditAction = "access_link.create"
	AuditActionAccessLinkUse         AuditAction = "access_link.use"
	AuditActionAccessLinkExpire      AuditAction = "access_link.expire"
	AuditActionAccessLinkRevoke      AuditAction = "access_link.revoke"
	AuditActionOrganizationCreate    AuditAction = "organization.create"
	AuditActionOrganizationRename    AuditAction = "organization.rename"
	AuditActionMembershipAdd         AuditAction = "membership.add"
	AuditActionTeamMemberAdd         AuditAction = "team.member.add"
	AuditActionMembershipRemove      AuditAction = "membership.remove"
	AuditActionMembershipLeave       AuditAction = "membership.leave"
	AuditActionTeamMemberRemove      AuditAction = "team.member.remove"
	AuditActionMembershipRoleChange  AuditAction = "membership.role"
	AuditActionTeamCreate            AuditAction = "team.create"
	AuditActionTeamDelete            AuditAction = "team.delete"
	AuditActionInvitationCreate      AuditAction = "invitation.create"
	AuditActionInvitationRevoke      AuditAction = "invitation.revoke"
	AuditActionMachineLink           AuditAction = "machine.link"
	AuditActionMachineRemove         AuditAction = "machine.remove"
)
