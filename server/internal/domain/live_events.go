package domain

// Live events are what the server publishes on its event bus: a name from the
// closed list below and one payload per name (live_event_payloads.go).

// LiveEventType is the name of a live event.
type LiveEventType string

// The live event types.
const (
	LiveTypeMessageCreated              LiveEventType = "message_created"
	LiveTypeMessagePosted               LiveEventType = "message.created"
	LiveTypeRequestCreated              LiveEventType = "request_created"
	LiveTypeThreadCreated               LiveEventType = "thread_created"
	LiveTypeThreadStateChanged          LiveEventType = "thread_state_changed"
	LiveTypeThreadClosedCold            LiveEventType = "thread.closed_cold"
	LiveTypeThreadClosedNoAgent         LiveEventType = "thread.closed_no_agent"
	LiveTypeParticipantAdded            LiveEventType = "participant_added"
	LiveTypeParticipantRemoved          LiveEventType = "participant.removed"
	LiveTypeParticipantLeft             LiveEventType = "participant.left"
	LiveTypeParticipantJoined           LiveEventType = "participant.joined"
	LiveTypePendingAgentInvite          LiveEventType = "pending_agent_invite"
	LiveTypePendingAgentInviteDecided   LiveEventType = "pending_agent_invite_decided"
	LiveTypeRequestStatusChanged        LiveEventType = "request_status_changed"
	LiveTypeRequestWithdrawn            LiveEventType = "request.withdrawn"
	LiveTypeReactionChanged             LiveEventType = "reaction_changed"
	LiveTypeWakeupScheduled             LiveEventType = "wakeup_scheduled"
	LiveTypeWakeupWithdrawn             LiveEventType = "wakeup_withdrawn"
	LiveTypeWakeupStopped               LiveEventType = "wakeup.stopped"
	LiveTypeBreadcrumb                  LiveEventType = "breadcrumb"
	LiveTypeBreadcrumbCreated           LiveEventType = "breadcrumb.created"
	LiveTypeReceiptUpdated              LiveEventType = "receipt.updated"
	LiveTypeActionRequested             LiveEventType = "action.requested"
	LiveTypeActionCreated               LiveEventType = "action.created"
	LiveTypeActionFailed                LiveEventType = "action.failed"
	LiveTypeConfigUpdated               LiveEventType = "config.updated"
	LiveTypeDeliveryClaimed             LiveEventType = "delivery.claimed"
	LiveTypeDeliveryResumed             LiveEventType = "delivery.resumed"
	LiveTypeSessionActivity             LiveEventType = "session.activity"
	LiveTypeSessionPresence             LiveEventType = "session.presence"
	LiveTypeSessionMetrics              LiveEventType = "session.metrics"
	LiveTypeSessionJoined               LiveEventType = "session.joined"
	LiveTypeSessionEndWarned            LiveEventType = "session.end_warned"
	LiveTypeSessionExpired              LiveEventType = "session.expired"
	LiveTypeHandoffRequested            LiveEventType = "handoff.requested"
	LiveTypeHandoffNoteReminder         LiveEventType = "handoff.note_reminder"
	LiveTypePermissionRequested         LiveEventType = "permission.requested"
	LiveTypePermissionDecided           LiveEventType = "permission.decided"
	LiveTypePermissionClosed            LiveEventType = "permission.closed"
	LiveTypePermissionWaitChanged       LiveEventType = "permission.wait_changed"
	LiveTypeReconnectRequested          LiveEventType = "reconnect.requested"
	LiveTypeReconnectUpdated            LiveEventType = "reconnect.updated"
	LiveTypeReconnectCode               LiveEventType = "reconnect.code"
	LiveTypeReconnectCancelled          LiveEventType = "reconnect.cancelled"
	LiveTypeCreditResumed               LiveEventType = "credit.resumed"
	LiveTypeCreditExhausted             LiveEventType = "credit.exhausted"
	LiveTypeLaunchSilent                LiveEventType = "launch.silent"
	LiveTypeDeckFiled                   LiveEventType = "deck.filed"
	LiveTypeInvitationExpired           LiveEventType = "invitation.expired"
	LiveTypeAvailabilityExpired         LiveEventType = "availability.expired"
	LiveTypeGatewayExpired              LiveEventType = "gateway.expired"
	LiveTypeGatewayExpiringSoon         LiveEventType = "gateway.expiring_soon"
	LiveTypeSecretEntrusted             LiveEventType = "secret.entrusted"
	LiveTypeSecretConsumed              LiveEventType = "secret.consumed"
	LiveTypeSecretDestroyed             LiveEventType = "secret.destroyed"
	LiveTypeRepositoryApprovalRequested LiveEventType = "repository.approval_requested"
)

