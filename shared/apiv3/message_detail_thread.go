package apiv3

type MessageDetailThread struct {
	ID      int64       `json:"id"`
	Subject string      `json:"subject"`
	State   ThreadState `json:"state"`
}
