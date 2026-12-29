package apiv3

type DeliveryAnswerProgress struct {
	AnsweredCount int      `json:"answered_count"`
	ExpectedCount int      `json:"expected_count"`
	Missing       []string `json:"missing,omitempty"`
}
