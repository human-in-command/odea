package apiv3

type SessionTerminationRequestRecorded struct {
	Request SessionTerminationRequest `json:"request"`
	Created bool                      `json:"created"`
}
