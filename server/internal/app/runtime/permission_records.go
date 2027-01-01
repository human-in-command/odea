package runtime

type permissionRefusedDetails struct {
	Decision        string `json:"decision"`
	InputSHA256     string `json:"input_sha256"`
	InputSHA256Seen string `json:"input_sha256_seen"`
	Refusal         string `json:"refusal"`
	RequestID       string `json:"request_id"`
	SessionID       int64  `json:"session_id"`
	Tool            string `json:"tool"`
}

type permissionAnsweredDetails struct {
	Decision        string `json:"decision"`
	InputSHA256     string `json:"input_sha256"`
	InputSHA256Seen string `json:"input_sha256_seen"`
	Reason          string `json:"reason"`
	RequestID       string `json:"request_id"`
	SessionID       int64  `json:"session_id"`
	State           string `json:"state"`
	Tool            string `json:"tool"`
}

type permissionClosedDetails struct {
	By        string  `json:"by"`
	Reason    *string `json:"reason,omitempty"`
	RequestID string  `json:"request_id"`
	State     string  `json:"state"`
}
