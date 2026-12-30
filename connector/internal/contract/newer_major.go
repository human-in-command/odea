package contract

type NewerMajor struct {
	Version string `json:"version"`
	Package string `json:"package"`
	URL     string `json:"url"`
}
