package domain

type AccessLinkAction string

const (
	AccessLinkActionCreate AccessLinkAction = "access_link.create"
	AccessLinkActionUse    AccessLinkAction = "access_link.use"
	AccessLinkActionExpire AccessLinkAction = "access_link.expire"
	AccessLinkActionRevoke AccessLinkAction = "access_link.revoke"
)
