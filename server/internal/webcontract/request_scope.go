package webcontract

const repositoryHandlers = "odea/server/internal/adapters/httpapi"

var repositoryRequests = requestScope{
	generate: true,
	// Read by the handler, absent from the document. Only gets shorter.
	undocumented: map[string]bool{
		"POST /api/v3/threads/{thread_id}/blocks/{block_id}/status":     true,
		"POST /api/v3/threads/{thread_id}/blocks/{block_id}/verdict":    true,
		"POST /api/v3/threads/{thread_id}/decks/{document_id}/files":    true,
		"POST /api/v3/ui/threads/{thread_id}/decks/{document_id}/files": true,
		"PATCH /api/v3/threads/{thread_id}/goal":                        true,
		"POST /api/v3/threads/{thread_id}/goal":                         true,
		"POST /api/v3/actions/{action_id}/terminate":                    true,
		"POST /api/v3/connector/rotation":                               true,
		"POST /api/v3/sessions/{session_id}/terminate":                  true,
	},
	mapped: map[string]string{
		"PATCH /api/v3/ui/availabilities/{availability_id}":       "availabilityEditBody",
		"POST /api/v3/ui/tool-accounts/{account_id}/billing-tier": "billingTierBody",
		"PATCH /api/v3/sessions/{session_id}":                     "sessionPatchBody",
	},
	// Decoded into a map, re-encoded into the declared type or not: a test of
	// the handler package holds its fields to the list of accepted keys.
	restated: map[string]string{
		"PATCH /api/v3/threads/{thread_id}/decks/{document_id}": "deckPatchBody",
		"PUT /api/v3/projects/{repo_id}/sheet":                  "sheetWriteBody",
		"PUT /api/v3/ui/projects/{repo_id}/sheet":               "sheetWriteBody",
		"POST /api/v3/projects/{repo_id}/sheet/check":           "sheetWriteBody",
		"POST /api/v3/ui/projects/{repo_id}/sheet/check":        "sheetWriteBody",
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
	silent: map[string]string{
		"POST /api/v3/threads/{thread_id}/attachments": "multipart,raw",
	},
}
