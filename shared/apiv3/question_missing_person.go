package apiv3

type QuestionMissingPerson struct {
	AgentID int64   `json:"agent_id"`
	UserID  *int64  `json:"user_id,omitempty"`
	Handle  string  `json:"handle"`
	Name    string  `json:"name"`
	LeftAt  *string `json:"left_at,omitempty"`
}
