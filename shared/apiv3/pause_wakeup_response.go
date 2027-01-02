package apiv3

type PauseWakeupResponse struct {
	Wakeup                Wakeup `json:"wakeup"`
	MissedReportMessageID *int64 `json:"missed_report_message_id,omitempty"`
}
