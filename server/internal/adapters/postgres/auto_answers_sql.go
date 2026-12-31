package postgres

// column is a trusted SQL expression that names a message id, never user input.
// A corrected automatic answer stays automatic; the human's correction is another message.
func automaticAnswerSQL(column string) string {
	return "EXISTS (SELECT 1 FROM auto_answers aa WHERE aa.answer_message_id = " + column + " AND aa.status IN ('sent', 'corrected'))"
}
