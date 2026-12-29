package apiv3

type QuestionRecipientAnswer struct {
	AgentID    int64  `json:"agent_id"`
	UserID     *int64 `json:"user_id,omitempty"`
	Handle     string `json:"handle"`
	Name       string `json:"name"`
	AnsweredAt string `json:"answered_at"`
	Options    []int  `json:"options,omitempty"`
	Text       string `json:"text,omitempty"`
	Result     string `json:"result,omitempty"`
	Automatic  *bool  `json:"automatic,omitempty"`
}
