package apiv3

type ToolUpdateParameters struct {
	AvailableVersion string `json:"available_version"`
	MachineID        int64  `json:"machine_id"`
	Tool             string `json:"tool"`
	VersionBefore    string `json:"version_before"`
}
