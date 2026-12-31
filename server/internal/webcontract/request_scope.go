package webcontract

const repositoryHandlers = "odea/server/internal/adapters/httpapi"

var repositoryRequests = requestScope{
	generate: true,
	// Read by the handler, absent from the document. Only gets shorter.
	undocumented: map[string]bool{
		"POST /api/v3/ui/pending-invites/{invite_id}/decide":                                  true,
		"POST /api/v3/ui/sessions/{session_id}/compact":                                       true,
		"POST /api/v3/ui/tool-accounts/{account_id}/auto-pick":                                true,
		"POST /api/v3/ui/tool-accounts/{account_id}/preferred-tool":                           true,
		"PATCH /api/v3/admin/feedback/{id}":                                                   true,
		"POST /api/v3/ui/enroll/{user_code}/approve":                                          true,
		"PUT /api/v3/connector/quotas":                                                        true,
		"PATCH /api/v3/threads/{thread_id}/decks/{document_id}":                               true,
		"PATCH /api/v3/threads/{thread_id}/decks/{document_id}/threads/{target_thread_id}":    true,
		"PATCH /api/v3/ui/threads/{thread_id}/decks/{document_id}":                            true,
		"PATCH /api/v3/ui/threads/{thread_id}/decks/{document_id}/threads/{target_thread_id}": true,
		"POST /api/v3/threads/{thread_id}/attachments":                                        true,
		"POST /api/v3/threads/{thread_id}/blocks/{block_id}/status":                           true,
		"POST /api/v3/threads/{thread_id}/blocks/{block_id}/verdict":                          true,
		"POST /api/v3/threads/{thread_id}/decks/{document_id}/archive":                        true,
		"POST /api/v3/threads/{thread_id}/decks/{document_id}/detach":                         true,
		"POST /api/v3/threads/{thread_id}/decks/{document_id}/files":                          true,
		"POST /api/v3/threads/{thread_id}/decks/{document_id}/ready":                          true,
		"POST /api/v3/ui/gateway-proposals/{id}/reject":                                       true,
		"POST /api/v3/ui/threads/{thread_id}/blocks/{block_id}/verdict":                       true,
		"POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/files":                       true,
		"POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/ready":                       true,
		"PATCH /api/v3/threads/{thread_id}/goal":                                              true,
		"PATCH /api/v3/ui/threads/{thread_id}/goal":                                           true,
		"POST /api/v3/threads/{thread_id}/goal":                                               true,
		"POST /api/v3/threads/{thread_id}/messages/{message_id}/reactions":                    true,
		"POST /api/v3/threads/{thread_id}/requests":                                           true,
		"POST /api/v3/ui/threads/{thread_id}/goal":                                            true,
		"POST /api/v3/ui/threads/{thread_id}/messages/{message_id}/reactions":                 true,
		"POST /api/v3/ui/threads/{thread_id}/requests":                                        true,
		"POST /api/v3/actions/{action_id}/terminate":                                          true,
		"POST /api/v3/connector/rotation":                                                     true,
		"POST /api/v3/sessions/{session_id}/terminate":                                        true,
		"POST /api/v3/threads/{thread_id}/launch":                                             true,
		"POST /api/v3/ui/model-selection/hidden-newer-models":                                 true,
		"POST /api/v3/ui/reconnect":                                                           true,
	},
	mapped: map[string]string{
		"PATCH /api/v3/ui/availabilities/{availability_id}":       "availabilityEditBody",
		"POST /api/v3/ui/tool-accounts/{account_id}/billing-tier": "billingTierBody",
		"PATCH /api/v3/sessions/{session_id}":                     "sessionPatchBody",
	},
	// Decoded into a map that is re-encoded into the declared type: a test of
	// the handler package holds its fields to the list of accepted keys.
	restated: map[string]string{
		"PUT /api/v3/projects/{repo_id}/sheet":           "sheetWriteBody",
		"PUT /api/v3/ui/projects/{repo_id}/sheet":        "sheetWriteBody",
		"POST /api/v3/projects/{repo_id}/sheet/check":    "sheetWriteBody",
		"POST /api/v3/ui/projects/{repo_id}/sheet/check": "sheetWriteBody",
	},
	// Documented, read by no handler. Only gets shorter.
	unread: map[string]string{
		"POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/accept":   "emptyBody",
		"POST /api/v3/threads/{thread_id}/proposals/{proposal_id}/withdraw": "emptyBody",
		"POST /api/v3/threads/{thread_id}/remarks/{remark_id}/reopen":       "emptyBody",
		"POST /api/v3/threads/{thread_id}/remarks/{remark_id}/resolve":      "emptyBody",
		"POST /api/v3/ui/threads/{thread_id}/remarks/{remark_id}/reopen":    "emptyBody",
		"POST /api/v3/ui/threads/{thread_id}/remarks/{remark_id}/resolve":   "emptyBody",
	},
	// silent: the forms a handler reads and the document leaves out, as
	// silenceBody names them. Read, never sent: each one is a gap.
	silent: map[string]string{
		"POST /api/v3/connector/incidents":                "keep=incidentPayload",
		"POST /api/v3/ui/threads/{thread_id}/attachments": "multipart,json",
		"POST /api/v3/ui/threads/{thread_id}/messages":    "text",
	},
}
