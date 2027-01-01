package domain

type LiveEventType string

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
	LiveTypeQuestionExpired             LiveEventType = "question.expired"
	LiveTypeGatewayExpired              LiveEventType = "gateway.expired"
	LiveTypeGatewayExpiringSoon         LiveEventType = "gateway.expiring_soon"
	LiveTypeSecretEntrusted             LiveEventType = "secret.entrusted"
	LiveTypeSecretConsumed              LiveEventType = "secret.consumed"
	LiveTypeSecretDestroyed             LiveEventType = "secret.destroyed"
	LiveTypeRepositoryApprovalRequested LiveEventType = "repository.approval_requested"
	LiveTypeSecretApprovalRequested     LiveEventType = "secret.approval_requested"
	LiveTypeProjectColorChanged         LiveEventType = "project.color_changed"
	LiveTypeStructuresChanged           LiveEventType = "structures.changed"
)

type LiveEvent interface{ LiveEventType() LiveEventType }

// The screens' types are generated from it.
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
	QuestionExpired             LiveQuestionExpired             `json:"question.expired"`
	GatewayExpired              LiveGatewayExpired              `json:"gateway.expired"`
	GatewayExpiringSoon         LiveGatewayExpiringSoon         `json:"gateway.expiring_soon"`
	SecretEntrusted             LiveSecretEntrusted             `json:"secret.entrusted"`
	SecretConsumed              LiveSecretConsumed              `json:"secret.consumed"`
	SecretDestroyed             LiveSecretDestroyed             `json:"secret.destroyed"`
	RepositoryApprovalRequested LiveRepositoryApprovalRequested `json:"repository.approval_requested"`
	SecretApprovalRequested     LiveSecretApprovalRequested     `json:"secret.approval_requested"`
	ProjectColorChanged         LiveProjectColorChanged         `json:"project.color_changed"`
	StructuresChanged           LiveStructuresChanged           `json:"structures.changed"`
}

func (LiveMessageCreated) LiveEventType() LiveEventType { return LiveTypeMessageCreated }

func (LiveMessagePosted) LiveEventType() LiveEventType { return LiveTypeMessagePosted }

func (LiveRequestCreated) LiveEventType() LiveEventType { return LiveTypeRequestCreated }

func (LiveThreadCreated) LiveEventType() LiveEventType { return LiveTypeThreadCreated }

func (LiveThreadStateChanged) LiveEventType() LiveEventType { return LiveTypeThreadStateChanged }

func (LiveThreadClosedCold) LiveEventType() LiveEventType { return LiveTypeThreadClosedCold }

func (LiveThreadClosedNoAgent) LiveEventType() LiveEventType { return LiveTypeThreadClosedNoAgent }

func (LiveParticipantAdded) LiveEventType() LiveEventType { return LiveTypeParticipantAdded }

func (LiveParticipantRemoved) LiveEventType() LiveEventType { return LiveTypeParticipantRemoved }

func (LiveParticipantLeft) LiveEventType() LiveEventType { return LiveTypeParticipantLeft }

func (LiveParticipantJoined) LiveEventType() LiveEventType { return LiveTypeParticipantJoined }

func (LivePendingAgentInvite) LiveEventType() LiveEventType { return LiveTypePendingAgentInvite }

func (LivePendingAgentInviteDecided) LiveEventType() LiveEventType {
	return LiveTypePendingAgentInviteDecided
}

func (LiveRequestStatusChanged) LiveEventType() LiveEventType { return LiveTypeRequestStatusChanged }

func (LiveRequestWithdrawn) LiveEventType() LiveEventType { return LiveTypeRequestWithdrawn }

func (LiveReactionChanged) LiveEventType() LiveEventType { return LiveTypeReactionChanged }

func (LiveWakeupScheduled) LiveEventType() LiveEventType { return LiveTypeWakeupScheduled }

func (LiveWakeupWithdrawn) LiveEventType() LiveEventType { return LiveTypeWakeupWithdrawn }

func (LiveWakeupStopped) LiveEventType() LiveEventType { return LiveTypeWakeupStopped }

func (LiveBreadcrumb) LiveEventType() LiveEventType { return LiveTypeBreadcrumb }

func (LiveBreadcrumbCreated) LiveEventType() LiveEventType { return LiveTypeBreadcrumbCreated }

