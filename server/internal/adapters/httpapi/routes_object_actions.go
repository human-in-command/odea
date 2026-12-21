package httpapi

// registerObjectActionRoutes wires the object actions of the CLI and of the
// interface: caller identity, request detail, breadcrumbs, machine
// browse, and thread, message, review block and attachment management.
func (rt *Router) registerObjectActionRoutes() {
	// Single request detail.
	rt.mux.HandleFunc("GET /api/v3/requests/{message_id}", rt.messagingHandler.HandleGetRequest)
	rt.mux.HandleFunc("GET /api/v3/ui/requests/{message_id}", rt.messagingHandler.HandleGetRequest)

	// Breadcrumbs listing.
	rt.mux.HandleFunc("GET /api/v3/breadcrumbs", rt.handleListBreadcrumbs)

	// Remote machine folder browser.
	rt.mux.HandleFunc("POST /api/v3/ui/machines/browse", rt.handleUIMachinesBrowse)

	// Thread management (CLI + UI mirrors).
	for _, prefix := range []string{"/api/v3/threads", "/api/v3/ui/threads"} {
		rt.mux.HandleFunc("PATCH "+prefix+"/{thread_id}", rt.messagingHandler.HandleRenameThread)
		rt.mux.HandleFunc("PUT "+prefix+"/{thread_id}/goal", rt.messagingHandler.HandleSetThreadGoal)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/goal", rt.messagingHandler.HandleSetThreadGoal)
		rt.mux.HandleFunc("PATCH "+prefix+"/{thread_id}/goal", rt.messagingHandler.HandleSetThreadGoal)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/goal/confirm", rt.messagingHandler.HandleConfirmThreadGoal)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/decisions", rt.messagingHandler.HandleCreateDecision)

		// Message soft-delete / hide / unhide.
		rt.mux.HandleFunc("DELETE "+prefix+"/{thread_id}/messages/{message_id}", rt.messagingHandler.HandleDeleteOrHideMessage)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/messages/{message_id}/hide", rt.messagingHandler.HandleHideMessage)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/messages/{message_id}/unhide", rt.messagingHandler.HandleUnhideMessage)

		// Review deck block read and edit.
		rt.mux.HandleFunc("GET "+prefix+"/{thread_id}/blocks/{block_id}", rt.contentHandler.HandleGetBlock)
		rt.mux.HandleFunc("PATCH "+prefix+"/{thread_id}/blocks/{block_id}", rt.contentHandler.HandlePatchBlock)

		// Attachment archive and restore.
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/attachments/{attachment_id}/archive", rt.contentHandler.HandleArchiveAttachment)
		rt.mux.HandleFunc("POST "+prefix+"/{thread_id}/attachments/{attachment_id}/restore", rt.contentHandler.HandleRestoreAttachment)
	}

	// Thread access (UI route is already registered in registerUIActionRoutes).
	rt.mux.HandleFunc("PUT /api/v3/threads/{thread_id}/access", rt.messagingHandler.HandleSetThreadAccess)
}
