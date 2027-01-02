package structures

type answerAgreementBody struct {
	Answer string `json:"answer" api:"required,enum=yes|no"`
	Reason string `json:"reason" api:"max=4000"`
}