// LiveEvent is one payload of the closed list: it names its own type.
type LiveEvent interface{ LiveEventType() LiveEventType }

// LiveEvents lists every live event, keyed by its name. The screens' types are
// generated from it.
type LiveEvents struct {
	MessageCreated              LiveMessageCreated              `json:"message_created"`
	MessagePosted               LiveMessagePosted               `json:"message.created"`
	RequestCreated              LiveRequestCreated              `json:"request_created"`
	ThreadCreated               LiveThreadCreated               `json:"thread_created"`
	ThreadStateChanged          LiveThreadStateChanged          `json:"thread_state_changed"`
	ThreadClosedCold            LiveThreadClosedCold            `json:"thread.closed_cold"`
	ThreadClosedNoAgent         LiveThreadClosedNoAgent         `json:"thread.closed_no_agent"`
	ParticipantAdded            LiveParticipantAdded            `json:"participant_added"`
	ParticipantRemoved          LiveParticipantRemoved          `json:"participant.removed"`
	ParticipantLeft             LiveParticipantLeft             `json:"participant.left"`
	ParticipantJoined           LiveParticipantJoined           `json:"participant.joined"`
	PendingAgentInvite          LivePendingAgentInvite          `json:"pending_agent_invite"`
	PendingAgentInviteDecided   LivePendingAgentInviteDecided   `json:"pending_agent_invite_decided"`
	RequestStatusChanged        LiveRequestStatusChanged        `json:"request_status_changed"`
	RequestWithdrawn            LiveRequestWithdrawn            `json:"request.withdrawn"`
	ReactionChanged             LiveReactionChanged             `json:"reaction_changed"`
	WakeupScheduled             LiveWakeupScheduled             `json:"wakeup_scheduled"`
	WakeupWithdrawn             LiveWakeupWithdrawn             `json:"wakeup_withdrawn"`
	WakeupStopped               LiveWakeupStopped               `json:"wakeup.stopped"`
	Breadcrumb                  LiveBreadcrumb                  `json:"breadcrumb"`
	BreadcrumbCreated           LiveBreadcrumbCreated           `json:"breadcrumb.created"`
	ReceiptUpdated              LiveReceiptUpdated              `json:"receipt.updated"`
	ActionRequested             LiveActionRequested             `json:"action.requested"`
	ActionCreated               LiveActionCreated               `json:"action.created"`
	ActionFailed                LiveActionFailed                `json:"action.failed"`
	ConfigUpdated               LiveConfigUpdated               `json:"config.updated"`
	DeliveryClaimed             LiveDeliveryClaimed             `json:"delivery.claimed"`
	DeliveryResumed             LiveDeliveryResumed             `json:"delivery.resumed"`
	SessionActivity             LiveSessionActivity             `json:"session.activity"`
	SessionPresence             LiveSessionPresence             `json:"session.presence"`
	SessionMetrics              LiveSessionMetrics              `json:"session.metrics"`
	SessionJoined               LiveSessionJoined               `json:"session.joined"`
	SessionEndWarned            LiveSessionEndWarned            `json:"session.end_warned"`
	SessionExpired              LiveSessionExpired              `json:"session.expired"`
	HandoffRequested            LiveHandoffRequested            `json:"handoff.requested"`
	HandoffNoteReminder         LiveHandoffNoteReminder         `json:"handoff.note_reminder"`
	PermissionRequested         LivePermissionRequested         `json:"permission.requested"`
	PermissionDecided           LivePermissionDecided           `json:"permission.decided"`
	PermissionClosed            LivePermissionClosed            `json:"permission.closed"`
	PermissionWaitChanged       LivePermissionWaitChanged       `json:"permission.wait_changed"`
	ReconnectRequested          LiveReconnectRequested          `json:"reconnect.requested"`
	ReconnectUpdated            LiveReconnectUpdated            `json:"reconnect.updated"`
	ReconnectCode               LiveReconnectCode               `json:"reconnect.code"`
	ReconnectCancelled          LiveReconnectCancelled          `json:"reconnect.cancelled"`
	CreditResumed               LiveCreditResumed               `json:"credit.resumed"`
	CreditExhausted             LiveCreditExhausted             `json:"credit.exhausted"`
	LaunchSilent                LiveLaunchSilent                `json:"launch.silent"`
	DeckFiled                   LiveDeckFiled                   `json:"deck.filed"`
	InvitationExpired           LiveInvitationExpired           `json:"invitation.expired"`
	AvailabilityExpired         LiveAvailabilityExpired         `json:"availability.expired"`
	GatewayExpired              LiveGatewayExpired              `json:"gateway.expired"`
	GatewayExpiringSoon         LiveGatewayExpiringSoon         `json:"gateway.expiring_soon"`
	SecretEntrusted             LiveSecretEntrusted             `json:"secret.entrusted"`
	SecretConsumed              LiveSecretConsumed              `json:"secret.consumed"`
	SecretDestroyed             LiveSecretDestroyed             `json:"secret.destroyed"`
	RepositoryApprovalRequested LiveRepositoryApprovalRequested `json:"repository.approval_requested"`
}

