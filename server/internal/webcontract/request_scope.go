package webcontract

// repositoryRequests is the scope applied to the repository's own document.
var repositoryRequests = requestScope{
	areas: map[string]bool{"content": true},
	// Read by the handler, absent from the document. Only gets shorter.
	undocumented: map[string]bool{
		"PATCH /api/v3/threads/{thread_id}/decks/{document_id}":                               true,
		"PATCH /api/v3/threads/{thread_id}/decks/{document_id}/threads/{target_thread_id}":    true,
		"PATCH /api/v3/ui/threads/{thread_id}/blocks/{block_id}":                              true,
		"PATCH /api/v3/ui/threads/{thread_id}/decks/{document_id}":                            true,
		"PATCH /api/v3/ui/threads/{thread_id}/decks/{document_id}/threads/{target_thread_id}": true,
		"POST /api/v3/threads/{thread_id}/attachments":                                        true,
		"POST /api/v3/threads/{thread_id}/blocks/{block_id}/status":                           true,
		"POST /api/v3/threads/{thread_id}/blocks/{block_id}/verdict":                          true,
		"POST /api/v3/threads/{thread_id}/decks/{document_id}/archive":                        true,
		"POST /api/v3/threads/{thread_id}/decks/{document_id}/detach":                         true,
		"POST /api/v3/threads/{thread_id}/decks/{document_id}/files":                          true,
		"POST /api/v3/threads/{thread_id}/decks/{document_id}/ready":                          true,
		"POST /api/v3/threads/{thread_id}/secrets":                                            true,
		"POST /api/v3/ui/gateway-proposals/{id}/reject":                                       true,
		"POST /api/v3/ui/threads/{thread_id}/attachments":                                     true,
		"POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/archive":                       true,
		"POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/restore":                       true,
		"POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/verdict":                       true,
		"POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/detach":                      true,
		"POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/files":                       true,
		"POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/ready":                       true,
		"POST /api/v3/ui/threads/{thread_id}/gateways":                                        true,
		"POST /api/v3/ui/threads/{thread_id}/gateways/{pid}/extend":                           true,
		"POST /api/v3/ui/threads/{thread_id}/gateways/{pid}/rearm":                            true,
	},
	// Documented, read by no handler. Only gets shorter.
	unread: map[string]string{
		"POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/accept":    "emptyBody",
		"POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/withdraw":  "emptyBody",
		"POST /api/v3/threads/{thread_id}/remarks/{remark_id}/reopen":        "emptyBody",
		"POST /api/v3/threads/{thread_id}/remarks/{remark_id}/resolve":       "emptyBody",
		"POST /api/v3/ui/threads/{thread_id}/proposals/{proposal_id}/accept": "emptyBody",
		"POST /api/v3/ui/threads/{thread_id}/remarks/{remark_id}/reopen":     "emptyBody",
		"POST /api/v3/ui/threads/{thread_id}/remarks/{remark_id}/resolve":    "emptyBody",
	},
}
