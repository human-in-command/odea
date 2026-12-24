package apiv3

type QuestionCloser string

const (
	QuestionCloserReader QuestionCloser = "reader"
	QuestionCloserAuthor QuestionCloser = "author"
)

func AllQuestionClosers() []QuestionCloser {
	return []QuestionCloser{QuestionCloserReader, QuestionCloserAuthor}
}