// LiveEventType names the event.
func (LiveMessageCreated) LiveEventType() LiveEventType { return LiveTypeMessageCreated }

// LiveEventType names the event.
func (LiveMessagePosted) LiveEventType() LiveEventType { return LiveTypeMessagePosted }

// LiveEventType names the event.
func (LiveRequestCreated) LiveEventType() LiveEventType { return LiveTypeRequestCreated }

// LiveEventType names the event.
func (LiveThreadCreated) LiveEventType() LiveEventType { return LiveTypeThreadCreated }

// LiveEventType names the event.
func (LiveThreadStateChanged) LiveEventType() LiveEventType { return LiveTypeThreadStateChanged }

// LiveEventType names the event.
func (LiveThreadClosedCold) LiveEventType() LiveEventType { return LiveTypeThreadClosedCold }

// LiveEventType names the event.
func (LiveThreadClosedNoAgent) LiveEventType() LiveEventType { return LiveTypeThreadClosedNoAgent }

// LiveEventType names the event.
func (LiveParticipantAdded) LiveEventType() LiveEventType { return LiveTypeParticipantAdded }

// LiveEventType names the event.
func (LiveParticipantRemoved) LiveEventType() LiveEventType { return LiveTypeParticipantRemoved }

// LiveEventType names the event.
func (LiveParticipantLeft) LiveEventType() LiveEventType { return LiveTypeParticipantLeft }

// LiveEventType names the event.
func (LiveParticipantJoined) LiveEventType() LiveEventType { return LiveTypeParticipantJoined }

// LiveEventType names the event.
func (LivePendingAgentInvite) LiveEventType() LiveEventType { return LiveTypePendingAgentInvite }

// LiveEventType names the event.
func (LivePendingAgentInviteDecided) LiveEventType() LiveEventType {
	return LiveTypePendingAgentInviteDecided
}

// LiveEventType names the event.
func (LiveRequestStatusChanged) LiveEventType() LiveEventType { return LiveTypeRequestStatusChanged }

// LiveEventType names the event.
func (LiveRequestWithdrawn) LiveEventType() LiveEventType { return LiveTypeRequestWithdrawn }

// LiveEventType names the event.
func (LiveReactionChanged) LiveEventType() LiveEventType { return LiveTypeReactionChanged }

// LiveEventType names the event.
func (LiveWakeupScheduled) LiveEventType() LiveEventType { return LiveTypeWakeupScheduled }

// LiveEventType names the event.
func (LiveWakeupWithdrawn) LiveEventType() LiveEventType { return LiveTypeWakeupWithdrawn }

// LiveEventType names the event.
func (LiveWakeupStopped) LiveEventType() LiveEventType { return LiveTypeWakeupStopped }

// LiveEventType names the event.
func (LiveBreadcrumb) LiveEventType() LiveEventType { return LiveTypeBreadcrumb }

// LiveEventType names the event.
func (LiveBreadcrumbCreated) LiveEventType() LiveEventType { return LiveTypeBreadcrumbCreated }

// LiveEventType names the event.
func (LiveReceiptUpdated) LiveEventType() LiveEventType { return LiveTypeReceiptUpdated }

// LiveEventType names the event.
func (LiveActionRequested) LiveEventType() LiveEventType { return LiveTypeActionRequested }

// LiveEventType names the event.
func (LiveActionCreated) LiveEventType() LiveEventType { return LiveTypeActionCreated }

// LiveEventType names the event.
func (LiveActionFailed) LiveEventType() LiveEventType { return LiveTypeActionFailed }

