package apiv3

type PulseScheduledWakeup struct {
	ThreadID      int64   `json:"thread_id"`
	ThreadSubject string  `json:"thread_subject"`
	Number        int     `json:"number"`
	Summary       *string `json:"summary,omitempty"`
	NextFireAt    *string `json:"next_fire_at,omitempty"`
	NextLabel     *string `json:"next_label,omitempty"`
	Recurrence    *string `json:"recurrence,omitempty"`
	SetBy         *string `json:"set_by,omitempty"`
	Paused        bool    `json:"paused"`
}
