package postgres

// openRequestRowSQL is the one rule of an open request row (#2960, #2961): a person's
// row closes once an "any" message is answered; every other row stays open until its own
// done_at. msg and rs are the aliases of the messages and request_statuses rows.
func openRequestRowSQL(msg, rs string) string {
	return `(` + rs + `.done_at IS NULL AND (` + msg + `.answer_mode = 'each' OR ` + msg + `.answered_at IS NULL OR NOT EXISTS (
		      SELECT 1 FROM agents rcpt
		      WHERE rcpt.id = ` + rs + `.agent_id AND rcpt.agent_type IN ('human', 'guest')
		  )))`
}
