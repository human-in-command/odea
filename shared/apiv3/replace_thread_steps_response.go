package apiv3

type ReplaceThreadStepsResponse struct {
	Steps            ThreadSteps `json:"steps"`
	SystemMessageIDs []int64     `json:"system_message_ids"`
	ThreadID         int64       `json:"thread_id"`
}
