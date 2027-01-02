package connector

import "odea/shared/apiv3"

type DeclarationInstalledMajor struct {
	Major            string             `json:"major"`
	Version          string             `json:"version"`
	TestedMinVersion *string            `json:"tested_min_version,omitempty"`
	TestedMaxVersion *string            `json:"tested_max_version,omitempty"`
	CompatStatus     apiv3.CompatStatus `json:"compat_status,omitempty"`
	UntestedMajor    bool               `json:"untested_major,omitempty"`
	IsDefault        bool               `json:"is_default,omitempty"`
}
