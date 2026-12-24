package apiv3

// QuestionCloser is who withdrew a question that nobody answered: its reader,
// who closed it in For You, or its author, who withdrew it. A question
// withdrawn before this was recorded has no closer.
type QuestionCloser string

// Question closers.
const (
	QuestionCloserReader QuestionCloser = "reader"
	QuestionCloserAuthor QuestionCloser = "author"
)

// AllQuestionClosers returns every closer.
func AllQuestionClosers() []QuestionCloser {
	return []QuestionCloser{QuestionCloserReader, QuestionCloserAuthor}
}