func (LiveReceiptUpdated) LiveEventType() LiveEventType { return LiveTypeReceiptUpdated }

func (LiveActionRequested) LiveEventType() LiveEventType { return LiveTypeActionRequested }

func (LiveActionCreated) LiveEventType() LiveEventType { return LiveTypeActionCreated }

func (LiveActionFailed) LiveEventType() LiveEventType { return LiveTypeActionFailed }

func (LiveConfigUpdated) LiveEventType() LiveEventType { return LiveTypeConfigUpdated }

func (LiveDeliveryClaimed) LiveEventType() LiveEventType { return LiveTypeDeliveryClaimed }

func (LiveDeliveryResumed) LiveEventType() LiveEventType { return LiveTypeDeliveryResumed }

func (LiveSessionActivity) LiveEventType() LiveEventType { return LiveTypeSessionActivity }

func (LiveSessionPresence) LiveEventType() LiveEventType { return LiveTypeSessionPresence }

func (LiveSessionMetrics) LiveEventType() LiveEventType { return LiveTypeSessionMetrics }

func (LiveSessionJoined) LiveEventType() LiveEventType { return LiveTypeSessionJoined }

func (LiveSessionEndWarned) LiveEventType() LiveEventType { return LiveTypeSessionEndWarned }

func (LiveSessionExpired) LiveEventType() LiveEventType { return LiveTypeSessionExpired }

func (LiveHandoffRequested) LiveEventType() LiveEventType { return LiveTypeHandoffRequested }

func (LiveHandoffNoteReminder) LiveEventType() LiveEventType { return LiveTypeHandoffNoteReminder }

func (LivePermissionRequested) LiveEventType() LiveEventType { return LiveTypePermissionRequested }

func (LivePermissionDecided) LiveEventType() LiveEventType { return LiveTypePermissionDecided }

func (LivePermissionWaitChanged) LiveEventType() LiveEventType { return LiveTypePermissionWaitChanged }

func (LivePermissionClosed) LiveEventType() LiveEventType { return LiveTypePermissionClosed }

func (LiveReconnectRequested) LiveEventType() LiveEventType { return LiveTypeReconnectRequested }

func (LiveReconnectUpdated) LiveEventType() LiveEventType { return LiveTypeReconnectUpdated }

func (LiveReconnectCode) LiveEventType() LiveEventType { return LiveTypeReconnectCode }

func (LiveReconnectCancelled) LiveEventType() LiveEventType { return LiveTypeReconnectCancelled }

func (LiveCreditResumed) LiveEventType() LiveEventType { return LiveTypeCreditResumed }

func (LiveCreditExhausted) LiveEventType() LiveEventType { return LiveTypeCreditExhausted }

func (LiveLaunchSilent) LiveEventType() LiveEventType { return LiveTypeLaunchSilent }

func (LiveDeckFiled) LiveEventType() LiveEventType { return LiveTypeDeckFiled }

func (LiveInvitationExpired) LiveEventType() LiveEventType { return LiveTypeInvitationExpired }

func (LiveAvailabilityExpired) LiveEventType() LiveEventType { return LiveTypeAvailabilityExpired }

func (LiveQuestionExpired) LiveEventType() LiveEventType { return LiveTypeQuestionExpired }

func (LiveGatewayExpired) LiveEventType() LiveEventType { return LiveTypeGatewayExpired }

func (LiveGatewayExpiringSoon) LiveEventType() LiveEventType { return LiveTypeGatewayExpiringSoon }

func (LiveSecretEntrusted) LiveEventType() LiveEventType { return LiveTypeSecretEntrusted }

func (LiveSecretConsumed) LiveEventType() LiveEventType { return LiveTypeSecretConsumed }

func (LiveSecretDestroyed) LiveEventType() LiveEventType { return LiveTypeSecretDestroyed }

func (LiveSecretApprovalRequested) LiveEventType() LiveEventType {
	return LiveTypeSecretApprovalRequested
}

func (LiveRepositoryApprovalRequested) LiveEventType() LiveEventType {
	return LiveTypeRepositoryApprovalRequested
}

func (LiveProjectColorChanged) LiveEventType() LiveEventType { return LiveTypeProjectColorChanged }

func (LiveStructuresChanged) LiveEventType() LiveEventType { return LiveTypeStructuresChanged }
