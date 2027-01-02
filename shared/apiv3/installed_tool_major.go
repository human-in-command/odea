package apiv3

type InstalledToolMajor struct {
	Major            string       `json:"major"`
	Version          string       `json:"version"`
	CompatStatus     CompatStatus `json:"compat_status"`
	TestedMinVersion *string      `json:"tested_min_version,omitempty"`
	TestedMaxVersion *string      `json:"tested_max_version,omitempty"`
	UntestedMajor    bool         `json:"untested_major,omitempty"`
	MajorConfirmedBy *string      `json:"major_confirmed_by,omitempty"`
	MajorConfirmedAt *string      `json:"major_confirmed_at,omitempty"`
	Active           bool         `json:"active"`
	ActiveSessions   int          `json:"active_sessions,omitempty"`
}
