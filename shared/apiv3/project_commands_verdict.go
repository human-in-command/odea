package apiv3

type ProjectCommandsVerdict struct {
	Folder      string              `json:"folder"`
	Fingerprint string              `json:"fingerprint"`
	State       ProjectCommandState `json:"state"`
}