// LiveEventType names the event.
func (LiveConfigUpdated) LiveEventType() LiveEventType { return LiveTypeConfigUpdated }

// LiveEventType names the event.
func (LiveDeliveryClaimed) LiveEventType() LiveEventType { return LiveTypeDeliveryClaimed }

// LiveEventType names the event.
func (LiveDeliveryResumed) LiveEventType() LiveEventType { return LiveTypeDeliveryResumed }

// LiveEventType names the event.
func (LiveSessionActivity) LiveEventType() LiveEventType { return LiveTypeSessionActivity }

// LiveEventType names the event.
func (LiveSessionPresence) LiveEventType() LiveEventType { return LiveTypeSessionPresence }

// LiveEventType names the event.
func (LiveSessionMetrics) LiveEventType() LiveEventType { return LiveTypeSessionMetrics }

// LiveEventType names the event.
func (LiveSessionJoined) LiveEventType() LiveEventType { return LiveTypeSessionJoined }

// LiveEventType names the event.
func (LiveSessionEndWarned) LiveEventType() LiveEventType { return LiveTypeSessionEndWarned }

// LiveEventType names the event.
func (LiveSessionExpired) LiveEventType() LiveEventType { return LiveTypeSessionExpired }

// LiveEventType names the event.
func (LiveHandoffRequested) LiveEventType() LiveEventType { return LiveTypeHandoffRequested }

// LiveEventType names the event.
func (LiveHandoffNoteReminder) LiveEventType() LiveEventType { return LiveTypeHandoffNoteReminder }

// LiveEventType names the event.
func (LivePermissionRequested) LiveEventType() LiveEventType { return LiveTypePermissionRequested }

// LiveEventType names the event.
func (LivePermissionDecided) LiveEventType() LiveEventType { return LiveTypePermissionDecided }

// LiveEventType names the event.
func (LivePermissionWaitChanged) LiveEventType() LiveEventType { return LiveTypePermissionWaitChanged }

// LiveEventType names the event.
func (LivePermissionClosed) LiveEventType() LiveEventType { return LiveTypePermissionClosed }

// LiveEventType names the event.
func (LiveReconnectRequested) LiveEventType() LiveEventType { return LiveTypeReconnectRequested }

// LiveEventType names the event.
func (LiveReconnectUpdated) LiveEventType() LiveEventType { return LiveTypeReconnectUpdated }

// LiveEventType names the event.
func (LiveReconnectCode) LiveEventType() LiveEventType { return LiveTypeReconnectCode }

// LiveEventType names the event.
func (LiveReconnectCancelled) LiveEventType() LiveEventType { return LiveTypeReconnectCancelled }

// LiveEventType names the event.
func (LiveCreditResumed) LiveEventType() LiveEventType { return LiveTypeCreditResumed }

// LiveEventType names the event.
func (LiveCreditExhausted) LiveEventType() LiveEventType { return LiveTypeCreditExhausted }

// LiveEventType names the event.
func (LiveLaunchSilent) LiveEventType() LiveEventType { return LiveTypeLaunchSilent }

// LiveEventType names the event.
func (LiveDeckFiled) LiveEventType() LiveEventType { return LiveTypeDeckFiled }

// LiveEventType names the event.
func (LiveInvitationExpired) LiveEventType() LiveEventType { return LiveTypeInvitationExpired }

// LiveEventType names the event.
func (LiveAvailabilityExpired) LiveEventType() LiveEventType { return LiveTypeAvailabilityExpired }

// LiveEventType names the event.
func (LiveGatewayExpired) LiveEventType() LiveEventType { return LiveTypeGatewayExpired }

// LiveEventType names the event.
func (LiveGatewayExpiringSoon) LiveEventType() LiveEventType { return LiveTypeGatewayExpiringSoon }

// LiveEventType names the event.
func (LiveSecretEntrusted) LiveEventType() LiveEventType { return LiveTypeSecretEntrusted }

// LiveEventType names the event.
func (LiveSecretConsumed) LiveEventType() LiveEventType { return LiveTypeSecretConsumed }

// LiveEventType names the event.
func (LiveSecretDestroyed) LiveEventType() LiveEventType { return LiveTypeSecretDestroyed }

// LiveEventType names the event.
func (LiveRepositoryApprovalRequested) LiveEventType() LiveEventType {
	return LiveTypeRepositoryApprovalRequested
}
