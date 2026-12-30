package apiv3

type ReplaceThreadStepsRequest struct {
	Steps   []ThreadStepInput `json:"steps"`
	Version string            `json:"version"`
}
