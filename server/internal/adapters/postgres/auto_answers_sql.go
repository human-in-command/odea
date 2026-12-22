package postgres

// automaticAnswerSQL is the fact "this message carries an automatic answer
// that left": a held one never did. A corrected one stays automatic; the
// human's correction is another message. column is a trusted SQL expression
// that names a message id, never user input.
func automaticAnswerSQL(column string) string {
	return "EXISTS (SELECT 1 FROM auto_answers aa WHERE aa.answer_message_id = " + column + " AND aa.status IN ('sent', 'corrected'))"
}
