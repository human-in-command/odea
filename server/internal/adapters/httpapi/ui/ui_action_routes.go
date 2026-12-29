package ui

import "net/http"

func (h *Handler) registerActionRoutes(mux *http.ServeMux) {
	// Messaging & For You
	h.registerMessagingRoutes(mux)
	mux.HandleFunc("POST /api/v3/ui/question/{request_id}/close", h.handleUICloseQuestion)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/pin", h.handleUIPinThread)
	mux.HandleFunc("PUT /api/v3/ui/threads/{thread_id}/pin", h.handleUISetThreadPin)
	mux.HandleFunc("DELETE /api/v3/ui/threads/{thread_id}/pin", h.handleUIUnpinThread)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/wakeups/preview", h.handleUIWakeupPreview)

	// Thread administration
	mux.HandleFunc("POST /api/v3/admin/threads/{thread_id}/close", h.handleAdminCloseThread)
	mux.HandleFunc("POST /api/v3/admin/threads/{thread_id}/reopen", h.handleAdminReopenThread)
	mux.HandleFunc("POST /api/v3/admin/threads/{thread_id}/rename", h.handleAdminRenameThread)
	mux.HandleFunc("POST /api/v3/admin/threads/{thread_id}/goal", h.handleAdminSetThreadGoal)
	mux.HandleFunc("POST /api/v3/admin/threads/{thread_id}/goal/confirm", h.handleAdminConfirmThreadGoal)
	mux.HandleFunc("PUT /api/v3/ui/threads/{thread_id}/access", h.handleUISetThreadAccess)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/open-to-team", h.handleUIOpenThreadToTeam)
	mux.HandleFunc("POST /api/v3/threads/{thread_id}/open-to-team", h.handleAgentOpenThreadToTeam)
	mux.HandleFunc("PUT /api/v3/ui/network/color", h.handleUISetNetworkColor)
	mux.HandleFunc("POST /api/v3/ui/join-requests/{request_id}/dismiss", h.handleUIDismissJoinRequest)
	mux.HandleFunc("POST /api/v3/ui/join-requests/{request_id}/reject", h.handleUIRejectJoinRequest)

	// Launches, sessions, machines & subscriptions
	mux.HandleFunc("GET /api/v3/ui/launch", h.handleUIGetLaunchOffers)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/launch", h.handleUIGetThreadLaunch)
	mux.HandleFunc("POST /api/v3/ui/threads/{thread_id}/launch", h.handleUILaunchInThread)
	mux.HandleFunc("POST /api/v3/ui/sessions/terminate", h.handleUITerminateSessionsBatch)
	mux.HandleFunc("POST /api/v3/ui/sessions/handoffs", h.handleUIHandoffsBatch)
	mux.HandleFunc("GET /api/v3/ui/handoffs/{handoff_id}/handoff-note", h.handleUIGetHandoffNote)
	mux.HandleFunc("POST /api/v3/ui/sessions/{session_id}/role", h.handleUISetSessionRole)
	mux.HandleFunc("POST /api/v3/ui/sessions/{session_id}/effort", h.HandleUISetSessionEffort)
	mux.HandleFunc("POST /api/v3/ui/sessions/{session_id}/compact", h.handleUIRequestCompact)
	mux.HandleFunc("POST /api/v3/ui/actions/{action_id}/close", h.handleUICloseAction)
	mux.HandleFunc("POST /api/v3/ui/installations", h.handleUICreateInstallationCode)
	mux.HandleFunc("POST /api/v3/admin/machines/{id}/merge", h.handleAdminMergeMachine)
	mux.HandleFunc("POST /api/v3/admin/machines/{id}/revoke", h.handleAdminRevokeMachine)
	mux.HandleFunc("POST /api/v3/admin/machines/{id}/withdraw", h.handleAdminWithdrawMachine)
	mux.HandleFunc("POST /api/v3/ui/machines/choices", h.handleUISetMachineChoice)
	mux.HandleFunc("POST /api/v3/ui/machines/choices/remove", h.handleUIRemoveGlobalMCPChoice)
	mux.HandleFunc("POST /api/v3/ui/machines/projects/dismiss", h.handleUIDismissMachineProject)
	mux.HandleFunc("POST /api/v3/ui/machines/{id}/consent", h.handleUIGiveLaunchConsent)
	mux.HandleFunc("PUT /api/v3/ui/machines/{id}/launches-elsewhere", h.handleUISetMachineLaunchesElsewhere)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/attach", h.handleUIAttachToolAccount)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/detach", h.handleUIDetachToolAccount)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/manual-only", h.handleUISetToolAccountManualOnly)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/suspended", h.handleUISetToolAccountSuspended)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/marks", h.HandleUISetToolAccountMarks)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/auto-pick", h.handleUISetToolAccountAutoPick)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/preferred-tool", h.handleUISetToolAccountPreferredTool)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/prompt-cache-ttl", h.handleUISetToolAccountPromptCacheTTL)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/billing-tier", h.handleUISetToolAccountBillingTier)
	mux.HandleFunc("POST /api/v3/ui/tool-accounts/{account_id}/end", h.handleUIEndToolAccount)

	// Permissions & reconnects (UI side; POST /ui/permissions/{id}/answer is registered by orchestration)
	mux.HandleFunc("GET /api/v3/ui/threads/{thread_id}/permissions", h.handleUIThreadPermissions)
	mux.HandleFunc("POST /api/v3/ui/reconnects", h.handleUIStartReconnect)
	mux.HandleFunc("GET /api/v3/ui/reconnects/{stream_id}", h.handleUIGetReconnect)
	mux.HandleFunc("POST /api/v3/ui/reconnects/{stream_id}/code", h.handleUIPasteReconnectCode)
	mux.HandleFunc("POST /api/v3/ui/reconnects/{stream_id}/cancel", h.handleUICancelReconnect)
}
