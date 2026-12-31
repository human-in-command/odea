package apiv3

type QuestionCloser string

const (
	QuestionCloserReader  QuestionCloser = "reader"
	QuestionCloserAuthor  QuestionCloser = "author"
	QuestionCloserExpired QuestionCloser = "expired"
)

func AllQuestionClosers() []QuestionCloser {
	return []QuestionCloser{QuestionCloserReader, QuestionCloserAuthor, QuestionCloserExpired}
}
