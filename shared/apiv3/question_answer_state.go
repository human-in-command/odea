package apiv3

type QuestionAnswerState struct {
	Mode          QuestionAnswerMode        `json:"mode"`
	Settled       bool                      `json:"settled"`
	AnsweredCount int                       `json:"answered_count"`
	ExpectedCount int                       `json:"expected_count"`
	Answers       []QuestionRecipientAnswer `json:"answers"`
	Missing       []QuestionMissingPerson   `json:"missing"`
	Left          []QuestionMissingPerson   `json:"left,omitempty"`
	Closed        []QuestionMissingPerson   `json:"closed,omitempty"`
}
